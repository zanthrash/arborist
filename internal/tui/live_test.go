package tui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

func rr(repo string, branches ...string) []row.Row {
	var out []row.Row
	for _, b := range branches {
		out = append(out, row.Row{Repo: repo, RepoPath: "/" + repo, Branch: b, Bucket: row.Review})
	}
	return out
}

var keyR = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")}

func send(m Model, msg any) Model {
	nm, _ := m.Update(msg)
	return nm.(Model)
}

func TestLiveInPlace(t *testing.T) {
	starts := 0
	start := func() <-chan scan.Result { starts++; return make(chan scan.Result) }
	m := NewLive(append(rr("x", "x1", "x2"), rr("y", "y1", "y2")...), start)
	if !m.scanning || m.Init() == nil {
		t.Fatal("live model should start scanning")
	}
	m = press(m, "l", "j", "j", "j") // cursor on y2
	sel := func() string { return m.groups()[m.gcur].rows[m.icur].Branch }
	if sel() != "y2" {
		t.Fatalf("setup: on %s", sel())
	}

	m = send(m, scanMsg{RepoPath: "/x", Rows: rr("x", "x1", "x2", "x3")}) // x grows above cursor
	if sel() != "y2" || len(m.rows) != 5 || m.rows[2].Branch != "x3" {
		t.Fatalf("after grow: on %s, rows %d", sel(), len(m.rows))
	}
	m = send(m, scanMsg{RepoPath: "/x", Gone: true})
	if sel() != "y2" || len(m.rows) != 2 {
		t.Fatalf("after gone: on %s, rows %d", sel(), len(m.rows))
	}
	m = send(m, scanMsg{RepoPath: "/z", Rows: rr("z", "z1")}) // new repo appended
	if sel() != "y2" || m.rows[2].Branch != "z1" {
		t.Fatalf("after new: on %s", sel())
	}
	m = send(m, scanMsg{RepoPath: "/y", Err: fmt.Errorf("boom")}) // error keeps old rows
	if sel() != "y2" || m.errs != 1 {
		t.Fatalf("after err: on %s errs %d", sel(), m.errs)
	}

	if m = press(m, "r"); starts != 0 {
		t.Fatal("r while scanning should not start another scan")
	}
	m = send(m, scanMsg{Done: true})
	nm, cmd := m.Update(keyR)
	if cmd == nil || !nm.(Model).scanning {
		t.Fatal("r should start a rescan")
	}
	if _, ok := cmd().(scanStartMsg); !ok || starts != 1 {
		t.Fatal("rescan cmd should call start")
	}
}
