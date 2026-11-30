package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/clean"
	"github.com/zanthrash/arborist/internal/row"
)

func TestUndoFlow(t *testing.T) {
	now := time.Now().Add(-time.Hour)
	es := []clean.Entry{
		{Batch: "b1", Time: now, Repo: "/r", Branch: "back", SHA: "1111111", TrashPath: "/T/back", Worktree: "/w/back"},
		{Batch: "b1", Time: now, Repo: "/r", Branch: "gone", SHA: "2222222", TrashPath: "/T/gone", Worktree: "/w/gone"},
		{Batch: "b1", Time: now, Repo: "/r", Branch: "racy", SHA: "3333333"},
	}
	var restored []string
	var marked []clean.Outcome
	readHistory = func() ([]clean.Entry, error) { return es, nil }
	canRestore = func(_ context.Context, e clean.Entry) string {
		if e.Branch == "gone" {
			return "can't restore: folder no longer in Trash"
		}
		return ""
	}
	restoreFn = func(_ context.Context, e clean.Entry) error {
		if e.Branch == "racy" {
			return errors.New("can't restore: branch name racy is taken")
		}
		restored = append(restored, e.Branch)
		return nil
	}
	markUndo = func(_ string, o []clean.Outcome, _ time.Time) error { marked = o; return nil }
	t.Cleanup(func() {
		readHistory, canRestore, restoreFn, markUndo = clean.ReadHistory, clean.CanRestore, clean.Restore, clean.MarkUndo
	})

	m := New([]row.Row{{RepoPath: "/r", Repo: "r", Branch: "back", Bucket: row.Review}})
	m, cmd := key(m, "U")
	nm, _ := m.Update(cmd())
	m = nm.(Model)
	if m.undo.box == nil {
		t.Fatal("undo box not open")
	}
	v := m.View()
	for _, want := range []string{"Undo the cleanup from", "Will come back (2)", "Can't come back (1)", "folder no longer in Trash", "Nothing is overwritten"} {
		if !strings.Contains(v, want) {
			t.Errorf("box missing %q", want)
		}
	}
	m, _ = key(m, "x") // swallowed by the box
	if m.clean.box != nil {
		t.Fatal("x opened cleanup over the undo box")
	}

	m, cmd = key(m, "y")
	for range 10 {
		msg := cmd().(undoMsg)
		var c tea.Cmd
		nm, c = m.Update(msg)
		m = nm.(Model)
		if msg.done {
			break
		}
		cmd = c
	}
	if strings.Join(restored, ",") != "back" {
		t.Fatalf("restored %v", restored)
	}
	if len(marked) != 3 || marked[0].Why != "" || marked[1].Why == "" || marked[2].Why == "" {
		t.Fatalf("marked %+v", marked)
	}
	if !strings.Contains(m.toast, "restored 1 · 2 couldn't come back") {
		t.Fatalf("toast = %q", m.toast)
	}
	if !strings.Contains(m.View(), "↩ back") {
		t.Error("restored row not tagged")
	}
	m, _ = key(m, "r")
	if strings.Contains(m.View(), "↩ back") {
		t.Error("restored tag should clear on rescan")
	}

	readHistory = func() ([]clean.Entry, error) { return nil, nil }
	m, cmd = key(m, "U")
	nm, _ = m.Update(cmd())
	if m = nm.(Model); m.undo.box != nil || !strings.Contains(m.toast, "nothing to undo") {
		t.Fatalf("empty history: box=%v toast=%q", m.undo.box != nil, m.toast)
	}
}
