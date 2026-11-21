package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"github.com/zanthrash/arborist/internal/row"
)

// markKey is a row's identity for marks: repo + branch, or repo + worktree
// path for a detached HEAD. It survives rescans and re-sorts.
func markKey(r row.Row) string {
	if r.Branch != "" {
		return r.RepoPath + "\x00" + r.Branch
	}
	return r.RepoPath + "\x00@" + r.WorktreePath
}

func (m Model) isMarked(r row.Row) bool { return m.marks[markKey(r)] }

// Marked returns the marked rows in list order. Cleanup (task 010) acts on
// these; it still decides force per row (Review rows can be marked by hand).
func (m Model) Marked() []row.Row {
	if len(m.marks) == 0 {
		return nil
	}
	var out []row.Row
	for _, r := range m.rows {
		if m.marks[markKey(r)] {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) setMark(r row.Row, on bool) {
	if m.marks == nil {
		m.marks = map[string]bool{}
	}
	if on && r.Bucket != row.Protected {
		m.marks[markKey(r)] = true
	} else {
		delete(m.marks, markKey(r))
	}
}

// toggleRow is space on the items pane: Protected rows can't be marked.
func (m *Model) toggleRow(gs []group) {
	if m.gcur >= len(gs) || m.icur >= len(gs[m.gcur].rows) {
		return
	}
	r := gs[m.gcur].rows[m.icur]
	if r.Bucket == row.Protected && !m.isMarked(r) {
		m.toast = "🔒 " + displayName(r) + " is protected — it can't be cleaned"
		return
	}
	m.setMark(r, !m.isMarked(r))
	m.icur = min(m.icur+1, len(gs[m.gcur].rows)-1)
}

// markGroup is space on the groups pane: marks the group's Ready-to-clean
// rows, or unmarks them if they all are already.
func (m *Model) markGroup(gs []group) {
	if m.gcur >= len(gs) {
		return
	}
	var ready []row.Row
	all := true
	for _, r := range gs[m.gcur].rows {
		if r.Bucket == row.Cleanable {
			ready = append(ready, r)
			all = all && m.isMarked(r)
		}
	}
	if len(ready) == 0 {
		m.toast = "nothing ready to clean in " + gs[m.gcur].name
		return
	}
	for _, r := range ready {
		m.setMark(r, !all)
	}
	verb := "marked"
	if all {
		verb = "unmarked"
	}
	m.toast = fmt.Sprintf("%s %d ready to clean in %s", verb, len(ready), gs[m.gcur].name)
}

// markAll is `a`: every Ready-to-clean row, never Review or Protected.
func (m *Model) markAll() {
	n := 0
	for _, r := range m.rows {
		if r.Bucket == row.Cleanable {
			m.setMark(r, true)
			n++
		}
	}
	m.toast = fmt.Sprintf("marked all %d ready to clean", n)
}

// pruneMarks drops marks whose row is gone or became Protected.
func (m *Model) pruneMarks() {
	if len(m.marks) == 0 {
		return
	}
	keep := make(map[string]bool, len(m.marks))
	for _, r := range m.rows {
		if k := markKey(r); m.marks[k] && r.Bucket != row.Protected {
			keep[k] = true
		}
	}
	m.marks = keep
}

func displayName(r row.Row) string {
	if r.Branch == "" {
		return "(detached " + short(r.Head) + ")"
	}
	return r.Branch
}

func (m Model) marker(r row.Row) string {
	if m.isMarked(r) {
		return lipgloss.NewStyle().Foreground(cAccent).Render("◉")
	}
	return dim.Render("○")
}
