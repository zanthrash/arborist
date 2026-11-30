package clean

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUndoBatch(t *testing.T) {
	fakeTrash(t)
	repo, root, rows := fixture(t)
	ctx := context.Background()
	merged, lonely := rows["merged"], rows["lonely"]
	for _, r := range []string{"merged", "lonely"} {
		if _, err := Clean(ctx, rows[r], false, false, "b1"); err != nil {
			t.Fatal(err)
		}
	}
	es, _ := ReadHistory()
	batch, items := LastBatch(es, time.Now())
	if batch != "b1" || len(items) != 2 {
		t.Fatalf("LastBatch = %q, %d items", batch, len(items))
	}
	var outs []Outcome
	for _, e := range items {
		if why := CanRestore(ctx, e); why != "" {
			t.Fatalf("CanRestore %s: %s", e.Branch, why)
		}
		if err := Restore(ctx, e); err != nil {
			t.Fatalf("Restore %s: %v", e.Branch, err)
		}
		outs = append(outs, Outcome{E: e})
	}
	wt := filepath.Join(root, "wt-merged")
	if g(t, repo, "rev-parse", "merged") != merged.Head || g(t, repo, "rev-parse", "lonely") != lonely.Head {
		t.Error("branches not back at their commits")
	}
	if !exists(filepath.Join(wt, "merged")) || g(t, wt, "status", "--porcelain") != "" ||
		!strings.Contains(g(t, repo, "worktree", "list"), wt) {
		t.Error("worktree not back healthy")
	}
	if refs := g(t, repo, "for-each-ref", "refs/arborist"); refs != "" {
		t.Errorf("hidden refs left: %s", refs)
	}
	if err := MarkUndo("b1", outs, time.Now()); err != nil {
		t.Fatal(err)
	}
	es, _ = ReadHistory()
	if b, _ := LastBatch(es, time.Now()); b != "" {
		t.Errorf("after undo, LastBatch = %q", b)
	}
	if len(es) != 2 || !es[0].Undone || !es[1].Undone {
		t.Errorf("lines not marked undone: %+v", es)
	}
}

func TestUndoRefusals(t *testing.T) {
	fakeTrash(t)
	repo, root, rows := fixture(t)
	ctx := context.Background()
	em, err := Clean(ctx, rows["merged"], false, false, "b1")
	if err != nil {
		t.Fatal(err)
	}
	el, err := Clean(ctx, rows["lonely"], false, false, "b1")
	if err != nil {
		t.Fatal(err)
	}

	// Trash emptied: merged can't come back; nothing of it is recreated.
	os.RemoveAll(em.TrashPath)
	if why := CanRestore(ctx, em); !strings.Contains(why, "no longer in Trash") {
		t.Fatalf("emptied trash: %q", why)
	}
	if err := Restore(ctx, em); err == nil {
		t.Fatal("restored without its folder")
	}
	if exists(em.AdminDir) || g(t, repo, "branch", "--list", "merged") != "" {
		t.Error("partial restore left pieces behind")
	}

	// Branch name taken: never overwritten.
	g(t, repo, "branch", "lonely", "HEAD~3")
	taken := g(t, repo, "rev-parse", "lonely")
	if why := CanRestore(ctx, el); !strings.Contains(why, "is taken") {
		t.Fatalf("taken name: %q", why)
	}
	if err := Restore(ctx, el); err == nil || g(t, repo, "rev-parse", "lonely") != taken {
		t.Fatal("taken branch overwritten")
	}

	// Folder path taken: the trashed folder stays in the Trash.
	ew, err := Clean(ctx, rows["wip"], true, false, "b2")
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, "wt-wip"), 0o755)
	if err := Restore(ctx, ew); err == nil || !exists(ew.TrashPath) {
		t.Fatal("restored over an existing folder")
	}
}

