package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zanthrash/arborist/internal/row"
)

func triageRows() []row.Row {
	d := func(days int) time.Time { return time.Now().AddDate(0, 0, -days) }
	return []row.Row{
		{Repo: "b", RepoPath: "/b", Branch: "main", WorktreePath: "/b", MainWorktree: true, LastCommit: d(1), Status: "Protected", Bucket: row.Protected},
		{Repo: "b", RepoPath: "/b", Branch: "dirty", WorktreePath: "/wt/dirty", Tool: "codex", LastCommit: d(5), SizeBytes: 300, Status: "Dirty", Bucket: row.Review},
		{Repo: "a", RepoPath: "/a", Branch: "merged", WorktreePath: "/wt/merged", Tool: "claude", LastCommit: d(30), SizeBytes: 100, Status: "Merged", Bucket: row.Cleanable},
		{Repo: "a", RepoPath: "/a", Branch: "indef", LastCommit: d(10), Status: "In default", Bucket: row.Cleanable},
		{Repo: "c", RepoPath: "/c", Branch: "open", WorktreePath: "/wt/open", Tool: "claude", LastCommit: d(2), SizeBytes: 900, Status: "Open PR", Bucket: row.Review},
	}
}

func branches(rs []row.Row) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Branch)
	}
	return out
}

func groupNamesOf(gs []group) []string {
	var out []string
	for _, g := range gs {
		out = append(out, g.name)
	}
	return out
}

func TestSortOrders(t *testing.T) {
	m := New(triageRows())
	m.groupBy = groupNone
	want := map[int][]string{
		sortAge:    {"merged", "indef", "dirty", "open", "main"},
		sortRepo:   {"indef", "merged", "dirty", "main", "open"},
		sortStatus: {"main", "dirty", "open", "merged", "indef"},
		sortSize:   {"open", "dirty", "merged", "indef", "main"}, // no size: by age
		sortTool:   {"merged", "open", "dirty", "indef", "main"}, // untagged last
	}
	for s, w := range want {
		m.sortBy = s
		gs := m.groups()
		if len(gs) != 1 || !slices.Equal(branches(gs[0].rows), w) {
			t.Errorf("sort %s: got %v want %v", sortNames[s], branches(gs[0].rows), w)
		}
	}
}

func TestGrouping(t *testing.T) {
	m := New(triageRows())
	for _, c := range []struct {
		by   int
		want []string
	}{
		{groupStatus, []string{"Ready to clean", "Needs a look", "Protected"}},
		{groupRepo, []string{"a", "b", "c"}},
		{groupTool, []string{"claude", "codex", noTool}},
		{groupNone, []string{"All rows"}},
	} {
		m.groupBy = c.by
		if got := groupNamesOf(m.groups()); !slices.Equal(got, c.want) {
			t.Errorf("group %s: %v want %v", groupNames[c.by], got, c.want)
		}
	}
	m = press(New(triageRows()), "g", "g", "g", "g")
	if m.groupBy != groupStatus {
		t.Fatal("g should cycle back to status")
	}
	m = press(m, "s", "s", "s", "s", "s")
	if m.sortBy != sortAge {
		t.Fatal("s should cycle back to age")
	}
}

func TestCursorFollowsRow(t *testing.T) {
	m := press(New(triageRows()), "l", "j") // Ready to clean, 2nd row (by age: indef)
	sel := func() string { return m.groups()[m.gcur].rows[m.icur].Branch }
	if sel() != "indef" {
		t.Fatalf("setup: %s", sel())
	}
	for _, k := range []string{"s", "s", "g", "s", "g", "g", "s"} {
		if m = press(m, k); sel() != "indef" {
			t.Fatalf("after %s: on %s", k, sel())
		}
	}
}

func marked(m Model) []string { return branches(m.Marked()) }

func TestMarkRules(t *testing.T) {
	m := press(New(triageRows()), "a")
	if got := marked(m); !slices.Equal(got, []string{"merged", "indef"}) {
		t.Fatalf("a marked %v, want only Cleanable", got)
	}
	m = press(m, "u")
	if len(m.Marked()) != 0 {
		t.Fatal("u should unmark all")
	}

	// space on a group marks only its Cleanable rows
	m.groupBy = groupRepo
	m = press(m, " ") // group a: merged + indef
	if got := marked(m); !slices.Equal(got, []string{"merged", "indef"}) {
		t.Fatalf("space on group a: %v", got)
	}
	m = press(m, " ") // again: all already marked → unmark
	if len(m.Marked()) != 0 {
		t.Fatalf("second space on group should unmark: %v", marked(m))
	}
	m = press(m, "j", " ") // group b: dirty (Review) + main (Protected) → nothing
	if len(m.Marked()) != 0 || !strings.Contains(m.toast, "nothing ready") {
		t.Fatalf("group b: %v toast %q", marked(m), m.toast)
	}

	// items pane: Review markable by hand, Protected never
	m.groupBy = groupNone
	m.sortBy = sortStatus // main, dirty, open, merged, indef
	m.gcur, m.icur = 0, 0
	m = press(m, "l", " ")
	if len(m.Marked()) != 0 || !strings.Contains(m.toast, "protected") || m.icur != 0 {
		t.Fatalf("protected: marked %v toast %q icur %d", marked(m), m.toast, m.icur)
	}
	m = press(m, "j", " ") // dirty (Review): marks, moves down
	if got := marked(m); !slices.Equal(got, []string{"dirty"}) || m.icur != 2 || m.toast != "" {
		t.Fatalf("review: %v icur %d", got, m.icur)
	}
	m = press(m, "k", " ") // toggles off
	if len(m.Marked()) != 0 {
		t.Fatalf("toggle off: %v", marked(m))
	}
	if v := m.View(); !strings.Contains(v, "○") || !strings.Contains(v, "sort status") {
		t.Fatal("view should show markers and sort")
	}
	m = press(m, "a")
	if v := m.View(); !strings.Contains(v, "◉") || !strings.Contains(v, "2 marked") {
		t.Fatalf("view should show marks:\n%s", v)
	}
}

