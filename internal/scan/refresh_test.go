package scan

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

func collect(t *testing.T, roots []string, known map[string]FP) (map[string]Result, Result) {
	t.Helper()
	got := map[string]Result{}
	var done Result
	for r := range Run(context.Background(), roots, known) {
		if r.Done {
			done = r
			continue
		}
		if r.Err != nil {
			t.Fatal(r.Err)
		}
		got[r.RepoPath] = r
	}
	return got, done
}

func keys(m map[string]Result) string {
	var k []string
	for p := range m {
		k = append(k, filepath.Base(p))
	}
	sort.Strings(k)
	return strings.Join(k, ",")
}

func TestWalkFullFindsNested(t *testing.T) {
	root := real(t, t.TempDir())
	newRepo(t, filepath.Join(root, "outer"))
	newRepo(t, filepath.Join(root, "outer/vendor/inner"))
	walk := func(full bool) string {
		var mu sync.Mutex
		var got []string
		Walk([]string{root}, full, func(r string) { mu.Lock(); got = append(got, filepath.Base(r)); mu.Unlock() })
		sort.Strings(got)
		return strings.Join(got, ",")
	}
	if g := walk(false); g != "outer" {
		t.Errorf("fast pass = %q", g)
	}
	if g := walk(true); g != "inner,outer" {
		t.Errorf("full walk = %q", g)
	}
}

func TestRunKnown(t *testing.T) {
	root, outside := fixture(t)
	a, b := filepath.Join(root, "a"), filepath.Join(outside, "b")

	first, _ := collect(t, []string{root}, nil)
	known := map[string]FP{}
	for p, r := range first {
		if len(r.FP) == 0 {
			t.Fatalf("%s: no fingerprint", p)
		}
		known[p] = r.FP
	}

	// nothing changed → nothing re-read
	if got, done := collect(t, []string{root}, known); len(got) != 0 || done.Repos != 2 {
		t.Fatalf("unchanged: got %s, done %+v", keys(got), done)
	}

	// a gets a branch, c is new, b's .git vanishes
	run(t, a, "branch", "newfeat")
	newRepo(t, filepath.Join(root, "c"))
	if err := os.RemoveAll(filepath.Join(b, ".git")); err != nil {
		t.Fatal(err)
	}
	got, done := collect(t, []string{root}, known)
	if k := keys(got); k != "a,b,c" {
		t.Fatalf("changed: got %s", k)
	}
	if !got[b].Gone || got[a].Gone {
		t.Errorf("gone flags: a=%v b=%v", got[a].Gone, got[b].Gone)
	}
	if n := len(got[a].Rows); n != 7 {
		t.Errorf("a rows = %d, want 7", n)
	}
	if done.Repos != 2 { // a + c
		t.Errorf("done.Repos = %d", done.Repos)
	}
}
