package tui

import (
	"strings"
	"testing"

	"github.com/zanthrash/arborist/internal/inuse"
	"github.com/zanthrash/arborist/internal/row"
)

func TestInUseApplied(t *testing.T) {
	r := row.Row{Repo: "r", RepoPath: "/r", Branch: "feat", WorktreePath: "/r/wt", Default: "main", InDefault: row.ByAncestor}
	row.Classify(&r, row.DefaultProtected)
	if r.Bucket != row.Cleanable {
		t.Fatalf("setup: %s", r.Status)
	}
	m := New([]row.Row{r})
	m = send(m, inUseMsg{"/r/wt": inuse.Use{{PID: 7, Name: "claude", Claude: "busy"}}})
	got := m.rows[0]
	if !got.InUse || got.Status != "In use" || got.Bucket != row.Review || !got.ForceNeeded {
		t.Fatalf("after snapshot: %+v", got)
	}
	v := press(m, "l").View()
	for _, want := range []string{"◉", "In use", "Claude (busy)", "in use by Claude (busy)"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}

	// Rescanned rows pick up the last snapshot; a new empty snapshot clears it.
	m = send(m, scanMsg{RepoPath: "/r", Rows: []row.Row{r}})
	if !m.rows[0].InUse {
		t.Error("rescanned row lost In use")
	}
	m = send(m, inUseMsg{})
	if m.rows[0].InUse || m.rows[0].Bucket != row.Cleanable {
		t.Errorf("after empty snapshot: %+v", m.rows[0])
	}
}
