package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zanthrash/arborist/internal/row"
)

// mergeFixture: repo a with bare origin (HEAD → main), one branch per case.
// Returns a and the tmp dir. Branches named for what they should be.
func mergeFixture(t *testing.T) (a, tmp string) {
	tmp = real(t, t.TempDir())
	a, remote := filepath.Join(tmp, "a"), filepath.Join(tmp, "remote.git")
	newRepo(t, a)
	run(t, tmp, "init", "-q", "--bare", "-b", "main", remote)
	run(t, a, "remote", "add", "origin", remote)
	commit(t, a, "base")
	run(t, a, "push", "-q", "-u", "origin", "main")
	run(t, a, "remote", "set-head", "origin", "main")

	branch := func(name string, files ...string) {
		run(t, a, "switch", "-q", "-c", name, "main")
		for _, f := range files {
			commit(t, a, f)
		}
		run(t, a, "switch", "-q", "main")
	}
	branch("ff", "ff1", "ff2")
	branch("rebased", "rb1", "rb2")
	branch("squashed", "sq1", "sq2")
	branch("squashgone", "sg1", "sg2") // squash-merged, remote branch deleted after (GitHub flow)
	run(t, a, "push", "-q", "-u", "origin", "squashgone")
	branch("squashmore", "sm1", "sm2") // squash-merged, then one more local commit
	branch("unmerged", "un1")
	run(t, a, "push", "-q", "-u", "origin", "unmerged")
	branch("localwork", "lw1", "lw2")
	branch("partial", "pa1", "pa2")
	branch("midmerge", "mm1")
	branch("binsquash") // binary file; main adds the same path with other bytes: must not match
	run(t, a, "switch", "-q", "binsquash")
	writeBytes(t, filepath.Join(a, "bin"), []byte{0, 1, 2, 3})
	run(t, a, "add", "bin")
	run(t, a, "commit", "-q", "-m", "bin")
	run(t, a, "switch", "-q", "main")
	run(t, a, "branch", "empty")
	run(t, a, "branch", "release/1.2")

	// main moves on, then lands each merge style.
	commit(t, a, "main2")
	run(t, a, "merge", "-q", "--no-ff", "-m", "merge ff", "ff") // true merge
	run(t, a, "cherry-pick", "rebased~1", "rebased")
	run(t, a, "cherry-pick", "partial~1") // only half of partial lands
	run(t, a, "switch", "-q", "midmerge") // merges main mid-PR, then gets squashed
	run(t, a, "merge", "-q", "--no-edit", "main")
	commit(t, a, "mm2")
	run(t, a, "switch", "-q", "main")
	for _, b := range []string{"squashed", "squashgone", "squashmore", "midmerge"} {
		run(t, a, "merge", "-q", "--squash", b)
		run(t, a, "commit", "-q", "-m", "squash "+b)
	}
	writeBytes(t, filepath.Join(a, "bin"), []byte{9, 9, 9, 9}) // same path, other bytes
	run(t, a, "add", "bin")
	run(t, a, "commit", "-q", "-m", "other bin")
	run(t, a, "switch", "-q", "squashmore")
	commit(t, a, "sm3")
	run(t, a, "switch", "-q", "main")
	run(t, a, "push", "-q", "origin", "main")
	run(t, a, "push", "-q", "origin", "--delete", "squashgone")
	run(t, a, "fetch", "-q", "--prune", "origin")

	// Detached worktrees: one at a commit in main, one with its own commit.
	run(t, a, "worktree", "add", "-q", "--detach", filepath.Join(tmp, "det-in"), "main~1")
	orphan := filepath.Join(tmp, "det-orphan")
	run(t, a, "worktree", "add", "-q", "--detach", orphan, "main")
	commit(t, orphan, "orphan1")
	return a, tmp
}

