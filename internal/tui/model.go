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

	start      func() <-chan scan.Result // nil: static rows, no scanning
	scanCh     <-chan scan.Result
	scanning   bool
	checked    int // repos re-read this scan
	unreadable int
	errs       int
	inUse      inUseMsg // latest process snapshot; nil until the first one

	pr prState // PR column (pr.go)

	triage // sort, group, marks, sizes (sortgroup.go, marks.go, size.go)

	clean cleanState // x: confirm box + running batch (cleanup.go)
	undo  undoState  // U: undo box + running restore (undo.go)
}

func New(rows []row.Row) Model { return Model{rows: rows, w: 120, h: 30} }

// NewLive paints the cached rows at once, then runs start() in the
// background; each result replaces its repo's rows in place. `r` reruns it.
func NewLive(cached []row.Row, start func() <-chan scan.Result) Model {
	m := Model{rows: cached, start: start, scanning: true, w: 120, h: 30}
	m.sizer = newSizer()
	m.queueSizes("")
	return m
}

type scanMsg scan.Result

type scanStartMsg struct{ ch <-chan scan.Result }

func startScan(start func() <-chan scan.Result) tea.Cmd {
	return func() tea.Msg { return scanStartMsg{start()} }
}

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
	if m.start == nil {
		return tea.Batch(m.prFetch(), m.triageInit())
	}
	return tea.Batch(startScan(m.start), checkInUse(m.rows), m.prFetch(), m.triageInit())
}

// groups splits the rows by the current grouping and sort (sortgroup.go).
func (m Model) groups() []group { return m.grouped() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var done bool
	if m.clean.box == nil { // an open cleanup box owns the keys
		if m, cmd, done = m.undoUpdate(msg); done {
			return m, cmd
		}
	}
	if m, cmd, done = m.cleanUpdate(msg); done {
		return m, cmd
	}
	if m, cmd, done = m.triageUpdate(msg); done {
		return m, cmd
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case prMsg:
		return m.onPR(msg)
	case prTickMsg:
		return m.onPRTick(msg)
	case scanStartMsg:
		m.scanCh, m.scanning, m.checked, m.errs = msg.ch, true, 0, 0
		return m, next(m.scanCh)
	case scanMsg:
		if msg.Done {
			m.scanning, m.unreadable = false, msg.Unreadable
			return m, tea.Batch(checkInUse(m.rows), m.prFetch(), m.afterScanDone())
		}
		m.checked++
		switch {
		case msg.Err != nil:
			m.errs++ // keep the old rows
		case msg.Gone:
			m.keepCursor(func() { m.rows = replaceRepo(m.rows, msg.RepoPath, nil) })
		default:
			rows := m.pr.reapply(msg.Rows)
			if m.inUse != nil {
				applyInUse(rows, m.inUse)
			}
			m.keepCursor(func() { m.rows = replaceRepo(m.rows, msg.RepoPath, rows) })
		}
		return m, tea.Batch(next(m.scanCh), m.afterRepo(msg.RepoPath))
	case inUseMsg:
		m.inUse = msg
		m.keepCursor(func() { applyInUse(m.rows, msg) })
	case tea.KeyMsg:
		gs := m.groups()
		n := 0
		if m.gcur < len(gs) {
			n = len(gs[m.gcur].rows)
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "r": // ponytail: ignored while a scan runs; no cancel-and-restart
			if m.start != nil && !m.scanning {
				m.scanning = true
				return m, startScan(m.start)
			}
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

// replaceRepo swaps repo's rows for rs where its first row was (appends if
// new; rs nil removes it).
func replaceRepo(rows []row.Row, repo string, rs []row.Row) []row.Row {
	out := make([]row.Row, 0, len(rows)+len(rs))
	placed := false
	for _, r := range rows {
		if r.RepoPath != repo {
			out = append(out, r)
		} else if !placed {
			out, placed = append(out, rs...), true
		}
	}
	if !placed {
		out = append(out, rs...)
	}
	return out
}

func rowKey(r row.Row) string { return r.RepoPath + "\x00" + r.Branch + "\x00" + r.WorktreePath }

// keepCursor runs change, then puts the cursor back on the same group and
// row, so streamed updates never move the selection (spec §2).
func (m *Model) keepCursor(change func()) {
	gs := m.groups()
	var gname, key string
	if m.gcur < len(gs) {
		gname = gs[m.gcur].name
		if m.icur < len(gs[m.gcur].rows) {
			key = rowKey(gs[m.gcur].rows[m.icur])
		}
	}
	change()
	gs = m.groups()
	for gi, g := range gs {
		if g.name != gname {
			continue
		}
		m.gcur, m.icur = gi, min(m.icur, max(len(g.rows)-1, 0))
		for i, r := range g.rows {
			if rowKey(r) == key {
				m.icur = i
			}
		}
		return
	}
	m.gcur, m.icur = min(m.gcur, max(len(gs)-1, 0)), 0 // group emptied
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
	header := title.Render("arborist") + dim.Render(m.status()) + m.triageStatus() + m.sortGroupLabel()
	footer := m.footerLine()
	if m.clean.box != nil {
		return header + "\n" + m.confirmView() + "\n" + footer
	}
	if m.undo.box != nil {
		return header + "\n" + m.undoView() + "\n" + footer
	}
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
		dot := m.marker(r) + " " + lipgloss.NewStyle().Foreground(bucketColor[r.Bucket]).Render("●")
		name := r.Branch
		if name == "" {
			name = "(detached " + short(r.Head) + ")"
		}
		if m.undo.restored[markKey(r)] {
			name = "↩ " + name // restored, until the next rescan
		}
		mid = append(mid, line(fmt.Sprintf(" %s %-28s %-12s %-8s %-12s %s %s", dot, trunc(name, 28), trunc(r.Repo, 12), badges(r), m.pr.cell(r), dim.Render(fmt.Sprintf("%-5s", age(r.LastCommit))), m.sizeCell(r)),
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
	repos := map[string]bool{}
	for _, r := range m.rows {
		repos[r.RepoPath] = true
	}
	s := fmt.Sprintf("  %d repos · %d rows", len(repos), len(m.rows))
	if m.scanning {
		s = fmt.Sprintf("  scanning… %d updated · %d repos · %d rows", m.checked, len(repos), len(m.rows))
	}
	if m.errs > 0 {
		s += fmt.Sprintf(" · %d repos unreadable by git", m.errs)
	}
	if m.unreadable > 0 {
		s += fmt.Sprintf(" · %d folders not readable", m.unreadable)
	}
	return s + m.pr.hint()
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
		kv("In use", inUseLine(r)),
		kv("Dirty", count(r.Dirty, "file")),
		kv("Unpushed", count(r.Unpushed, "commit")),
		kv("vs default", vsDefault(r)),
		kv("PR", prDetail(r)),
		"", title.Render("Why"),
	}
	for _, why := range r.Reasons {
		out = append(out, " • "+why)
	}
	if r.ForceNeeded {
		out = append(out, dim.Render(" cleans only with force"))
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
