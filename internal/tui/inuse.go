package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/inuse"
	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

// inUseMsg is one process snapshot: worktree path → who is inside it.
// Worktrees nobody is in are absent.
type inUseMsg map[string]inuse.Use

// checkInUse snapshots every process cwd (~2 ms) off the UI loop. A
// failed snapshot is dropped: rows keep their last known state.
func checkInUse(rows []row.Row) tea.Cmd {
	var wts []string
	for _, r := range rows {
		if r.WorktreePath != "" && !r.Prunable {
			wts = append(wts, r.WorktreePath)
		}
	}
	return func() tea.Msg {
		use, err := inuse.Check(wts)
		if err != nil {
			return nil
		}
		return inUseMsg(use)
	}
}

// applyInUse sets InUse/InUseBy from the latest snapshot and re-classifies
// only rows that changed.
func applyInUse(rows []row.Row, use inUseMsg) {
	for i := range rows {
		r := &rows[i]
		var by string
		if u, ok := use[r.WorktreePath]; ok && r.WorktreePath != "" {
			by = u.Label()
		}
		if r.InUse == (by != "") && r.InUseBy == by {
			continue
		}
		r.InUse, r.InUseBy = by != "", by
		row.Classify(r, scan.Protected)
	}
}

// inUseLine is the details pane's "In use" value.
func inUseLine(r *row.Row) string {
	if !r.InUse {
		return dim.Render("no")
	}
	if r.InUseBy == "" {
		return "yes"
	}
	return r.InUseBy
}
