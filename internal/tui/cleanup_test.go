package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/clean"
	"github.com/zanthrash/arborist/internal/row"
)

func key(m Model, k string) (Model, tea.Cmd) {
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	nm, cmd := m.Update(msg)
	return nm.(Model), cmd
}

// drain feeds cleanMsgs back until the batch is done.
func drain(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for range 20 {
		msg, ok := cmd().(cleanMsg)
		if !ok {
			t.Fatal("expected cleanMsg")
		}
		nm, next := m.Update(msg)
		m = nm.(Model)
		if msg.done {
			return m
		}
		cmd = next
	}
	t.Fatal("batch never finished")
	return m
}

func TestCleanupFlow(t *testing.T) {
	var mu sync.Mutex
	var cleaned []string
	var forced []bool
	cleanFn = func(_ context.Context, r row.Row, force, _ bool, _ string) (clean.Entry, error) {
		mu.Lock()
		defer mu.Unlock()
		cleaned, forced = append(cleaned, r.Branch), append(forced, force)
		if r.Branch == "fails" {
			return clean.Entry{}, errors.New("in use right now by zsh")
		}
		return clean.Entry{}, nil
	}
	t.Cleanup(func() { cleanFn = clean.Clean })

	rows := []row.Row{
		{RepoPath: "/r", Repo: "r", Branch: "ok", Head: "1", Bucket: row.Cleanable, Status: "Merged", WorktreePath: "/w/ok", SizeBytes: 2 << 20},
		{RepoPath: "/r", Repo: "r", Branch: "fails", Head: "2", Bucket: row.Cleanable, Status: "Merged"},
		{RepoPath: "/r", Repo: "r", Branch: "dirty", Head: "3", Bucket: row.Review, Status: "Dirty", ForceNeeded: true, Reasons: []string{"2 uncommitted files"}},
		{RepoPath: "/r", Repo: "r", Branch: "main", Head: "4", Bucket: row.Protected, Status: "Protected"},
	}
	m := New(rows)

	m, _ = key(m, "x")
	if m.clean.box != nil || !strings.Contains(m.toast, "nothing marked") {
		t.Fatal("x with nothing marked should only hint")
	}

	for _, r := range rows {
		m.setMark(r, true) // Protected silently refused by setMark
	}
	m, _ = key(m, "x")
	if m.clean.box == nil {
		t.Fatal("box not open")
	}
	v := m.View()
	for _, want := range []string{"Clean 2 of 3 marked?", "Will clean (2)", "press f to force", "2 uncommitted files", "2M to Trash (1 worktrees)", "2 branches deleted"} {
		if !strings.Contains(v, want) {
			t.Errorf("box missing %q", want)
		}
	}
	m, _ = key(m, "a") // swallowed by the box
	m, _ = key(m, "esc")
	if m.clean.box != nil || len(m.rows) != 4 {
		t.Fatal("esc should close the box and change nothing")
	}

	m, _ = key(m, "x")
	m, cmd := key(m, "y")
	if len(m.rows) != 2 || !m.clean.running { // ok + fails vanish; dirty skipped (no force); main stays
		t.Fatalf("optimistic removal: rows=%d running=%v", len(m.rows), m.clean.running)
	}
	m = drain(t, m, cmd)
	if strings.Join(cleaned, ",") != "ok,fails" || forced[0] {
		t.Fatalf("cleaned %v forced %v", cleaned, forced)
	}
	if !strings.Contains(m.toast, "cleaned 1 · 1 failed") || !strings.Contains(m.toast, "✗ fails: in use") {
		t.Fatalf("toast = %q", m.toast)
	}

	// Force: the dirty row goes, with force passed through.
	cleaned, forced = nil, nil
	m, _ = key(m, "x")
	m, _ = key(m, "f")
	if !strings.Contains(m.View(), "force: ON") {
		t.Fatal("force not shown")
	}
	m, cmd = key(m, "enter")
	m = drain(t, m, cmd)
	if strings.Join(cleaned, ",") != "dirty" || !forced[0] {
		t.Fatalf("forced run cleaned %v forced %v", cleaned, forced)
	}
	if len(m.rows) != 1 || m.rows[0].Branch != "main" {
		t.Fatalf("left = %+v", m.rows)
	}
}

func TestConfirmBoxDeleteRemote(t *testing.T) {
	var got []bool
	cleanFn = func(_ context.Context, _ row.Row, _, delRemote bool, _ string) (clean.Entry, error) {
		got = append(got, delRemote)
		return clean.Entry{}, nil
	}
	t.Cleanup(func() { cleanFn = clean.Clean })
	rows := []row.Row{
		{RepoPath: "/r", Repo: "r", Branch: "a", Head: "1", Bucket: row.Cleanable, Status: "Merged", Upstream: "refs/remotes/origin/a"},
		{RepoPath: "/r", Repo: "r", Branch: "b", Head: "2", Bucket: row.Cleanable, Status: "Merged"},
	}
	const line = "Remote branches will be deleted too (1) — undo will push them back"
	for _, on := range []bool{false, true} {
		got = nil
		m := New(rows).WithDeleteRemote(on)
		for _, r := range rows {
			m.setMark(r, true)
		}
		m, _ = key(m, "x")
		if strings.Contains(m.View(), line) != on {
			t.Errorf("delete_remote=%v: warning shown=%v", on, !on)
		}
		m, cmd := key(m, "y")
		drain(t, m, cmd) // rows cleaned one by one; got is read only after the batch ends
		if len(got) != 2 || got[0] != on || got[1] != on {
			t.Errorf("delete_remote=%v: cleanFn got %v", on, got)
		}
	}
}
