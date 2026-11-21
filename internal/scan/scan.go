package scan

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/zanthrash/arborist/internal/row"
)

// Result is one repo's rows, or the final Done message.
type Result struct {
	RepoPath   string
	Rows       []row.Row
	FP         FP   // fingerprint taken just before the rows were read
	Gone       bool // repo's .git vanished: drop its rows
	Err        error
	Done       bool
	Repos      int // set on Done
	Unreadable int // set on Done
}

// FP is a repo's fingerprint: [mtime ns, size] of the git files that change
// when branches or worktrees do. A missing file is left out.
type FP map[string][2]int64

var fpFiles = []string{"HEAD", "packed-refs", "refs/heads", "worktrees", "index", "logs/HEAD"}

// Fingerprint stats ~6 files under root/.git; ok is false if .git is gone.
// ponytail: refs/heads mtime misses ref changes in nested dirs (feat/x); logs/HEAD and packed-refs usually catch them.
func Fingerprint(root string) (fp FP, ok bool) {
	gd := filepath.Join(root, ".git")
	if fi, err := os.Stat(gd); err != nil || !fi.IsDir() {
		return nil, false
	}
	fp = FP{}
	for _, f := range fpFiles {
		if fi, err := os.Stat(filepath.Join(gd, f)); err == nil {
			fp[f] = [2]int64{fi.ModTime().UnixNano(), fi.Size()}
		}
	}
	return fp, true
}

// Run streams results: one per repo as soon as its git reads finish, then a
// single Done. Git subprocesses are capped at NumCPU (spec §12).
//
// Known repos (from the cache) are re-stat'd first: only changed ones are
// re-read, vanished ones come back Gone, unchanged ones send nothing. Then a
// fast pass and a full walk find new repos (spec §2).
func Run(ctx context.Context, roots []string, known map[string]FP) <-chan Result {
	out := make(chan Result, 64)
	repos := make(chan string, 256)
	send := func(r Result) {
		select {
		case out <- r:
		case <-ctx.Done():
		}
	}
	go func() {
		defer close(out)
		var wg sync.WaitGroup
		for range runtime.NumCPU() {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for root := range repos {
					fp, _ := Fingerprint(root)
					rows, err := ReadRepo(ctx, root)
					send(Result{RepoPath: root, Rows: rows, FP: fp, Err: err})
				}
			}()
		}
		var n atomic.Int64
		var seen sync.Map
		for root, old := range known {
			seen.Store(root, true)
			fp, ok := Fingerprint(root)
			switch {
			case !ok:
				send(Result{RepoPath: root, Gone: true})
				continue
			case !maps.Equal(fp, old):
				repos <- root
			}
			n.Add(1)
		}
		onRepo := func(root string) {
			if _, dup := seen.LoadOrStore(root, true); !dup {
				n.Add(1)
				repos <- root
			}
		}
		FastPass(roots, onRepo) // stop-at-repo first: new top-level repos show up fast
		unreadable := Walk(roots, true, onRepo)
		close(repos)
		wg.Wait()
		send(Result{Done: true, Repos: int(n.Load()), Unreadable: unreadable})
	}()
	return out
}