func TestUndoStepsBack(t *testing.T) {
	HistoryPath = filepath.Join(t.TempDir(), "h.jsonl")
	now := time.Now()
	old := now.Add(-KeepFor - time.Hour)
	for _, e := range []Entry{
		{Batch: "ancient", Time: old, Repo: "/r", Branch: "a"},
		{Batch: "b1", Time: now.Add(-2 * time.Hour), Repo: "/r", Branch: "x"},
		{Batch: "b2", Time: now.Add(-time.Hour), Repo: "/r", Branch: "y"},
		{Batch: "b2", Time: now.Add(-time.Hour), Repo: "/r", Branch: "z"},
	} {
		if err := appendHistory(e); err != nil {
			t.Fatal(err)
		}
	}
	es, _ := ReadHistory()
	b, items := LastBatch(es, now)
	if b != "b2" || len(items) != 2 {
		t.Fatalf("first U: %q %d", b, len(items))
	}
	// y restored, z couldn't: either way U moves on to b1 next time.
	MarkUndo("b2", []Outcome{{E: items[0]}, {E: items[1], Why: "can't restore: folder no longer in Trash"}}, now)
	es, _ = ReadHistory()
	if b, _ := LastBatch(es, now); b != "b1" {
		t.Fatalf("second U: %q", b)
	}
	MarkUndo("b1", []Outcome{{E: es[1]}}, now)
	es, _ = ReadHistory()
	if b, _ := LastBatch(es, now); b != "" {
		t.Fatalf("past 30 days should not undo: %q", b)
	}
}

func TestPrune(t *testing.T) {
	fakeTrash(t)
	repo, _, rows := fixture(t)
	ctx := context.Background()
	e, err := Clean(ctx, rows["merged"], false, false, "old")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Clean(ctx, rows["lonely"], false, false, "new"); err != nil {
		t.Fatal(err)
	}
	if err := Prune(ctx, time.Now().Add(KeepFor+time.Minute)); err != nil { // "old" and "new" both expire
		t.Fatal(err)
	}
	if refs := g(t, repo, "for-each-ref", "refs/arborist"); refs != "" {
		t.Errorf("expired hidden refs left: %s", refs)
	}
	if exists(e.AdminStash) {
		t.Error("expired git record left")
	}
	if es, _ := ReadHistory(); len(es) != 0 {
		t.Errorf("expired lines left: %d", len(es))
	}
}

func TestUndoPushesRemoteBack(t *testing.T) {
	fakeTrash(t)
	repo, origin, rows := remoteFixture(t)
	ctx := context.Background()
	e, err := Clean(ctx, rows["pushed"], false, true, "b1")
	if err != nil || !e.RemoteDeleted {
		t.Fatalf("clean: %v deleted=%v", err, e.RemoteDeleted)
	}

	// Remote name taken again by someone else's commit: refused, nothing changes.
	g(t, origin, "update-ref", "refs/heads/pushed", g(t, origin, "rev-parse", "refs/heads/ahead"))
	if why := CanRestore(ctx, e); !strings.Contains(why, "exists again") {
		t.Fatalf("taken remote: %q", why)
	}
	if err := Restore(ctx, e); err == nil || g(t, repo, "branch", "--list", "pushed") != "" {
		t.Fatal("restored despite a taken remote name, or left the local branch behind")
	}
	g(t, origin, "update-ref", "-d", "refs/heads/pushed")

	// Unreachable remote: "offline", retry later.
	g(t, repo, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "nope.git"))
	if why := CanRestore(ctx, e); !strings.Contains(why, "offline") {
		t.Fatalf("offline: %q", why)
	}
	g(t, repo, "remote", "set-url", "origin", origin)

	if err := Restore(ctx, e); err != nil {
		t.Fatal(err)
	}
	if g(t, origin, "rev-parse", "refs/heads/pushed") != e.RemoteSHA || g(t, repo, "rev-parse", "pushed") != e.SHA {
		t.Error("remote or local branch not back")
	}
}
