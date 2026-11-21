// Package tui is the three-pane screen: groups | items | details (spec §7).
package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

const (
	paneGroups = iota
	paneItems
)

type group struct {
	name string
	rows []row.Row
}

// Model is the Bubble Tea model. All slow work must arrive as tea.Msg from a
// tea.Cmd, never run inside Update (key response ≤ 50 ms, spec §12).
type Model struct {
	rows       []row.Row
	focus      int
	gcur, icur int
	w, h       int

	scanCh     <-chan scan.Result
	scanning   bool
	repos      int
	unreadable int
	errs       int
}

func New(rows []row.Row) Model { return Model{rows: rows, w: 120, h: 30} }

// NewScanning starts empty and fills rows as the scan streams them in.
func NewScanning(ch <-chan scan.Result) Model {
	return Model{scanCh: ch, scanning: true, w: 120, h: 30}
}

type scanMsg scan.Result

func next(ch <-chan scan.Result) tea.Cmd {
	return func() tea.Msg {
		r, ok := <-ch
		if !ok {
			return scanMsg{Done: true}
		}
		return scanMsg(r)
	}
}

func (m Model) Init() tea.Cmd {
	if m.scanCh == nil {
		return nil
	}
	return next(m.scanCh)
}

// ponytail: grouped by bucket only; g/s cycling arrives in task 009.
func (m Model) groups() []group {
	var gs []group
	for _, b := range []row.Bucket{row.Cleanable, row.Review, row.Protected} {
		g := group{name: b.String()}
		for _, r := range m.rows {
			if r.Bucket == b {
				g.rows = append(g.rows, r)
			}
		}
		if len(g.rows) > 0 {
			gs = append(gs, g)
		}
	}
	return gs
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case scanMsg:
		if msg.Done {
			m.scanning, m.unreadable = false, msg.Unreadable
			return m, nil
		}
		m.repos++
		if msg.Err != nil {
			m.errs++
		}
		m.rows = append(m.rows, msg.Rows...) // appended: cursor indexes stay put
		return m, next(m.scanCh)
	case tea.KeyMsg:
		gs := m.groups()
		n := 0
		if m.gcur < len(gs) {
			n = len(gs[m.gcur].rows)
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "tab":
			m.focus = 1 - m.focus
		case "l", "right":
			m.focus = paneItems
		case "h", "left":
			m.focus = paneGroups
		case "j", "down":
			if m.focus == paneGroups {
				m.gcur, m.icur = min(max(len(gs)-1, 0), m.gcur+1), 0
			} else {
				m.icur = min(max(n-1, 0), m.icur+1)
			}
		case "k", "up":
			if m.focus == paneGroups {
				m.gcur, m.icur = max(0, m.gcur-1), 0
			} else {
				m.icur = max(0, m.icur-1)
			}
		}
	}
	return m, nil
}

var (
	cDim    = lipgloss.Color("243")
	cAccent = lipgloss.Color("213")
	cSel    = lipgloss.Color("237")
	dim     = lipgloss.NewStyle().Foreground(cDim)
	title   = lipgloss.NewStyle().Bold(true).Foreground(cAccent)

	bucketColor = map[row.Bucket]lipgloss.Color{row.Cleanable: "78", row.Review: "221", row.Protected: "243"}
)

