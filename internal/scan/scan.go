package scan

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/zanthrash/arborist/internal/row"
)

// Result is one repo's rows, or the final Done message.
type Result struct {
	RepoPath   string
	Rows       []row.Row
	Err        error
	Done       bool
	Repos      int // set on Done
	Unreadable int // set on Done
}

// Run streams results: one per repo as soon as its git reads finish, then a
// single Done. Git subprocesses are capped at NumCPU (spec §12).
func Run(ctx context.Context, roots []string) <-chan Result {
	out := make(chan Result, 64)
	repos := make(chan string, 256)
	go func() {
		defer close(out)
		var wg sync.WaitGroup
		for range runtime.NumCPU() {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for root := range repos {
					rows, err := ReadRepo(ctx, root)
					select {
					case out <- Result{RepoPath: root, Rows: rows, Err: err}:
					case <-ctx.Done():
					}
				}
			}()
		}
		var n atomic.Int64
		unreadable := FastPass(roots, func(root string) { n.Add(1); repos <- root })
		close(repos)
		wg.Wait()
		select {
		case out <- Result{Done: true, Repos: int(n.Load()), Unreadable: unreadable}:
		case <-ctx.Done():
		}
	}()
	return out
}
