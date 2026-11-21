package inuse

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestMatcher(t *testing.T) {
	tmp := t.TempDir()
	real := filepath.Join(tmp, "real")
	if err := os.MkdirAll(filepath.Join(real, "wt"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(real) // t.TempDir is under /var → /private/var

	m := NewMatcher([]string{"/a/wt", "/a/wt2", "/a/wt/.claude/worktrees/x", "/a", link + "/wt", ""})
	for path, want := range map[string]string{
		"/a/wt":                          "/a/wt",
		"/a/wt/src":                      "/a/wt",
		"/a/wt2":                         "/a/wt2",
		"/a/wt2/x":                       "/a/wt2",
		"/a/wt-old":                      "/a", // boundary: not /a/wt
		"/a/wt/.claude/worktrees/x":      "/a/wt/.claude/worktrees/x",
		"/a/wt/.claude/worktrees/x/deep": "/a/wt/.claude/worktrees/x", // nested: longest wins
		"/a/wt/.claude/worktrees/xy":     "/a/wt",
		"/ab":                            "",
		"/":                              "",
		resolved + "/wt/sub":             link + "/wt", // kernel path resolves the symlink
	} {
		if got := m.Match(path); got != want {
			t.Errorf("Match(%q) = %q, want %q", path, got, want)
		}
	}

	hits := Match([]string{"/a/wt", "/a/wt2"}, map[int32]string{1: "/a/wt/x", 2: "/a/wt2", 3: "/b", 4: "/a/wt"})
	slices.Sort(hits["/a/wt"])
	if !slices.Equal(hits["/a/wt"], []int32{1, 4}) || !slices.Equal(hits["/a/wt2"], []int32{2}) || len(hits) != 2 {
		t.Errorf("Match = %v", hits)
	}
}

// startIn runs `sleep 30` with its cwd inside dir; killed at test end.
func startIn(t *testing.T, dir string, stdin *os.File) *exec.Cmd {
	t.Helper()
	c := exec.Command("sleep", "30")
	c.Dir, c.Stdin = dir, stdin
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	return c
}

// A child sitting in a worktree is In use; a sibling worktree is not. Uses
// /tmp-style unresolved paths to prove symlink handling end to end.
func TestCheckSeesChild(t *testing.T) {
	tmp := t.TempDir()
	wt, wt2 := filepath.Join(tmp, "wt"), filepath.Join(tmp, "wt2")
	for _, d := range []string{filepath.Join(wt, "sub"), wt2} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c := startIn(t, filepath.Join(wt, "sub"), nil)
	pid := int32(c.Process.Pid)

	// Our own child is skipped (ppid == self), so look via Snapshot + Match.
	cwds, err := Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	hits := Match([]string{wt, wt2}, cwds)
	if !slices.Contains(hits[wt], pid) || len(hits[wt2]) != 0 {
		t.Fatalf("hits = %v, want pid %d in %s only", hits, pid, wt)
	}
	if _, ok := cwds[int32(os.Getpid())]; ok {
		t.Error("snapshot includes our own pid")
	}
	if u, _ := Check([]string{wt}); len(u[wt]) != 0 {
		t.Errorf("Check counted our own child: %v", u)
	}
	name, _, _, ok := procInfo(pid)
	if !ok || name != "sleep" {
		t.Errorf("procInfo = %q, %v", name, ok)
	}
}

func TestOpenFiles(t *testing.T) {
	tmp := t.TempDir()
	wt, elsewhere := filepath.Join(tmp, "wt"), filepath.Join(tmp, "else")
	for _, d := range []string{wt, elsewhere} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Create(filepath.Join(wt, "held.txt"))
	if err != nil {
		t.Fatal(err)
	}
	c := startIn(t, elsewhere, f) // child holds wt/held.txt as stdin, cwd elsewhere
	f.Close()
	pid := int32(c.Process.Pid)

	t0 := time.Now()
	got, err := OpenFiles([]string{wt, elsewhere})
	t.Logf("OpenFiles: %v", time.Since(t0))
	if err != nil {
		t.Fatal(err)
	}
	// describe() drops our own children, so check the raw fd walk too.
	var raw []int32
	m := NewMatcher([]string{wt})
	if err := libprocOpenFiles(func(p int32, path string) {
		if m.Match(path) != "" {
			raw = append(raw, p)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(raw, pid) {
		t.Fatalf("open file of pid %d not seen: %v", pid, raw)
	}
	if len(got[elsewhere]) != 0 {
		t.Errorf("cwd-only worktree reported as open files: %v", got[elsewhere])
	}
}

func TestParseLsof(t *testing.T) {
	out := []byte("p12\nfcwd\nn/a/wt\np13\nfcwd\nn/b\nfrtd\nn/\npbad\nn/c\np14\nn \n")
	got := map[int32]string{}
	parseLsof(out, func(pid int32, p string) { got[pid] = p })
	if len(got) != 2 || got[12] != "/a/wt" || got[13] != "/" {
		t.Errorf("parseLsof = %v", got)
	}
}

func TestClaudeState(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 11, 13, 22, 37, 8, 400e6, time.UTC)
	write := func(pid int32, body string) {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(pid)+".json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Real shape (fields trimmed), procStart in UTC.
	write(1, `{"pid":1,"cwd":"/x","procStart":"Fri Nov 13 22:37:08 2026","kind":"interactive","status":"busy"}`)
	write(2, `{"pid":2,"procStart":"Fri Nov 13 22:37:08 2026","status":"idle"}`)
	write(3, `{"pid":3,"procStart":"Fri Nov 13 21:00:00 2026","status":"busy"}`)  // pid reused
	write(4, `{"pid":99,"procStart":"Fri Nov 13 22:37:08 2026","status":"busy"}`) // wrong pid
	write(5, `not json`)
	write(6, `{"pid":6,"procStart":"Fri Nov 13 22:37:08 2026","status":"shell"}`)
	write(7, `{"pid":7,"procStart":"Fri Nov 13 22:37:08 2026","status":"waiting"}`)
	write(8, `{"pid":8,"procStart":"Fri Nov  6 22:37:08 2026","status":"busy"}`) // _2 day, wrong date
	for pid, want := range map[int32]string{1: "busy", 2: "idle", 3: "", 4: "", 5: "", 6: "busy", 7: "waiting", 8: "", 9: ""} {
		if got := claudeState(dir, pid, start); got != want {
			t.Errorf("pid %d: %q, want %q", pid, got, want)
		}
	}
	if got := claudeState(dir, 1, start.In(time.FixedZone("CST", -6*3600))); got != "busy" {
		t.Errorf("zone of start time must not matter: %q", got)
	}
}

// Start time from sysctl must match what Claude writes for a live process.
func TestClaudeStateLiveProcess(t *testing.T) {
	old := sessionsDir
	sessionsDir = t.TempDir()
	t.Cleanup(func() { sessionsDir = old })
	c := exec.Command("sleep", "30")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	pid := int32(c.Process.Pid)
	_, _, start, ok := procInfo(pid)
	if !ok {
		t.Skip("procInfo unavailable")
	}
	body := fmt.Sprintf(`{"pid":%d,"procStart":%q,"status":"busy"}`, pid, start.UTC().Format("Mon Jan _2 15:04:05 2006"))
	if err := os.WriteFile(filepath.Join(sessionsDir, fmt.Sprint(pid)+".json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := claudeState(sessionsDir, pid, start); got != "busy" {
		t.Errorf("claudeState = %q", got)
	}
}

func TestLabel(t *testing.T) {
	u := Use{{1, "zsh", ""}, {2, "claude", "idle"}, {3, "claude", "busy"}, {4, "zsh", ""}, {5, "node", ""}, {6, "vim", ""}, {7, "git", ""}}
	if got := u.Label(); got != "Claude (busy), Claude (idle), zsh, node, vim, +1" {
		t.Errorf("Label = %q", got)
	}
	if got := (Use{{1, "zsh", ""}}).Label(); got != "zsh" {
		t.Errorf("Label = %q", got)
	}
}
