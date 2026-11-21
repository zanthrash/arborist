// Package inuse finds processes working inside worktrees (spec §6): one
// snapshot of every process's cwd via libproc (purego, no cgo; lsof as the
// fallback), matched to worktrees by longest path prefix, plus Claude Code
// session labels from ~/.claude/sessions/<pid>.json.
package inuse

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Proc is one process inside a worktree.
type Proc struct {
	PID    int32
	Name   string // short command name, e.g. "zsh", "claude"
	Claude string // Claude Code session state ("busy", "idle", "waiting"); "" = not a session
}

// Use is every process inside one worktree.
type Use []Proc

// Label says who holds the worktree: "Claude (busy), zsh". Claude
// sessions first (busiest first), then up to 3 other distinct names.
func (u Use) Label() string {
	var claude []string
	seen := map[string]bool{}
	var names []string
	ps := append(Use(nil), u...)
	sort.SliceStable(ps, func(i, j int) bool { return claudeRank(ps[i].Claude) < claudeRank(ps[j].Claude) })
	for _, p := range ps {
		if p.Claude != "" {
			claude = append(claude, "Claude ("+p.Claude+")")
			seen[p.Name] = true // don't list the claude binary again
		}
	}
	for _, p := range ps {
		if p.Claude == "" && !seen[p.Name] {
			seen[p.Name] = true
			names = append(names, p.Name)
		}
	}
	if len(names) > 3 {
		names = append(names[:3], fmt.Sprintf("+%d", len(names)-3))
	}
	return strings.Join(append(claude, names...), ", ")
}

func claudeRank(s string) int {
	switch s {
	case "busy":
		return 0
	case "waiting":
		return 1
	case "":
		return 3
	}
	return 2
}

// Snapshot returns pid → cwd for every process we may inspect, minus our
// own. libproc first (~2 ms); `lsof -d cwd` (~0.3 s) if that fails.
func Snapshot() (map[int32]string, error) {
	cwds, err := libprocCwds()
	if err != nil {
		if cwds, err = lsofCwds(); err != nil {
			return nil, err
		}
	}
	delete(cwds, int32(os.Getpid()))
	return cwds, nil
}

// Matcher finds which worktree a path lies in: the longest one equal to it
// or a parent of it on a path boundary (/a/wt holds /a/wt/x, not /a/wt2).
type Matcher struct {
	wts  []string          // resolved, longest first
	orig map[string]string // resolved → as given
}

// NewMatcher resolves symlinks in every worktree path (/tmp → /private/tmp),
// since the kernel reports resolved paths.
func NewMatcher(worktrees []string) *Matcher {
	m := &Matcher{orig: map[string]string{}}
	for _, wt := range worktrees {
		if wt == "" {
			continue
		}
		r, err := filepath.EvalSymlinks(wt)
		if err != nil {
			r = filepath.Clean(wt) // gone (prunable): kept so callers still get a key
		}
		if _, dup := m.orig[r]; !dup {
			m.wts = append(m.wts, r)
		}
		m.orig[r] = wt
	}
	sort.Slice(m.wts, func(i, j int) bool { return len(m.wts[i]) > len(m.wts[j]) })
	return m
}

// Match returns the worktree (as given to NewMatcher) holding path, or "".
func (m *Matcher) Match(path string) string {
	for _, wt := range m.wts {
		if path == wt || (strings.HasPrefix(path, wt) && len(path) > len(wt) && path[len(wt)] == '/') {
			return m.orig[wt]
		}
	}
	return ""
}

// Match maps each worktree to the pids whose cwd is inside it.
func Match(worktrees []string, cwds map[int32]string) map[string][]int32 {
	m := NewMatcher(worktrees)
	hits := map[string][]int32{}
	for pid, cwd := range cwds {
		if wt := m.Match(cwd); wt != "" {
			hits[wt] = append(hits[wt], pid)
		}
	}
	return hits
}

// Check takes one snapshot and returns the processes inside each worktree,
// named and Claude-labelled. Worktrees nobody is in are absent. Our own
// children (git subprocesses) don't count.
func Check(worktrees []string) (map[string]Use, error) {
	cwds, err := Snapshot()
	if err != nil {
		return nil, err
	}
	return describe(Match(worktrees, cwds)), nil
}

