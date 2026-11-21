package tui

import (
	"cmp"
	"slices"

	"github.com/zanthrash/arborist/internal/row"
)

// Sort and group modes (spec §7). Zero values are the defaults.
const (
	sortAge    = iota // oldest commit first
	sortRepo          // repo, then branch
	sortStatus        // worst status first
	sortSize          // largest first, unknown last
	sortTool          // tool name, untagged last
)

const (
	groupStatus = iota // buckets: Ready to clean, Needs a look, Protected
	groupRepo
	groupTool
	groupNone
)

var (
	sortNames  = []string{"age", "repo", "status", "size", "tool"}
	groupNames = []string{"status", "repo", "tool", "none"}
)

const noTool = "no tool"

// triage is the sort/group/mark/size state, embedded in Model.
type triage struct {
	sortBy, groupBy int
	marks           map[string]bool // markKey → marked
	toast           string          // one-line notice, cleared on the next key
	sizer           *sizer          // nil: sizes aren't measured (static model)
	spin            int             // spinner frame
	ticking         bool            // spinner tick is scheduled
}

func byAge(a, b *row.Row) int { return a.LastCommit.Compare(b.LastCommit) }

func lessFor(sortBy int) func(a, b *row.Row) int {
	switch sortBy {
	case sortRepo:
		return func(a, b *row.Row) int { return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Branch, b.Branch)) }
	case sortStatus:
		return func(a, b *row.Row) int {
			return cmp.Or(cmp.Compare(row.StatusRank(a.Status), row.StatusRank(b.Status)), byAge(a, b))
		}
	case sortSize:
		return func(a, b *row.Row) int { return cmp.Or(cmp.Compare(b.SizeBytes, a.SizeBytes), byAge(a, b)) }
	case sortTool:
		return func(a, b *row.Row) int {
			return cmp.Or(cmp.Compare(boolInt(a.Tool == ""), boolInt(b.Tool == "")) /* untagged last */, cmp.Compare(a.Tool, b.Tool), byAge(a, b))
		}
	}
	return byAge
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// grouped is groups() for the current sort and grouping. Rows keep the
// sort order inside each group.
func (m Model) grouped() []group {
	// Sort indices, not Rows: a Row is a few hundred bytes to swap.
	less, idx := lessFor(m.sortBy), make([]int, len(m.rows))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int { return less(&m.rows[a], &m.rows[b]) })
	rows := make([]row.Row, len(idx))
	for i, j := range idx {
		rows[i] = m.rows[j]
	}

	switch m.groupBy {
	case groupNone:
		if len(rows) == 0 {
			return nil
		}
		return []group{{name: "All rows", rows: rows}}
	case groupRepo, groupTool:
		name := func(r row.Row) string { return r.Repo } // ponytail: same-named repos share a group
		if m.groupBy == groupTool {
			name = func(r row.Row) string { return cmp.Or(r.Tool, noTool) }
		}
		idx := map[string]int{}
		var gs []group
		for _, r := range rows {
			n := name(r)
			i, ok := idx[n]
			if !ok {
				i = len(gs)
				idx[n] = i
				gs = append(gs, group{name: n})
			}
			gs[i].rows = append(gs[i].rows, r)
		}
		slices.SortFunc(gs, func(a, b group) int {
			return cmp.Or(cmp.Compare(boolInt(a.name == noTool), boolInt(b.name == noTool)), cmp.Compare(a.name, b.name))
		})
		return gs
	}
	var gs []group
	for _, b := range []row.Bucket{row.Cleanable, row.Review, row.Protected} {
		g := group{name: b.String()}
		for _, r := range rows {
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

// keepRow runs change (a re-sort or re-group), then moves the cursor to
// wherever the selected row ended up.
func (m *Model) keepRow(change func()) {
	gs := m.groups()
	key, ok := "", false
	if m.gcur < len(gs) && m.icur < len(gs[m.gcur].rows) {
		key, ok = rowKey(gs[m.gcur].rows[m.icur]), true
	}
	change()
	gs = m.groups()
	if ok {
		for gi, g := range gs {
			for i, r := range g.rows {
				if rowKey(r) == key {
					m.gcur, m.icur = gi, i
					return
				}
			}
		}
	}
	m.gcur, m.icur = min(m.gcur, max(len(gs)-1, 0)), 0
}
