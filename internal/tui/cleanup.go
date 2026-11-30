package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/zanthrash/arborist/internal/clean"
	"github.com/zanthrash/arborist/internal/row"
)

// cleanState is `x`: the confirm box, then the running batch (spec §7, §8).
type cleanState struct {
	box     *confirmBox
	running bool
	ch      <-chan cleanMsg
	total   int
	ok, bad []string // finished rows, for the progress line
	rescan  bool     // rescan once the current scan ends

	deleteRemote bool // config delete_remote; kept across batches
}

// WithDeleteRemote turns on config delete_remote: cleanup also deletes the
// branch each row tracks on its remote.
func (m Model) WithDeleteRemote(on bool) Model {
	m.clean.deleteRemote = on
	return m
}

type confirmBox struct {
	rows  []row.Row // marked rows when x was pressed
	force bool
}

type cleanMsg struct {
	r    row.Row
	err  error
	done bool
}

// cleanFn is swapped in tests.
var cleanFn = clean.Clean

// cleanUpdate runs before everything else so an open box swallows keys.
func (m Model) cleanUpdate(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case cleanMsg:
		return m.onCleaned(msg)
	case tea.KeyMsg:
		if m.clean.box != nil {
			return m.boxKey(msg.String())
		}
		if msg.String() != "x" {
			return m, nil, false
		}
		switch {
		case m.clean.running || m.undo.running:
			m.toast = "wait for the current cleanup or undo to finish"
		case len(m.Marked()) == 0:
			m.toast = "nothing marked — space to mark, a to mark everything ready"
		default:
			m.toast = ""
			m.clean.box = &confirmBox{rows: m.Marked()}
		}
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) boxKey(k string) (Model, tea.Cmd, bool) {
	b := m.clean.box
	switch k {
	case "f":
		b.force = !b.force
	case "esc", "n", "q":
		m.clean.box = nil
	case "y", "enter":
		do, _, _ := clean.Plan(b.rows, b.force)
		m.clean.box = nil
		if len(do) == 0 {
			m.toast = "nothing to clean — rows that need force are skipped unless you press f"
			return m, nil, true
		}
		return m.startClean(do, b.force)
	case "ctrl+c":
		return m, tea.Quit, true
	}
	return m, nil, true
}

// startClean removes rows from the list at once (optimistic) and cleans
// them one by one off the UI loop. Failures come back with the rescan.
func (m Model) startClean(do []row.Row, force bool) (Model, tea.Cmd, bool) {
	gone := map[string]bool{}
	for _, r := range do {
		gone[markKey(r)] = true
		delete(m.marks, markKey(r))
	}
	m.keepCursor(func() {
		keep := m.rows[:0:0]
		for _, r := range m.rows {
			if !gone[markKey(r)] {
				keep = append(keep, r)
			}
		}
		m.rows = keep
	})
	ch := make(chan cleanMsg, len(do)+1)
	batch := clean.NewBatch()
	delRemote := m.clean.deleteRemote
	go func() {
		// ponytail: one row at a time; parallel per-repo if big batches feel slow.
		for _, r := range do {
			_, err := cleanFn(context.Background(), r, force, delRemote, batch)
			ch <- cleanMsg{r: r, err: err}
		}
		ch <- cleanMsg{done: true}
		close(ch)
	}()
	m.clean = cleanState{running: true, ch: ch, total: len(do), deleteRemote: delRemote}
	m.toast = m.progress()
	return m, waitClean(ch), true
}

func waitClean(ch <-chan cleanMsg) tea.Cmd {
	return func() tea.Msg { return <-ch }
}

func (m Model) onCleaned(msg cleanMsg) (Model, tea.Cmd, bool) {
	if !msg.done {
		if msg.err != nil {
			m.clean.bad = append(m.clean.bad, "✗ "+displayName(msg.r)+": "+msg.err.Error())
		} else {
			m.clean.ok = append(m.clean.ok, "✓ "+displayName(msg.r))
		}
		m.toast = m.progress()
		return m, waitClean(m.clean.ch), true
	}
	m.clean.running = false
	m.toast = m.progress()
	return m, m.rescanAfterChange(), true
}

// rescanAfterChange re-checks only what changed: the fingerprint refresh
// re-reads just the repos we touched (spec §8). Failed rows come back with it.
func (m *Model) rescanAfterChange() tea.Cmd {
	if m.start == nil {
		return nil
	}
	if m.scanning {
		m.clean.rescan = true
		return nil
	}
	m.scanning = true
	return startScan(m.start)
}

