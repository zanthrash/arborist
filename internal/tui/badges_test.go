package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/zanthrash/arborist/internal/row"
)

func TestStatusFieldsShown(t *testing.T) {
	r := row.Row{Repo: "r", Branch: "feat", WorktreePath: "/x", Dirty: 2, Unpushed: 3, Ahead: 4, Behind: 1, Default: "main",
		LastCommit: time.Now(), LastTouched: time.Now().AddDate(0, 0, -3)}
	if got := badges(r); got != "~2 ↑3" {
		t.Errorf("badges = %q", got)
	}
	if got := badges(row.Row{}); got != "" {
		t.Errorf("clean badges = %q", got)
	}
	row.Classify(&r, row.DefaultProtected)
	m := press(New([]row.Row{r}), "l")
	v := m.View()
	for _, want := range []string{"~2 ↑3", "2 files", "3 commits", "4 ahead · 1 behind main", "3d ago", "Needs a look", "Why", "2 files uncommitted", "3 commits on no remote", "cleans only with force"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
}
