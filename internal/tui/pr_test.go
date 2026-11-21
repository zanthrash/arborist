package tui

import (
	"strings"
	"testing"

	"github.com/zanthrash/arborist/internal/gh"
	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

func TestPRColumn(t *testing.T) {
	rows := rr("x", "feat", "old", "nopr", "moved")
	for i := range rows {
		rows[i].Head, rows[i].Default, rows[i].Upstream = "t", "main", "refs/remotes/origin/x"
	}
	calls := 0
	fetch := func(rs []row.Row) gh.Update {
		calls++
		return gh.Update{Facts: map[string]gh.Fact{
			gh.Key("/x", "feat"):  {PR: row.PRMerged, Num: 7, Tip: "t"},
			gh.Key("/x", "old"):   {PR: row.PRMerged, Num: 8, NewCommits: 2, Tip: "t"},
			gh.Key("/x", "nopr"):  {PR: row.PRNone, Tip: "t"},
			gh.Key("/x", "moved"): {PR: row.PROpen, Num: 9, Tip: "other"},
		}}
	}
	start := func() <-chan scan.Result { return make(chan scan.Result) }
	m := NewLive(rows, start).WithPRs(fetch)
	if m.Init() == nil {
		t.Fatal("no init cmd")
	}
	cmd := m.prFetch() // what Init batches; run it by hand
	if !m.pr.loading || m.pr.cell(m.rows[0]) != spinFrames[0] {
		t.Fatalf("before: loading=%v cell=%q", m.pr.loading, m.pr.cell(m.rows[0]))
	}
	_ = cmd
	m = send(m, prMsg{m.pr.gen, fetch(nil)})
	got := map[string]string{}
	status := map[string]string{}
	for _, r := range m.rows {
		got[r.Branch], status[r.Branch] = m.pr.cell(r), r.Status
	}
	want := map[string]string{"feat": "#7 merged", "old": "#8 merged", "nopr": "no PR", "moved": "—"}
	for b, w := range want {
		if got[b] != w {
			t.Errorf("%s cell %q, want %q", b, got[b], w)
		}
	}
	if status["feat"] != "Merged" || status["old"] != "Changed after merge" {
		t.Errorf("statuses %v", status)
	}

	// A rescan's fresh rows get the facts back.
	fresh := rr("x", "feat")
	fresh[0].Head, fresh[0].Default, fresh[0].Upstream = "t", "main", "u"
	m = send(m, scanMsg{RepoPath: "/x", Rows: fresh})
	if m.rows[0].Status != "Merged" {
		t.Fatalf("after rescan: %q", m.rows[0].Status)
	}

	// Stale lookups are dropped; no auth shows in header and cells.
	m.prFetch()
	m = send(m, prMsg{m.pr.gen - 1, gh.Update{NoAuth: true}})
	if m.pr.noAuth {
		t.Fatal("stale lookup applied")
	}
	m = send(m, prMsg{m.pr.gen, gh.Update{NoAuth: true, Facts: map[string]gh.Fact{gh.Key("/x", "feat"): {Tip: "t", Note: gh.NoteNoAuth}}}})
	if !strings.Contains(m.status(), "gh auth login") || m.pr.cell(m.rows[0]) != "no auth" || m.rows[0].Status != "PR unknown" {
		t.Fatalf("no auth: %q %q %q", m.status(), m.pr.cell(m.rows[0]), m.rows[0].Status)
	}
	if calls != 1 {
		t.Fatalf("fetch called %d times outside cmds", calls)
	}
}

func TestPROffByDefault(t *testing.T) {
	m := New(rr("x", "a"))
	if m.Init() != nil || m.pr.cell(m.rows[0]) != "" || m.pr.hint() != "" {
		t.Fatal("PR lookups should be off without WithPRs")
	}
}