func TestMarksSurviveRescan(t *testing.T) {
	m := NewLive(triageRows(), nil)
	m.sizer.size = func(string) (int64, error) { return 1, nil }
	m = press(m, "a")
	fresh := triageRows()[2:4] // repo a re-read: same branches, new row values
	fresh[0].Head = "new"
	m = send(m, scanMsg{RepoPath: "/a", Rows: fresh})
	if got := marked(m); !slices.Equal(got, []string{"merged", "indef"}) {
		t.Fatalf("after rescan: %v", got)
	}
	m = send(m, scanMsg{RepoPath: "/a", Rows: fresh[1:]}) // merged's branch deleted
	if got := marked(m); !slices.Equal(got, []string{"indef"}) {
		t.Fatalf("after row gone: %v", got)
	}
	p := fresh[1]
	p.Bucket, p.Status = row.Protected, "Protected"
	m = send(m, scanMsg{RepoPath: "/a", Rows: []row.Row{p}}) // became Protected
	if len(m.Marked()) != 0 {
		t.Fatalf("protected row kept its mark: %v", marked(m))
	}
}

func TestAsyncSize(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), make([]byte, 50_000), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := triageRows()
	rows[2].WorktreePath, rows[2].SizeBytes = dir, 0 // merged: unknown size, real folder
	rows = append(rows, row.Row{Repo: "a", RepoPath: "/a", Branch: "gone", WorktreePath: "/nope", Prunable: true, Status: "Prunable", Bucket: row.Cleanable})

	var mu sync.Mutex
	sunk := map[string]int64{}
	m := NewLive(rows, nil).WithSizeSink(func(repo, path string, n int64) {
		mu.Lock()
		defer mu.Unlock()
		sunk[repo+path] = n
	})
	if m.rows[2].SizeBytes != -1 || !m.ticking || m.Init() == nil {
		t.Fatal("unknown size should be computing with a spinner")
	}
	if c := m.sizeCell(m.rows[2]); !strings.ContainsAny(c, strings.Join(spinFrames, "")) {
		t.Fatalf("pending cell %q", c)
	}
	for _, i := range []int{0, 3, 5} { // main worktree, branch only, prunable
		if c := m.sizeCell(m.rows[i]); !strings.Contains(c, "—") {
			t.Fatalf("row %d cell %q", i, c)
		}
	}
	if s := m.triageStatus(); !strings.Contains(s, "+ reclaimable") {
		t.Fatalf("pending header %q", s)
	}

	msg := m.sizer.wait()().(sizeMsg)
	m = send(m, msg)
	n := m.rows[2].SizeBytes
	if n < 50_000 || n > 1<<20 {
		t.Fatalf("size = %d", n)
	}
	mu.Lock()
	if sunk["/a"+dir] != n {
		t.Fatalf("sink got %v", sunk)
	}
	mu.Unlock()
	if s := m.triageStatus(); strings.Contains(s, "+") || !strings.Contains(s, human(n)) {
		t.Fatalf("header %q (want %s)", s, human(n))
	}
	if m = send(m, spinMsg{}); m.ticking {
		t.Fatal("spinner should stop when nothing is pending")
	}

	// a re-read repo is re-measured; others keep their size
	m = send(m, scanMsg{RepoPath: "/a", Rows: []row.Row{{Repo: "a", RepoPath: "/a", Branch: "merged", WorktreePath: dir, Bucket: row.Cleanable}}})
	for _, r := range m.rows {
		if r.Branch == "merged" && r.SizeBytes != -1 || r.Branch == "dirty" && r.SizeBytes != 300 {
			t.Fatalf("after re-read: %s size %d", r.Branch, r.SizeBytes)
		}
	}
	m = send(m, m.sizer.wait()().(sizeMsg))
	for _, r := range m.rows {
		if r.Branch == "merged" && r.SizeBytes != n {
			t.Fatalf("re-measured: %d", r.SizeBytes)
		}
	}
}
