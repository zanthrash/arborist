package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/zanthrash/arborist/internal/row"
)

func TestStatusFieldsShown(t *testing.T) {
	r := row.Row{Repo: "r", Branch: "feat", WorktreePath: "/x", Dirty: 2, Unpushed: 3, Ahead: 4, Behind: 1,
		LastCommit: time.Now(), LastTouched: time.Now().AddDate(0, 0, -3)}
	if got := badges(r); got != "~2 ↑3" {
		t.Errorf("badges = %q", got)
	}
	if got := badges(row.Row{}); got != "" {
		t.Errorf("clean badges = %q", got)
	}
	m := press(New([]row.Row{r}), "l")
	v := m.View()
	for _, want := range []string{"~2 ↑3", "2 files", "3 commits", "4 ahead · 1 behind", "3d ago"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
}