// OpenFiles is the on-demand check before a cleanup (spec §6): processes
// with a file open inside one of worktrees (cwd not counted; use Check).
// Walks every readable pid's fds via libproc (~45 ms), lsof if that fails.
// Never `lsof +D`, which stats the whole tree.
func OpenFiles(worktrees []string) (map[string]Use, error) {
	m := NewMatcher(worktrees)
	self := int32(os.Getpid())
	hits := map[string][]int32{}
	type key struct {
		wt  string
		pid int32
	}
	seen := map[key]bool{}
	fn := func(pid int32, path string) {
		if pid == self {
			return
		}
		if wt := m.Match(path); wt != "" && !seen[key{wt, pid}] {
			seen[key{wt, pid}] = true
			hits[wt] = append(hits[wt], pid)
		}
	}
	if err := libprocOpenFiles(fn); err != nil {
		out, err := runLsof("-n", "-P", "-w", "-Fpn")
		if err != nil {
			return nil, err
		}
		parseLsof(out, fn)
	}
	return describe(hits), nil
}

// sessionsDir is where Claude Code writes one <pid>.json per live session.
var sessionsDir = func() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".claude", "sessions")
}()

func describe(hits map[string][]int32) map[string]Use {
	self := int32(os.Getpid())
	out := map[string]Use{}
	for wt, pids := range hits {
		sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
		var u Use
		for _, pid := range pids {
			name, ppid, start, ok := procInfo(pid)
			if ok && ppid == self {
				continue
			}
			if name == "" {
				name = "pid " + strconv.Itoa(int(pid))
			}
			var claude string
			if ok {
				claude = claudeState(sessionsDir, pid, start)
			}
			u = append(u, Proc{PID: pid, Name: name, Claude: claude})
		}
		if len(u) > 0 {
			out[wt] = u
		}
	}
	return out
}

// session is the part of ~/.claude/sessions/<pid>.json we use. The format
// is undocumented, so every read is best effort.
type session struct {
	PID       int32  `json:"pid"`
	ProcStart string `json:"procStart"` // ctime layout, UTC: "Fri Nov 13 22:37:08 2026"
	Status    string `json:"status"`    // idle / busy / waiting / shell
}

// claudeState returns the session's state for pid, or "" if there is no
// session file or it belongs to an earlier process that had the same pid
// (pid and start time must both match).
func claudeState(dir string, pid int32, start time.Time) string {
	b, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(int(pid))+".json"))
	if err != nil {
		return ""
	}
	var s session
	if json.Unmarshal(b, &s) != nil || s.PID != pid {
		return ""
	}
	// ponytail: procStart observed as UTC on macOS 27; a wrong guess only loses the label, never the In use.
	ps, err := time.ParseInLocation("Mon Jan _2 15:04:05 2006", s.ProcStart, time.UTC)
	if err != nil || ps.Sub(start.Truncate(time.Second)).Abs() > time.Second {
		return ""
	}
	switch s.Status {
	case "busy", "shell": // ponytail: "shell" = running a shell command, treated as busy
		return "busy"
	case "waiting":
		return "waiting"
	default:
		return "idle"
	}
}

func lsofCwds() (map[int32]string, error) {
	out, err := runLsof("-n", "-P", "-w", "-d", "cwd", "-Fpn")
	if err != nil {
		return nil, err
	}
	cwds := map[int32]string{}
	parseLsof(out, func(pid int32, path string) { cwds[pid] = path })
	return cwds, nil
}

// runLsof runs lsof; it exits 1 when some files can't be read, so output
// wins over the exit code.
func runLsof(args ...string) ([]byte, error) {
	out, err := exec.Command("lsof", args...).Output()
	if len(out) == 0 && err != nil {
		return nil, fmt.Errorf("lsof: %w", err)
	}
	return out, nil
}

// parseLsof reads `lsof -F pn` output: "p<pid>" starts a process, each
// "n<path>" is one of its files. Other field lines are ignored.
func parseLsof(out []byte, fn func(pid int32, path string)) {
	var pid int32
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if l == "" {
			continue
		}
		switch l[0] {
		case 'p':
			n, err := strconv.Atoi(l[1:])
			if err != nil {
				pid = 0
				continue
			}
			pid = int32(n)
		case 'n':
			if pid > 0 && strings.HasPrefix(l, "n/") {
				fn(pid, l[1:])
			}
		}
	}
}
