package scan

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/zanthrash/arborist/internal/row"
)

// gitSlots caps concurrent git subprocesses at NumCPU, process-wide (spec §12).
var gitSlots = make(chan struct{}, runtime.NumCPU())

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return gitRun(ctx, dir, nil, nil, args...)
}

// gitRun is git with optional stdin and extra env.
func gitRun(ctx context.Context, dir string, stdin []byte, env []string, args ...string) ([]byte, error) {
	select {
	case gitSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-gitSlots }()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// Reads never touch the index lock; LC_ALL=C keeps output parseable.
	cmd.Env = append(append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C"), env...)
	cmd.WaitDelay = time.Second // a killed git's children (ssh) can't hold the pipe open
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s in %s: %w: %s", args[0], dir, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

type worktree struct {
	path, head, branch string
	main, locked       bool
	prunable           bool
}

// parseWorktrees parses `git worktree list --porcelain -z`.
func parseWorktrees(b []byte) []worktree {
	var out []worktree
	var cur *worktree
	for _, f := range strings.Split(string(b), "\x00") {
		k, v, _ := strings.Cut(f, " ")
		switch k {
		case "worktree":
			out = append(out, worktree{path: v, main: len(out) == 0})
			cur = &out[len(out)-1]
		case "HEAD":
			cur.head = v
		case "branch":
			cur.branch = strings.TrimPrefix(v, "refs/heads/")
		case "locked":
			cur.locked = true
		case "prunable":
			cur.prunable = true
		}
	}
	return out
}

// ReadRepo returns one row per local branch, plus one per detached worktree
// (spec §1), with git status, merge facts and status/bucket filled (status.go).
func ReadRepo(ctx context.Context, root string) ([]row.Row, error) {
	wtOut, err := git(ctx, root, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	refOut, err := git(ctx, root, "for-each-ref", "refs/heads",
		"--format=%(refname:short)%00%(objectname)%00%(committerdate:unix)%00%(upstream)%00%(upstream:track)")
	if err != nil {
		return nil, err
	}
	wts := parseWorktrees(wtOut)
	byBranch := map[string]worktree{}
	for _, w := range wts {
		if w.branch != "" {
			byBranch[w.branch] = w
		}
	}
	name := filepath.Base(root)
	base := func() row.Row {
		return row.Row{Repo: name, RepoPath: root, Status: "Not checked", Bucket: row.Review, SizeBytes: -1}
	}
	withWT := func(r *row.Row, w worktree) {
		r.WorktreePath, r.MainWorktree, r.Locked, r.Prunable = w.path, w.main, w.locked, w.prunable
		r.Tool = toolFor(w.path)
	}

	var rows []row.Row
	for _, line := range strings.Split(strings.TrimSpace(string(refOut)), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) != 5 {
			continue
		}
		r := base()
		r.Branch, r.Head = f[0], f[1]
		r.Upstream, r.UpstreamGone = f[3], f[4] == "[gone]"
		if ts, err := strconv.ParseInt(f[2], 10, 64); err == nil {
			r.LastCommit = time.Unix(ts, 0)
		}
		if w, ok := byBranch[r.Branch]; ok {
			withWT(&r, w)
		}
		rows = append(rows, r)
	}
	for _, w := range wts {
		if w.branch == "" && w.head != "" { // detached HEAD worktree: its own row
			r := base()
			r.Head = w.head
			withWT(&r, w)
			rows = append(rows, r)
		}
	}
	mainBranch := ""
	if len(wts) > 0 {
		mainBranch = wts[0].branch
	}
	fillStatus(ctx, root, mainBranch, rows)
	return rows, nil
}

// ponytail: only the "temp" rule for now; built-in creator rules + config arrive in task 008.
var tempDirs = func() []string {
	var out []string
	for _, d := range []string{os.TempDir(), "/tmp", "/private/tmp", "/private/var/folders"} {
		if r, err := filepath.EvalSymlinks(d); err == nil {
			d = r
		}
		out = append(out, d+"/")
	}
	return out
}()

func toolFor(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		path = r
	}
	for _, d := range tempDirs {
		if strings.HasPrefix(path+"/", d) {
			return "temp"
		}
	}
	return ""
}