func writeBytes(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMergeDetection(t *testing.T) {
	a, tmp := mergeFixture(t)
	// Fast-forward case: branch ahead of main, main fast-forwards onto it.
	run(t, a, "switch", "-q", "-c", "ffreal", "main")
	commit(t, a, "fr1")
	run(t, a, "switch", "-q", "main")
	run(t, a, "merge", "-q", "--ff-only", "ffreal")
	run(t, a, "push", "-q", "origin", "main")

	rows, err := ReadRepo(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		status string
		bucket row.Bucket
		by     string
	}
	wants := map[string]want{
		"main":        {"Protected", row.Protected, row.ByAncestor},
		"release/1.2": {"Protected", row.Protected, ""},
		"ff":          {"In default", row.Cleanable, row.ByAncestor},
		"ffreal":      {"In default", row.Cleanable, row.ByAncestor},
		"rebased":     {"In default", row.Cleanable, row.ByRebase},
		"squashed":    {"In default", row.Cleanable, row.BySquash},
		"squashgone":  {"In default", row.Cleanable, row.BySquash},
		"squashmore":  {"Unpushed", row.Review, ""},
		"unmerged":    {"PR unknown", row.Review, ""},
		"localwork":   {"Unpushed", row.Review, ""},
		"partial":     {"Unpushed", row.Review, ""},
		"midmerge":    {"In default", row.Cleanable, row.BySquash},
		"binsquash":   {"Unpushed", row.Review, ""},
		"empty":       {"Empty", row.Review, ""},
		"det-in":      {"In default", row.Cleanable, row.ByAncestor},
		"det-orphan":  {"Detached orphan", row.Review, ""},
	}
	seen := 0
	for _, r := range rows {
		name := r.Branch
		if name == "" {
			name = filepath.Base(r.WorktreePath)
		}
		w, ok := wants[name]
		if !ok {
			t.Errorf("unexpected row %q", name)
			continue
		}
		seen++
		if r.Status != w.status || r.Bucket != w.bucket || (w.by != "" && r.InDefault != w.by) {
			t.Errorf("%s: got %s/%s by %q, want %s/%s by %q\n  reasons: %v",
				name, r.Status, r.Bucket, r.InDefault, w.status, w.bucket, w.by, r.Reasons)
		}
		if w.bucket != row.Cleanable && r.Bucket == row.Cleanable {
			t.Errorf("FALSE CLEANABLE: %s %v", name, r.Reasons)
		}
		if r.Default != "main" {
			t.Errorf("%s: Default = %q", name, r.Default)
		}
	}
	if seen != len(wants) {
		t.Errorf("saw %d rows, want %d", seen, len(wants))
	}
	_ = tmp
}

// origin/HEAD missing → ls-remote --symref finds the real default, even when
// a main/master guess would pick something else. Never writes origin/HEAD.
func TestDefaultFromLsRemote(t *testing.T) {
	tmp := real(t, t.TempDir())
	a, remote := filepath.Join(tmp, "a"), filepath.Join(tmp, "remote.git")
	newRepo(t, a)
	run(t, tmp, "init", "-q", "--bare", "-b", "trunk", remote)
	run(t, a, "remote", "add", "origin", remote)
	run(t, a, "push", "-q", "origin", "main", "main:trunk")
	run(t, a, "fetch", "-q", "origin")
	run(t, a, "remote", "set-head", "origin", "-d") // git ≥ 2.48 fetch creates it

	ref, name := defaultBranch(context.Background(), a, "main")
	if ref != "refs/remotes/origin/trunk" || name != "trunk" {
		t.Fatalf("got %q %q, want origin/trunk", ref, name)
	}
	if _, err := os.Stat(filepath.Join(a, ".git/refs/remotes/origin/HEAD")); err == nil {
		t.Fatal("origin/HEAD was written")
	}

	RemoteLookup = false
	defer func() { RemoteLookup = true }()
	lsRemoteCache.Delete(a)
	if _, name := defaultBranch(context.Background(), a, "main"); name != "main" {
		t.Fatalf("offline fallback = %q, want main", name)
	}
}

// DefaultHint (task 006: GitHub's defaultBranchRef) overrides origin/HEAD.
func TestDefaultHint(t *testing.T) {
	a, _ := mergeFixture(t)
	DefaultHint = func(string) string { return "unmerged" }
	defer func() { DefaultHint = nil }()
	if _, name := defaultBranch(context.Background(), a, "main"); name != "unmerged" {
		t.Fatalf("hint ignored: %q", name)
	}
}
