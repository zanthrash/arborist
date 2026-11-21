package scan

import (
	"bytes"
	"context"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/zanthrash/arborist/internal/row"
)

// defaultRef guesses the repo's default branch as a full ref: origin/HEAD's
// target, else main, else master, else "". One git call.
// ponytail: simple guess; task 005 replaces this with real default-branch detection.
func defaultRef(ctx context.Context, root string) string {
	out, err := git(ctx, root, "for-each-ref", "--format=%(refname)%00%(symref)",
		"refs/remotes/origin/HEAD", "refs/heads/main", "refs/heads/master")
	if err != nil {
		return ""
	}
	have := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		name, sym, _ := strings.Cut(line, "\x00")
		have[name] = sym
	}
	if sym := have["refs/remotes/origin/HEAD"]; sym != "" {
		return sym
	}
	for _, r := range []string{"refs/heads/main", "refs/heads/master"} {
		if _, ok := have[r]; ok {
			return r
		}
	}
	return ""
}

// fillStatus sets Dirty, Unpushed, Ahead, Behind and LastTouched on rows of
// one repo (spec §1).
// Calls per repo: 2 fixed + 1 per live worktree + 1 per branch ahead of default.
// ponytail: a failed git call leaves that field at zero instead of marking it unknown.
func fillStatus(ctx context.Context, root string, rows []row.Row) {
	def := defaultRef(ctx, root)
	ab := map[string][2]int{}
	if def != "" {
		// %(ahead-behind:) needs git ≥ 2.41; on older git, fall back per row below.
		if out, err := git(ctx, root, "for-each-ref", "refs/heads",
			"--format=%(refname:short)%00%(ahead-behind:"+def+")"); err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				name, counts, _ := strings.Cut(line, "\x00")
				if a, b, ok := parsePair(counts); ok {
					ab[name] = [2]int{a, b}
				}
			}
		}
	}

	// One goroutine per row; the global gitSlots cap keeps subprocesses ≤ NumCPU.
	// Big repos with many worktrees need this: each status can take ~150 ms.
	var wg sync.WaitGroup
	for i := range rows {
		wg.Add(1)
		go func(r *row.Row) {
			defer wg.Done()
			rowStatus(ctx, root, def, ab, r)
		}(&rows[i])
	}
	wg.Wait()
}

func rowStatus(ctx context.Context, root, def string, ab map[string][2]int, r *row.Row) {
	ref := r.Head
	if r.Branch != "" {
		ref = "refs/heads/" + r.Branch
	}
	if def != "" {
		if v, ok := ab[r.Branch]; ok && r.Branch != "" {
			r.Ahead, r.Behind = v[0], v[1]
		} else if out, err := git(ctx, root, "rev-list", "--left-right", "--count", ref+"..."+def); err == nil {
			r.Ahead, r.Behind, _ = parsePair(string(out))
		}
	}
	// Unpushed ⊆ commits not in default, so skip the call when nothing is ahead.
	if def == "" || r.Ahead > 0 {
		args := []string{"rev-list", "--count", ref, "--not", "--remotes"}
		if def != "" {
			args = append(args, def)
		}
		if out, err := git(ctx, root, args...); err == nil {
			r.Unpushed, _ = strconv.Atoi(strings.TrimSpace(string(out)))
		}
	}

	if r.WorktreePath == "" || r.Prunable {
		return
	}
	fi, err := os.Stat(r.WorktreePath)
	if err != nil {
		return
	}
	r.LastTouched = fi.ModTime()
	// Ignored files never show without --ignored; untracked dirs count as one entry.
	// ponytail: GIT_OPTIONAL_LOCKS=0 stops status from saving its index refresh, so a
	// worktree with stat-stale files re-hashes them every scan (~0.6 s each in big repos).
	// Dropping the env for this call would fix it at the cost of taking index.lock.
	if out, err := git(ctx, r.WorktreePath, "status", "--porcelain"); err == nil {
		r.Dirty = bytes.Count(out, []byte("\n"))
	}
}

func parsePair(s string) (int, int, bool) {
	f := strings.Fields(s)
	if len(f) != 2 {
		return 0, 0, false
	}
	a, err1 := strconv.Atoi(f[0])
	b, err2 := strconv.Atoi(f[1])
	return a, b, err1 == nil && err2 == nil
}
