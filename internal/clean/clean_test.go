package clean

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

var gitEnv = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t",
	"GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")

func g(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = gitEnv
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture: repo/ on main; merged (worktree wt-merged, fast-forwarded into
// main), wip (worktree wt-wip, merged but dirty), lonely (branch only,
// merged), locked (worktree wt-locked, locked, merged), gone (worktree folder
// deleted → prunable, not marked in any test).
func fixture(t *testing.T) (repo, root string, rows map[string]row.Row) {
	t.Helper()
	root, _ = filepath.EvalSymlinks(t.TempDir())
	repo = filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o755)
	g(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "a"), "a")
	g(t, repo, "add", ".")
	g(t, repo, "commit", "-qm", "init")
	for _, b := range []string{"merged", "wip", "locked", "lonely", "gone"} {
		g(t, repo, "branch", b)
		if b == "lonely" {
			g(t, repo, "checkout", "-q", b)
			write(t, filepath.Join(repo, b), b)
			g(t, repo, "add", ".")
			g(t, repo, "commit", "-qm", b)
			g(t, repo, "checkout", "-q", "main")
			g(t, repo, "merge", "-q", "--ff-only", b)
			continue
		}
		wt := filepath.Join(root, "wt-"+b)
		g(t, repo, "worktree", "add", "-q", wt, b)
		write(t, filepath.Join(wt, b), b)
		g(t, wt, "add", ".")
		g(t, wt, "commit", "-qm", b)
		g(t, repo, "merge", "-q", "--ff-only", b)
	}
	write(t, filepath.Join(root, "wt-wip", "scratch.txt"), "dirty")
	g(t, repo, "worktree", "lock", filepath.Join(root, "wt-locked"))
	os.RemoveAll(filepath.Join(root, "wt-gone"))

	scan.RemoteLookup = false
	rs, err := scan.ReadRepo(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	rows = map[string]row.Row{}
	for _, r := range rs {
		rows[r.Branch] = r
	}
	return repo, root, rows
}

// fakeTrash moves into a temp "Trash" instead of the real one.
func fakeTrash(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	trashFn = func(p string) (string, error) {
		dst := filepath.Join(dir, filepath.Base(p)+" 12-00-00")
		return dst, os.Rename(p, dst)
	}
	HistoryPath = filepath.Join(t.TempDir(), "history.jsonl")
	t.Cleanup(func() { trashFn = Trash })
	return dir
}

func history(t *testing.T) []Entry {
	t.Helper()
	f, err := os.Open(HistoryPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestCleanWorktreeAndRestoreByHand(t *testing.T) {
	fakeTrash(t)
	repo, root, rows := fixture(t)
	r := rows["merged"]
	if r.Bucket != row.Cleanable {
		t.Fatalf("fixture: merged is %s (%v)", r.Status, r.Reasons)
	}
	e, err := Clean(context.Background(), r, false, false, "b1")
	if err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, "wt-merged")
	switch {
	case exists(wt):
		t.Error("worktree folder still there")
	case !exists(e.TrashPath):
		t.Errorf("not in trash: %q", e.TrashPath)
	case exists(e.AdminDir) || !exists(e.AdminStash):
		t.Errorf("admin dir not set aside: %+v", e)
	case !e.BranchDeleted:
		t.Error("branch not deleted")
	}
	if sha := g(t, repo, "rev-parse", "refs/arborist/trash/b1/merged"); sha != r.Head {
		t.Errorf("hidden ref = %s, want %s", sha, r.Head)
	}
	if out := g(t, repo, "branch", "--list", "merged"); out != "" {
		t.Errorf("branch still listed: %q", out)
	}
	if !exists(filepath.Join(root, "wt-gone")) && !strings.Contains(g(t, repo, "worktree", "list", "--porcelain"), "wt-gone") {
		t.Error("an unmarked prunable worktree's record was touched")
	}
	h := history(t)
	if len(h) != 1 || h[0].Batch != "b1" || h[0].SHA != r.Head || h[0].TrashPath != e.TrashPath || h[0].Worktree != wt || h[0].Restore == "" {
		t.Fatalf("history = %+v", h)
	}

	// The logged by-hand restore puts everything back.
	cmd := exec.Command("sh", "-c", h[0].Restore)
	cmd.Env = gitEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("restore: %v\n%s", err, out)
	}
	if g(t, repo, "rev-parse", "merged") != r.Head || !exists(filepath.Join(wt, "merged")) {
		t.Error("restore didn't bring branch + folder back")
	}
	if !strings.Contains(g(t, repo, "worktree", "list"), wt) || g(t, wt, "status", "--porcelain") != "" {
		t.Error("restored worktree not healthy")
	}
}

func TestForceRules(t *testing.T) {
	fakeTrash(t)
	repo, root, rows := fixture(t)
	ctx := context.Background()

	wip := rows["wip"]
	if !wip.ForceNeeded || wip.Dirty == 0 {
		t.Fatalf("fixture: wip = %s force=%v", wip.Status, wip.ForceNeeded)
	}
	if _, err := Clean(ctx, wip, false, false, "b"); err == nil {
		t.Fatal("dirty row cleaned without force")
	}
	if !exists(filepath.Join(root, "wt-wip")) || len(history(t)) != 0 {
		t.Fatal("refused clean still changed something")
	}
	if _, err := Clean(ctx, wip, true, false, "b"); err != nil {
		t.Fatalf("forced dirty: %v", err)
	}

	main := rows["main"]
	if _, err := Clean(ctx, main, true, false, "b"); err == nil {
		t.Fatal("protected row cleaned with force")
	}

	locked := rows["locked"]
	if !locked.Locked || !locked.ForceNeeded {
		t.Fatalf("fixture: locked = %+v", locked.Status)
	}
	e, err := Clean(ctx, locked, true, false, "b")
	if err != nil {
		t.Fatalf("forced locked: %v", err)
	}
	if !exists(filepath.Join(e.AdminStash, "locked")) || !history(t)[1].Forced {
		t.Error("lock not kept in the set-aside record, or not logged as forced")
	}

	lonely := rows["lonely"]
	if _, err := Clean(ctx, lonely, false, false, "b"); err != nil {
		t.Fatalf("branch-only: %v", err)
	}
	if g(t, repo, "rev-parse", "refs/arborist/trash/b/lonely") != lonely.Head {
		t.Error("branch-only hidden ref missing")
	}
}

func TestChangedSinceScanRefuses(t *testing.T) {
	fakeTrash(t)
	repo, root, rows := fixture(t)
	ctx := context.Background()

	r := rows["merged"]
	write(t, filepath.Join(root, "wt-merged", "new.txt"), "x") // dirty after the scan
	if _, err := Clean(ctx, r, true, false, "b"); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("newly dirty: err = %v", err)
	}
	os.Remove(filepath.Join(root, "wt-merged", "new.txt"))

	g(t, repo, "worktree", "lock", filepath.Join(root, "wt-merged"))
	if _, err := Clean(ctx, r, true, false, "b"); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("newly locked: err = %v", err)
	}

	l := rows["lonely"]
	g(t, repo, "branch", "-f", "lonely", "HEAD~2")
	if _, err := Clean(ctx, l, false, false, "b"); err == nil || !strings.Contains(err.Error(), "since the scan") {
		t.Fatalf("moved branch: err = %v", err)
	}
	if len(history(t)) != 0 {
		t.Error("refusals wrote history")
	}
}

