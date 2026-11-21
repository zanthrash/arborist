package scan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zanthrash/arborist/internal/row"
)

func commit(t *testing.T, dir, file string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", file)
	run(t, dir, "commit", "-q", "-m", file)
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// statusFixture: repo a with remote origin (origin/HEAD → origin/main).
//
//	pushed  2 commits, all on origin            ahead 2, unpushed 0
//	local   3 commits, none pushed; worktree     ahead 3, unpushed 3, dirty 3
//	mixed   pushed + 1 local commit              ahead 3, unpushed 1
//	merged  no own commits                       ahead 0
//
// main then gains 1 commit (pushed) → every branch is behind 1.
func statusFixture(t *testing.T) string {
	tmp := real(t, t.TempDir())
	a, wt := filepath.Join(tmp, "a"), filepath.Join(tmp, "wt")
	remote := filepath.Join(tmp, "remote.git")
	newRepo(t, a)
	if err := os.WriteFile(filepath.Join(a, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, a, "add", ".gitignore")
	run(t, a, "commit", "-q", "-m", "ignore")
	run(t, tmp, "init", "-q", "--bare", remote)
	run(t, a, "remote", "add", "origin", remote)
	run(t, a, "push", "-q", "origin", "main")
	run(t, a, "remote", "set-head", "origin", "main")

	run(t, a, "branch", "merged")
	run(t, a, "switch", "-q", "-c", "pushed")
	commit(t, a, "p1")
	commit(t, a, "p2")
	run(t, a, "push", "-q", "origin", "pushed")
	run(t, a, "switch", "-q", "-c", "mixed")
	commit(t, a, "m1")
	run(t, a, "switch", "-q", "-c", "local", "main")
	commit(t, a, "l1")
	commit(t, a, "l2")
	commit(t, a, "l3")
	run(t, a, "switch", "-q", "main")
	commit(t, a, "main2")
	run(t, a, "push", "-q", "origin", "main")

	run(t, a, "worktree", "add", "-q", wt, "local")
	write(t, filepath.Join(wt, "l1"))       // modified tracked
	write(t, filepath.Join(wt, "new1"))     // untracked
	write(t, filepath.Join(wt, "new2"))     // untracked
	write(t, filepath.Join(wt, "skip.log")) // ignored: doesn't count
	return a
}

func TestStatusFields(t *testing.T) {
	a := statusFixture(t)
	if got, _ := defaultBranch(context.Background(), a, "main"); got != "refs/remotes/origin/main" {
		t.Fatalf("defaultBranch = %q", got)
	}
	rows, err := ReadRepo(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{} // branch → "dirty unpushed ahead behind"
	for _, r := range rows {
		got[r.Branch] = fmt.Sprintf("%d %d %d %d", r.Dirty, r.Unpushed, r.Ahead, r.Behind)
		switch {
		case r.WorktreePath != "" && r.LastTouched.IsZero():
			t.Errorf("%s: worktree row without LastTouched", r.Branch)
		case r.WorktreePath == "" && !r.LastTouched.IsZero():
			t.Errorf("%s: branch-only row has LastTouched", r.Branch)
		}
	}
	want := map[string]string{
		"main":   "0 0 0 0",
		"merged": "0 0 0 1",
		"pushed": "0 0 2 1",
		"mixed":  "0 1 3 1",
		"local":  "3 3 3 1",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: got %q, want %q (dirty unpushed ahead behind)", k, got[k], w)
		}
	}
}

// No remote: main, else master, else the main worktree's branch (spec §4).
func TestDefaultNoRemoteFallback(t *testing.T) {
	for _, tc := range []struct{ branches, want string }{
		{"main master trunk", "main"},
		{"master trunk", "master"},
		{"trunk", "trunk"},
	} {
		dir := filepath.Join(real(t, t.TempDir()), "r")
		bs := strings.Fields(tc.branches)
		newRepoBranch(t, dir, bs[len(bs)-1]) // main worktree on the last one
		for _, b := range bs[:len(bs)-1] {
			run(t, dir, "branch", b)
		}
		rows, err := ReadRepo(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Default != tc.want {
				t.Errorf("%s: %s.Default = %q, want %q", tc.branches, r.Branch, r.Default, tc.want)
			}
			if r.Branch == tc.want && r.Bucket != row.Protected {
				t.Errorf("%s: default %s not Protected: %s", tc.branches, r.Branch, r.Status)
			}
		}
	}
}

func newRepoBranch(t *testing.T, dir, branch string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "init", "-q", "-b", branch)
	run(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
}

// No default at all (main worktree detached, no main/master): everything not
// on a remote counts as unpushed, and nothing is Cleanable.
func TestNoDefaultCountsAllUnpushed(t *testing.T) {
	dir := filepath.Join(real(t, t.TempDir()), "r")
	newRepoBranch(t, dir, "trunk")
	commit(t, dir, "x")
	commit(t, dir, "y")
	run(t, dir, "switch", "-q", "--detach")
	rows, err := ReadRepo(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Branch == "trunk" && (r.Unpushed != 3 || r.Ahead != 0 || r.Default != "") {
			t.Errorf("trunk = %+v", r)
		}
		if r.Bucket == row.Cleanable {
			t.Errorf("%q Cleanable with no default: %v", r.Branch, r.Reasons)
		}
	}
}
