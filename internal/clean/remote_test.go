package clean

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

// remoteFixture: repo/ with bare origin.git. Branch-only rows, all merged:
// pushed (tracks origin/pushed), ahead (tracks origin/ahead, which then got a
// commit from elsewhere), lonely (no upstream).
func remoteFixture(t *testing.T) (repo, origin string, rows map[string]row.Row) {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	repo, origin = filepath.Join(root, "repo"), filepath.Join(root, "origin.git")
	os.MkdirAll(repo, 0o755)
	g(t, root, "init", "-q", "--bare", "-b", "main", origin)
	g(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "a"), "a")
	g(t, repo, "add", ".")
	g(t, repo, "commit", "-qm", "init")
	g(t, repo, "remote", "add", "origin", origin)
	g(t, repo, "push", "-q", "-u", "origin", "main")
	for _, b := range []string{"pushed", "ahead", "lonely"} {
		g(t, repo, "checkout", "-q", "-b", b)
		write(t, filepath.Join(repo, b), b)
		g(t, repo, "add", ".")
		g(t, repo, "commit", "-qm", b)
		g(t, repo, "checkout", "-q", "main")
		g(t, repo, "merge", "-q", "--ff-only", b)
		if b != "lonely" {
			g(t, repo, "push", "-q", "-u", "origin", b)
		}
	}
	// Someone else adds a commit to origin/ahead; we never fetch it.
	other := filepath.Join(root, "other")
	g(t, root, "clone", "-q", "-b", "ahead", origin, other)
	write(t, filepath.Join(other, "theirs"), "x")
	g(t, other, "add", ".")
	g(t, other, "commit", "-qm", "theirs")
	g(t, other, "push", "-q", "origin", "ahead")

	scan.RemoteLookup = false
	rs, err := scan.ReadRepo(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	rows = map[string]row.Row{}
	for _, r := range rs {
		rows[r.Branch] = r
	}
	return repo, origin, rows
}

func onRemote(t *testing.T, origin, b string) string {
	t.Helper()
	out, _ := exec.Command("git", "-C", origin, "rev-parse", "-q", "--verify", "refs/heads/"+b).Output()
	return strings.TrimSpace(string(out))
}

func TestDeleteRemote(t *testing.T) {
	fakeTrash(t)
	repo, origin, rows := remoteFixture(t)
	ctx := context.Background()
	if rows["pushed"].Upstream == "" || rows["lonely"].Upstream != "" {
		t.Fatalf("fixture upstreams: pushed=%q lonely=%q", rows["pushed"].Upstream, rows["lonely"].Upstream)
	}

	// Pushed + tracked: remote branch goes, history records it.
	r := rows["pushed"]
	e, err := Clean(ctx, r, true, true, "b1")
	if err != nil {
		t.Fatal(err)
	}
	if onRemote(t, origin, "pushed") != "" {
		t.Error("remote branch still there")
	}
	if !e.RemoteDeleted || e.Remote != "origin" || e.RemoteBranch != "pushed" || e.RemoteSHA != r.Head {
		t.Errorf("entry = %+v", e)
	}
	h := history(t)
	if len(h) != 1 || !h[0].RemoteDeleted || !strings.Contains(h[0].Restore, "push 'origin'") {
		t.Fatalf("history = %+v", h)
	}

	// The by-hand restore brings back the local and the remote branch.
	cmd := exec.Command("sh", "-c", h[0].Restore)
	cmd.Env = gitEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("restore: %v\n%s", err, out)
	}
	if g(t, repo, "rev-parse", "pushed") != r.Head || onRemote(t, origin, "pushed") != r.Head {
		t.Error("restore didn't bring back local + remote branch")
	}

	// Remote has commits we don't have: local cleanup stays, remote kept.
	a := rows["ahead"]
	theirs := onRemote(t, origin, "ahead")
	e, err = Clean(ctx, a, true, true, "b2")
	if err == nil || !strings.Contains(err.Error(), "has commits not in this branch") {
		t.Fatalf("err = %v", err)
	}
	if !e.BranchDeleted || e.RemoteDeleted || onRemote(t, origin, "ahead") != theirs {
		t.Errorf("ahead: local deleted=%v remote deleted=%v", e.BranchDeleted, e.RemoteDeleted)
	}
	if h := history(t); len(h) != 2 || !strings.Contains(h[1].Error, "remote branch kept") || strings.Contains(h[1].Restore, " push ") {
		t.Errorf("history = %+v", h[1])
	}

	// No upstream: nothing to delete on the remote, no error.
	if e, err := Clean(ctx, rows["lonely"], true, true, "b3"); err != nil || e.RemoteDeleted || e.Remote != "" {
		t.Errorf("lonely: %v %+v", err, e)
	}
}

func TestDeleteRemoteOffByDefault(t *testing.T) {
	fakeTrash(t)
	_, origin, rows := remoteFixture(t)
	r := rows["pushed"]
	e, err := Clean(context.Background(), r, true, false, "b1")
	if err != nil {
		t.Fatal(err)
	}
	if e.RemoteDeleted || e.Remote != "" || onRemote(t, origin, "pushed") != r.Head {
		t.Errorf("remote touched with delete_remote off: %+v", e)
	}
	if strings.Contains(e.Restore, " push ") {
		t.Errorf("restore pushes: %s", e.Restore)
	}
}
