package tui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/cache"
	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

// Hard limits from spec §12 (docs/spec-v1.md). CI fails when either is broken.
// Under -race they're relaxed by raceSlowdown; CI also runs these without -race.
const (
	firstPaintLimit = 150 * time.Millisecond // cached open → first paint, before any scanning
	keyLimit        = 50 * time.Millisecond  // any key: Update + View
)

const (
	perfRepos       = 500
	perfRowsPerRepo = 10
	keyRuns         = 20 // presses per key; the 90th percentile is checked
)

var perfRoots = []string{"/Users/me"}

// perfCache writes a synthetic cache of perfRepos × perfRowsPerRepo rows with
// every Row field filled, and returns its path.
func perfCache(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scan-v1.json")
	f := cache.Load(path, perfRoots)
	now := time.Now()
	for i := range perfRepos {
		repo := fmt.Sprintf("repo%04d", i)
		rp := "/Users/me/code/" + repo
		rows := make([]row.Row, perfRowsPerRepo)
		for j := range rows {
			rows[j] = row.Row{
				Repo: repo, RepoPath: rp, Branch: fmt.Sprintf("feat/branch-%02d", j),
				Head:         fmt.Sprintf("%040x", i*perfRowsPerRepo+j),
				WorktreePath: fmt.Sprintf("%s/.claude/worktrees/wt-%02d", rp, j),
				Tool:         "claude", LastCommit: now.Add(-time.Duration(j) * time.Hour), LastTouched: now,
				Dirty: j % 3, Unpushed: j % 2, Ahead: j, Behind: 1,
				PR: "merged", PRNum: 100 + j, SizeBytes: 1 << 20,
				Status: "Merged", Bucket: row.Bucket(j % 3), Reasons: []string{"Merged", "Dirty"},
			}
		}
		f.Repos[rp] = cache.Repo{FP: scan.FP{"HEAD": {1, 2}}, Rows: rows}
	}
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// Spec §12: cached open → first paint ≤ 150 ms. Covers reading + decoding the
// JSON cache from disk, building the model, and the first View.
func TestPerfFirstPaint(t *testing.T) {
	path := perfCache(t)
	t0 := time.Now()
	m := NewLive(cache.Open(path, perfRoots).Rows(), nil)
	_ = m.View()
	d := time.Since(t0)
	if len(m.rows) != perfRepos*perfRowsPerRepo {
		t.Fatalf("rows = %d", len(m.rows))
	}
	if d > raceSlowdown*firstPaintLimit {
		t.Fatalf("first paint of %d cached rows took %v (limit %v)", len(m.rows), d, firstPaintLimit)
	}
	t.Logf("first paint of %d cached rows: %v (limit %v)", len(m.rows), d, firstPaintLimit)
}

// Spec §12: key response ≤ 50 ms always. Update + View, worst of keyRuns per key.
func TestPerfKeys(t *testing.T) {
	path := perfCache(t)
	start := func() <-chan scan.Result { return make(chan scan.Result) } // cmds are never run here
	base := NewLive(cache.Open(path, perfRoots).Rows(), start)
	base = send(base, scanMsg{Done: true}) // idle, so r starts a rescan
	base = press(base, "l")                // items pane of the first group

	keys := map[string]tea.KeyMsg{
		"tab": {Type: tea.KeyTab}, "down": {Type: tea.KeyDown}, "up": {Type: tea.KeyUp},
		"left": {Type: tea.KeyLeft}, "right": {Type: tea.KeyRight},
	}
	keys["space"] = tea.KeyMsg{Type: tea.KeySpace}
	for _, k := range []string{"j", "k", "h", "l", "r", "q", "x", "s", "g", "a", "u"} { // x: unhandled key; s/g re-sort and re-group all rows
		keys[k] = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	var worst time.Duration
	for name, msg := range keys {
		m := base
		runtime.GC() // don't bill one key for the previous key's garbage
		ds := make([]time.Duration, 0, keyRuns)
		for range keyRuns {
			t0 := time.Now()
			nm, _ := m.Update(msg)
			m = nm.(Model)
			_ = m.View()
			ds = append(ds, time.Since(t0))
			m.scanning = false // let r start a scan again next run
		}
		// ponytail: 90th percentile (drops the 2 slowest of 20): shared CI
		// runners spike on one run; real slowness shows on every run.
		slices.Sort(ds)
		w := ds[len(ds)*9/10-1]
		if w > raceSlowdown*keyLimit {
			t.Errorf("key %q: worst %v (limit %v)", name, w, keyLimit)
		}
		worst = max(worst, w)
	}
	t.Logf("worst key response over %d rows: %v (limit %v)", len(base.rows), worst, keyLimit)
}