func TestPlan(t *testing.T) {
	rs := []row.Row{
		{Branch: "a", Bucket: row.Cleanable},
		{Branch: "b", Bucket: row.Review, ForceNeeded: true},
		{Branch: "c", Bucket: row.Review},
		{Branch: "main", Bucket: row.Protected},
		{Branch: "trunk", Default: "trunk", Bucket: row.Cleanable}, // belt and braces
		{Branch: "x", MainWorktree: true, Bucket: row.Cleanable},
	}
	do, nf, never := Plan(rs, false)
	if len(do) != 2 || len(nf) != 1 || len(never) != 3 {
		t.Fatalf("no force: do=%d needForce=%d never=%d", len(do), len(nf), len(never))
	}
	do, nf, never = Plan(rs, true)
	if len(do) != 3 || len(nf) != 0 || len(never) != 3 {
		t.Fatalf("force: do=%d needForce=%d never=%d", len(do), len(nf), len(never))
	}
}

// TestRealTrash puts a temp folder in the real Trash and takes it back out.
// Opt-in: ARBORIST_REAL_TRASH=1.
func TestRealTrash(t *testing.T) {
	if os.Getenv("ARBORIST_REAL_TRASH") == "" {
		t.Skip("set ARBORIST_REAL_TRASH=1")
	}
	dir := filepath.Join(t.TempDir(), "arborist-trash-probe")
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	write(t, filepath.Join(dir, "sub", "f"), "hi")
	got, err := Trash(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("trashed to %s", got)
	if exists(dir) || !strings.Contains(got, ".Trash") {
		t.Fatalf("not trashed: %q", got)
	}
	if err := os.Rename(got, dir); err != nil {
		t.Fatalf("take back: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sub", "f")); string(b) != "hi" {
		t.Fatal("content changed")
	}
}