func (m Model) View() string {
	gs := m.groups()
	header := title.Render("arborist") + dim.Render(m.status())
	footer := dim.Render("tab/h/l pane  j/k move  q quit")
	if len(gs) == 0 {
		if m.scanning {
			return header + "\n\n" + footer
		}
		return header + "\n\nall clean 🎉\n\n" + footer
	}
	g := gs[m.gcur]
	var sel *row.Row
	if m.icur < len(g.rows) {
		sel = &g.rows[m.icur]
	}

	lw, rw := 26, 44
	mw := max(30, m.w-lw-rw-6)
	ph := max(3, m.h-4)
	pane := func(focused bool, w int, name, body string) string {
		bc := cDim
		if focused {
			bc = cAccent
		}
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(bc).
			Width(w).Height(ph).MaxHeight(ph + 2).Render(title.Render(name) + "\n" + body)
	}
	line := func(s string, w int, on bool) string {
		st := lipgloss.NewStyle().Width(w).MaxWidth(w)
		if on {
			st = st.Background(cSel)
		}
		return st.Render(s)
	}

	var left, mid []string
	for i, gg := range gs {
		left = append(left, line(fmt.Sprintf(" %s %s", gg.name, dim.Render(fmt.Sprint(len(gg.rows)))), lw, i == m.gcur))
	}
	s, e := window(len(g.rows), m.icur, ph-1)
	for i := s; i < e; i++ {
		r := g.rows[i]
		dot := lipgloss.NewStyle().Foreground(bucketColor[r.Bucket]).Render("●")
		name := r.Branch
		if name == "" {
			name = "(detached " + short(r.Head) + ")"
		}
		mid = append(mid, line(fmt.Sprintf(" %s %-28s %-12s %-8s %s", dot, trunc(name, 28), trunc(r.Repo, 12), badges(r), dim.Render(age(r.LastCommit))),
			mw, i == m.icur && m.focus == paneItems))
	}

	body := lipgloss.JoinHorizontal(lipgloss.Top,
		pane(m.focus == paneGroups, lw, "Groups", strings.Join(left, "\n")),
		pane(m.focus == paneItems, mw, g.name, strings.Join(mid, "\n")),
		pane(false, rw, "Details", details(sel)),
	)
	return header + "\n" + body + "\n" + footer
}

func (m Model) status() string {
	s := fmt.Sprintf("  %d repos · %d rows", m.repos, len(m.rows))
	if m.scanning {
		s = fmt.Sprintf("  scanning… %d repos · %d rows", m.repos, len(m.rows))
	}
	if m.errs > 0 {
		s += fmt.Sprintf(" · %d repos unreadable by git", m.errs)
	}
	if m.unreadable > 0 {
		s += fmt.Sprintf(" · %d folders not readable", m.unreadable)
	}
	return s
}

func details(r *row.Row) string {
	if r == nil {
		return ""
	}
	kv := func(k, v string) string { return dim.Render(fmt.Sprintf("%-10s", k)) + v }
	wt := r.WorktreePath
	switch {
	case wt == "":
		wt = dim.Render("— branch only")
	case r.Prunable:
		wt += dim.Render(" (folder gone)")
	}
	br := r.Branch
	if br == "" {
		br = dim.Render("detached @ " + short(r.Head))
	}
	out := []string{
		kv("Branch", br), kv("Repo", r.RepoPath), kv("Worktree", wt), kv("Tool", r.Tool),
		kv("Status", lipgloss.NewStyle().Foreground(bucketColor[r.Bucket]).Render(r.Status)),
		kv("Commit", age(r.LastCommit)+" ago"),
		kv("Touched", touched(r)),
		kv("Dirty", count(r.Dirty, "file")),
		kv("Unpushed", count(r.Unpushed, "commit")),
		kv("vs default", fmt.Sprintf("%d ahead · %d behind", r.Ahead, r.Behind)),
		"", title.Render("Why"),
	}
	for _, why := range r.Reasons {
		out = append(out, " • "+why)
	}
	return strings.Join(out, "\n")
}

// window returns the [start,end) slice of n items that keeps cur visible in h lines.
func window(n, cur, h int) (int, int) {
	if h <= 0 || n <= h {
		return 0, n
	}
	s := min(max(0, cur-h/2), n-h)
	return s, s + h
}

func short(sha string) string { return sha[:min(7, len(sha))] }

func trunc(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func age(t time.Time) string {
	d := int(time.Since(t).Hours() / 24)
	switch {
	case d < 1:
		return "today"
	case d < 14:
		return fmt.Sprintf("%dd", d)
	case d < 60:
		return fmt.Sprintf("%dw", d/7)
	}
	return fmt.Sprintf("%dmo", d/30)
}
