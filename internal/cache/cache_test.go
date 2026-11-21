package cache

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/zanthrash/arborist/internal/scan"
)

func git(t *testing.T, dir string, args ...string) {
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
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
}

func drain(ch <-chan scan.Result) (repos []string) {
	for r := range ch {
		if !r.Done {
			repos = append(repos, filepath.Base(r.RepoPath))
		}
	}
	return repos
}

func TestStoreRoundTrip(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	roots := []string{root}
	path := filepath.Join(t.TempDir(), "arborist", "scan-v1.json")
	newRepo(t, filepath.Join(root, "a"))
	newRepo(t, filepath.Join(root, "b"))
	ctx := context.Background()

	s := Open(path, roots)
	if len(s.Rows()) != 0 {
		t.Fatal("fresh store should be empty")
	}
	if got := drain(s.Refresh(ctx)); len(got) != 2 {
		t.Fatalf("first scan read %v", got)
	}

	// second launch: paints from disk, re-reads nothing
	s = Open(path, roots)
	if n := len(s.Rows()); n != 2 {
		t.Fatalf("cached rows = %d, want 2", n)
	}
	if got := drain(s.Refresh(ctx)); len(got) != 0 {
		t.Fatalf("unchanged launch re-read %v", got)
	}

	// changed repo re-read, unchanged untouched
	git(t, filepath.Join(root, "a"), "branch", "x")
	if got := drain(s.Refresh(ctx)); len(got) != 1 || got[0] != "a" {
		t.Fatalf("after change re-read %v", got)
	}
	if n := len(Open(path, roots).Rows()); n != 3 {
		t.Fatalf("saved rows = %d, want 3", n)
	}

	// other roots or version → ignored
	if n := len(Open(path, []string{"/elsewhere"}).Rows()); n != 0 {
		t.Fatalf("other roots used cache: %d rows", n)
	}
	Key = "other config"
	if n := len(Open(path, roots).Rows()); n != 0 {
		t.Fatalf("other config key used cache: %d rows", n)
	}
	Key = ""
	f := Load(path, roots)
	f.Version = 99
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}
	if n := len(Open(path, roots).Rows()); n != 0 {
		t.Fatalf("old version used: %d rows", n)
	}
}
