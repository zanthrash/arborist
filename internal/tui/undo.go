package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/zanthrash/arborist/internal/clean"
)

// undoState is `U`: undo the newest not-yet-undone batch (spec §9).
type undoState struct {
	box      *undoBox
	running  bool
	ch       <-chan undoMsg
	restored map[string]bool // markKey → tagged "restored" until the user rescans
}

type undoBox struct {
	batch string
	when  time.Time
	items []clean.Entry
	whys  []string // per item: "" = can come back
}

type undoPlanMsg struct {
	box *undoBox
	err error
}

type undoMsg struct {
	e    clean.Entry
	err  error
	done bool
}

// Swapped in tests.
var (
	readHistory = clean.ReadHistory
	canRestore  = clean.CanRestore
	restoreFn   = clean.Restore
	markUndo    = clean.MarkUndo
)

// planUndo reads the log and pre-checks every item, off the UI loop.
func planUndo() tea.Msg {
	es, err := readHistory()
	if err != nil {
		return undoPlanMsg{err: err}
	}
	batch, items := clean.LastBatch(es, time.Now())
	if batch == "" {
		return undoPlanMsg{}
	}
	b := &undoBox{batch: batch, when: items[0].Time, items: items}
	for _, e := range items {
		b.whys = append(b.whys, canRestore(context.Background(), e))
	}
	return undoPlanMsg{box: b}
}

func (m Model) undoUpdate(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case undoPlanMsg:
		switch {
		case msg.err != nil:
			m.toast = "can't read history: " + msg.err.Error()
		case msg.box == nil:
			m.toast = "nothing to undo in the last 30 days"
		default:
			m.undo.box = msg.box
		}
		return m, nil, true
	case undoMsg:
		return m.onUndone(msg)
	case tea.KeyMsg:
		if m.undo.box != nil {
			return m.undoKey(msg.String())
		}
		if msg.String() == "r" {
			m.undo.restored = nil // tags last until the next rescan
			return m, nil, false
		}
		if msg.String() != "U" {
			return m, nil, false
		}
		if m.clean.running || m.undo.running {
			m.toast = "wait for the current cleanup or undo to finish"
			return m, nil, true
		}
		m.toast = "checking what can come back…"
		return m, planUndo, true
	}
	return m, nil, false
}

func (m Model) undoKey(k string) (Model, tea.Cmd, bool) {
	b := m.undo.box
	switch k {
	case "esc", "n", "q":
		m.undo.box = nil
		m.toast = ""
		return m, nil, true
	case "ctrl+c":
		return m, tea.Quit, true
	case "y", "enter":
	default:
		return m, nil, true
	}
	m.undo.box = nil
	ch := make(chan undoMsg, len(b.items)+1)
	go func() {
		var outs []clean.Outcome
		for i, e := range b.items {
			why := b.whys[i]
			if why == "" {
				if err := restoreFn(context.Background(), e); err != nil {
					why = err.Error()
				}
				ch <- undoMsg{e: e, err: errIf(why)}
			}
			outs = append(outs, clean.Outcome{E: e, Why: why})
		}
		err := markUndo(b.batch, outs, time.Now())
		ch <- undoMsg{done: true, err: err}
		close(ch)
	}()
	m.undo.running, m.undo.ch = true, ch
	m.clean.ok, m.clean.bad = nil, nil
	for i, e := range b.items {
		if b.whys[i] != "" {
			m.clean.bad = append(m.clean.bad, "✗ "+entryName(e)+": "+b.whys[i])
		}
	}
	m.toast = "undoing…"
	return m, waitUndo(ch), true
}

func errIf(why string) error {
	if why == "" {
		return nil
	}
	return fmt.Errorf("%s", why)
}

func waitUndo(ch <-chan undoMsg) tea.Cmd { return func() tea.Msg { return <-ch } }

func (m Model) onUndone(msg undoMsg) (Model, tea.Cmd, bool) {
	if !msg.done {
		if msg.err != nil {
			m.clean.bad = append(m.clean.bad, "✗ "+entryName(msg.e)+": "+msg.err.Error())
		} else {
			m.clean.ok = append(m.clean.ok, "↩ "+entryName(msg.e))
			if m.undo.restored == nil {
				m.undo.restored = map[string]bool{}
			}
			m.undo.restored[entryKey(msg.e)] = true
		}
		return m, waitUndo(m.undo.ch), true
	}
	m.undo.running = false
	m.toast = fmt.Sprintf("restored %d · %d couldn't come back", len(m.clean.ok), len(m.clean.bad))
	if len(m.clean.bad) > 0 {
		m.toast += "  " + strings.Join(m.clean.bad, "  ")
	}
	if msg.err != nil {
		m.toast += " · history not updated: " + msg.err.Error()
	}
	return m, m.rescanAfterChange(), true
}

func entryName(e clean.Entry) string {
	if e.Branch == "" {
		return "(detached " + short(e.SHA) + ")"
	}
	return e.Branch
}

// entryKey matches markKey for the row the entry will come back as.
func entryKey(e clean.Entry) string {
	if e.Branch != "" {
		return e.Repo + "\x00" + e.Branch
	}
	return e.Repo + "\x00@" + e.Worktree
}

func (m Model) undoView() string {
	b := m.undo.box
	var ok, no []string
	var pushes []string
	for i, e := range b.items {
		what := "branch"
		if e.TrashPath != "" {
			what = "folder + branch"
			if e.Branch == "" {
				what = "folder"
			}
		}
		l := fmt.Sprintf(" %-30s %-14s %s", trunc(entryName(e), 30), trunc(lastPart(e.Repo), 14), dim.Render(what))
		if b.whys[i] == "" {
			ok = append(ok, green.Render("↩")+l)
			if e.RemoteDeleted {
				pushes = append(pushes, entryName(e))
			}
		} else {
			no = append(no, warn.Render("✗")+l, dim.Render("     • "+b.whys[i]))
		}
	}
	out := []string{title.Render(fmt.Sprintf("Undo the cleanup from %s ago?", age(b.when))), ""}
	if len(ok) > 0 {
		out = append(out, green.Render(fmt.Sprintf("Will come back (%d)", len(ok))))
		out = append(out, ok...)
	}
	if len(no) > 0 {
		out = append(out, "", warn.Render(fmt.Sprintf("Can't come back (%d) — left as they are", len(no)/2)))
		out = append(out, no...)
	}
	if len(pushes) > 0 {
		out = append(out, "", warn.Render("Will push back to the remote: "+strings.Join(pushes, ", ")))
	}
	out = append(out, "", dim.Render("Nothing is overwritten. U again steps further back."),
		dim.Render("y/enter undo · esc cancel"))
	if limit := max(m.h-6, 8); len(out) > limit {
		out = append(append(out[:limit-3:limit-3], dim.Render(fmt.Sprintf(" … %d more lines", len(out)-limit+1))), out[len(out)-2:]...)
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Padding(0, 1).
		MaxWidth(m.w).Render(strings.Join(out, "\n"))
	return lipgloss.Place(m.w, max(m.h-2, 3), lipgloss.Center, lipgloss.Center, box)
}

func lastPart(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}
