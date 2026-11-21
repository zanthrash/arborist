package tui

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/gh"
	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

// PRFetcher looks up PR facts for rows; runs inside a tea.Cmd.
type PRFetcher func(rows []row.Row) gh.Update

// prState is the PR column's state. Facts survive rescans: a re-read repo's
// rows get them back as long as their tip hasn't moved.
type prState struct {
	fetch   PRFetcher // nil: no PR lookups (tests, static rows)
	gen     int
	loading bool
	facts   map[string]gh.Fact
	noAuth  bool
	offline bool
	frame   int
}

type prMsg struct {
	gen int
	gh.Update
}

type prTickMsg struct{ gen int }

var spin = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// WithPRs turns on PR lookups: one at start (for cached rows) and one after
// every scan.
func (m Model) WithPRs(f PRFetcher) Model {
	m.pr.fetch = f
	return m
}

// prFetch starts a lookup over a copy of the rows; nil if lookups are off.
func (m *Model) prFetch() tea.Cmd {
	if m.pr.fetch == nil || len(m.rows) == 0 {
		return nil
	}
	m.pr.gen++
	m.pr.loading = true
	gen, rows, f := m.pr.gen, slices.Clone(m.rows), m.pr.fetch
	return tea.Batch(
		func() tea.Msg { return prMsg{gen, f(rows)} },
		prTick(gen),
	)
}

func prTick(gen int) tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return prTickMsg{gen} })
}

// onPR folds a finished lookup into the rows; stale lookups are dropped.
func (m Model) onPR(msg prMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.pr.gen {
		return m, nil
	}
	m.pr.loading, m.pr.noAuth, m.pr.offline = false, msg.NoAuth, msg.Offline
	if m.pr.facts == nil {
		m.pr.facts = map[string]gh.Fact{}
	}
	for k, f := range msg.Facts {
		m.pr.facts[k] = f
	}
	m.keepCursor(func() {
		for root, rs := range msg.Reread { // GitHub's default branch differed: fresh rows
			m.rows = replaceRepo(m.rows, root, rs)
		}
		m.rows = m.pr.reapply(slices.Clone(m.rows))
	})
	return m, nil
}

func (m Model) onPRTick(msg prTickMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.pr.gen || !m.pr.loading {
		return m, nil
	}
	m.pr.frame++
	return m, prTick(msg.gen)
}

// reapply puts known PR facts on rows (e.g. fresh from a scan) and re-classifies them.
func (p prState) reapply(rs []row.Row) []row.Row {
	for i := range rs {
		if f, ok := p.facts[gh.Key(rs[i].RepoPath, rs[i].Branch)]; ok && rs[i].Branch != "" {
			gh.Apply(&rs[i], f, scan.Protected)
		}
	}
	return rs
}

// cell is the PR column: "#123 merged", "no PR", "offline", "no auth", spinner.
func (p prState) cell(r row.Row) string {
	if p.fetch == nil || r.Branch == "" {
		return ""
	}
	f, ok := p.facts[gh.Key(r.RepoPath, r.Branch)]
	switch {
	case !ok:
		return spin[p.frame%len(spin)]
	case r.PR == row.PRNone:
		return "no PR"
	case r.PR != row.PRUnknown:
		return fmt.Sprintf("#%d %s", r.PRNum, r.PR)
	case f.Tip != r.Head && p.loading: // tip moved; a new lookup is on its way
		return spin[p.frame%len(spin)]
	case f.Note == gh.NoteNoGitHub || f.Note == "":
		return "—"
	}
	return f.Note
}

// hint is the header's PR note.
func (p prState) hint() string {
	switch {
	case p.noAuth:
		return " · run `gh auth login` to see PRs"
	case p.offline:
		return " · offline: PR state unknown"
	case p.loading:
		return " · loading PRs…"
	}
	return ""
}

// prDetail is the details pane's PR line.
func prDetail(r *row.Row) string {
	switch {
	case r.Branch == "":
		return dim.Render("— detached")
	case r.PR == row.PRNone:
		return "no PR"
	case r.PR == row.PRUnknown:
		return dim.Render("unknown")
	case r.PR == row.PRMerged && r.PRNewCommits > 0:
		return fmt.Sprintf("#%d merged, +%d local commits", r.PRNum, r.PRNewCommits)
	}
	return fmt.Sprintf("#%d %s", r.PRNum, r.PR)
}

// GitHubPRs is the real fetcher: gh.Fetch, each call cancelling the one before.
func GitHubPRs(ctx context.Context) PRFetcher {
	var mu sync.Mutex
	cancel := func() {}
	return func(rows []row.Row) gh.Update {
		mu.Lock()
		cancel()
		var c context.Context
		c, cancel = context.WithTimeout(ctx, 20*time.Second)
		mu.Unlock()
		return gh.Fetch(c, rows)
	}
}
