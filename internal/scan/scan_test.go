package scan

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func newRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "init", "-q", "-b", "main")
	run(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
}

func real(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// fixture:
//
//	root/a                       repo (main, lonely, feat1..3)
//	root/a/.claude/worktrees/f1  worktree feat1, locked (only visible via git metadata)
//	outside/f2                   worktree feat2, outside the root
//	root/det                     detached worktree of a
//	root/gone                    worktree feat3, folder deleted → prunable
//	root/node_modules/x          repo, must be skipped
//	outside/b + root/bwt         repo b lives outside; its worktree inside → b found via .git file
func fixture(t *testing.T) (root, outside string) {
	root, outside = real(t, t.TempDir()), real(t, t.TempDir())
	a := filepath.Join(root, "a")
	newRepo(t, a)
	for _, b := range []string{"lonely", "feat1", "feat2", "feat3"} {
		run(t, a, "branch", b)
	}
	run(t, a, "worktree", "add", "-q", "--lock", filepath.Join(a, ".claude/worktrees/f1"), "feat1")
	run(t, a, "worktree", "add", "-q", filepath.Join(outside, "f2"), "feat2")
	run(t, a, "worktree", "add", "-q", "--detach", filepath.Join(root, "det"))
	run(t, a, "worktree", "add", "-q", filepath.Join(root, "gone"), "feat3")
	if err := os.RemoveAll(filepath.Join(root, "gone")); err != nil {
		t.Fatal(err)
	}
	newRepo(t, filepath.Join(root, "node_modules/x"))
	b := filepath.Join(outside, "b")
	newRepo(t, b)
	run(t, b, "branch", "bfeat")
	run(t, b, "worktree", "add", "-q", filepath.Join(root, "bwt"), "bfeat")
	return root, outside
}

func TestScan(t *testing.T) {
	root, outside := fixture(t)
	a, b := filepath.Join(root, "a"), filepath.Join(outside, "b")

	var repos []string
	results := Run(context.Background(), []string{root}, nil)
	byRepo := map[string]Result{}
	var done Result
	for r := range results {
		if r.Done {
			done = r
			continue
		}
		if r.Err != nil {
			t.Fatal(r.Err)
		}
		repos = append(repos, r.RepoPath)
		byRepo[r.RepoPath] = r
	}
	sort.Strings(repos)
	if want := []string{a, b}; strings.Join(repos, ",") != strings.Join(want, ",") {
		t.Fatalf("repos = %v, want %v", repos, want)
	}
	if !done.Done || done.Repos != 2 {
		t.Fatalf("done = %+v", done)
	}

	got := map[string]string{} // label → "wt|main|locked|prunable|tool"
	for _, r := range byRepo[a].Rows {
		label := r.Branch
		if label == "" {
			label = "detached"
			if len(r.Head) != 40 {
				t.Errorf("detached head = %q", r.Head)
			}
		}
		if r.LastCommit.IsZero() && r.Branch != "" {
			t.Errorf("%s: no LastCommit", label)
		}
		flags := strings.Join([]string{r.WorktreePath, flag(r.MainWorktree, "main"), flag(r.Locked, "locked"), flag(r.Prunable, "prunable"), r.Tool}, "|")
		got[label] = flags
	}
	want := map[string]string{
		"main":     a + "|main|||temp",
		"lonely":   "||||",
		"feat1":    filepath.Join(a, ".claude/worktrees/f1") + "||locked||Claude Code",
		"feat2":    filepath.Join(outside, "f2") + "||||temp",
		"feat3":    filepath.Join(root, "gone") + "|||prunable|temp",
		"detached": filepath.Join(root, "det") + "||||temp",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s:\n got %q\nwant %q", k, got[k], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("rows = %v", got)
	}
	if n := len(byRepo[b].Rows); n != 2 {
		t.Errorf("repo b rows = %d, want 2", n)
	}
}

func flag(b bool, s string) string {
	if b {
		return s
	}
	return ""
}