// afterScanDone is called when a scan ends: run the rescan cleanup asked for.
func (m *Model) afterScanDone() tea.Cmd {
	if !m.clean.rescan || m.start == nil {
		return nil
	}
	m.clean.rescan, m.scanning = false, true
	return startScan(m.start)
}

func (m Model) progress() string {
	c := m.clean
	n := len(c.ok) + len(c.bad)
	var s string
	if c.running {
		s = fmt.Sprintf("cleaning %d/%d…", n, c.total)
	} else {
		s = fmt.Sprintf("cleaned %d · %d failed", len(c.ok), len(c.bad))
	}
	if len(c.bad) > 0 {
		s += "  " + strings.Join(c.bad, "  ")
	} else if len(c.ok) > 0 {
		s += "  " + c.ok[len(c.ok)-1]
	}
	return s
}

var (
	warn  = lipgloss.NewStyle().Foreground(lipgloss.Color("221"))
	green = lipgloss.NewStyle().Foreground(lipgloss.Color("78"))
)

// confirmView is the box: what gets cleaned, what needs force (with every
// reason), what is never cleaned, plus Trash size and branch count.
func (m Model) confirmView() string {
	b := m.clean.box
	do, needForce, never := clean.Plan(b.rows, b.force)
	var out []string
	line := func(mark string, r row.Row) string {
		return fmt.Sprintf(" %s %-30s %-14s %s", mark, trunc(displayName(r), 30), trunc(r.Repo, 14), dim.Render(r.Status))
	}
	reasons := func(r row.Row) {
		for _, why := range r.Reasons {
			out = append(out, dim.Render("     • "+why))
		}
	}
	var size int64
	wts, branches, remotes := 0, 0, 0
	out = append(out, title.Render(fmt.Sprintf("Clean %d of %d marked?", len(do), len(b.rows))), "")
	if len(do) > 0 {
		out = append(out, green.Render(fmt.Sprintf("Will clean (%d)", len(do))))
		for _, r := range do {
			mark := green.Render("✓")
			if r.ForceNeeded {
				mark = warn.Render("!")
			}
			out = append(out, line(mark, r))
			if r.ForceNeeded {
				reasons(r)
			}
			if r.WorktreePath != "" && !r.Prunable {
				wts++
				size += max(r.SizeBytes, 0)
			}
			if r.Branch != "" {
				branches++
				// ponytail: count from scan data; Clean re-checks live and may keep some.
				if r.Upstream != "" && !r.UpstreamGone {
					remotes++
				}
			}
		}
	}
	if len(needForce) > 0 {
		out = append(out, "", warn.Render(fmt.Sprintf("Skipped — need a look (%d) · press f to force", len(needForce))))
		for _, r := range needForce {
			out = append(out, line(warn.Render("!"), r))
			reasons(r)
		}
	}
	if len(never) > 0 {
		out = append(out, "", dim.Render(fmt.Sprintf("Never cleaned (%d)", len(never))))
		for _, r := range never {
			out = append(out, line("🔒", r))
		}
	}
	out = append(out, "", fmt.Sprintf("%s to Trash (%d worktrees) · %d branches deleted · logged for undo", human(size), wts, branches))
	if m.clean.deleteRemote {
		out = append(out, warn.Render(fmt.Sprintf("Remote branches will be deleted too (%d) — undo will push them back", remotes)))
	}
	force := "f force: off"
	if b.force {
		force = warn.Render("f force: ON")
	}
	out = append(out, dim.Render("y/enter clean · ")+force+dim.Render(" · esc cancel"))
	tail := 2 // size (+ remote warning) + keys lines always shown
	if m.clean.deleteRemote {
		tail = 3
	}
	if limit := max(m.h-6, 8); len(out) > limit {
		cut := limit - tail - 1
		out = append(append(out[:cut:cut], dim.Render(fmt.Sprintf(" … %d more lines", len(out)-cut-tail))), out[len(out)-tail:]...)
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Padding(0, 1).
		MaxWidth(m.w).Render(strings.Join(out, "\n"))
	return lipgloss.Place(m.w, max(m.h-2, 3), lipgloss.Center, lipgloss.Center, box)
}
