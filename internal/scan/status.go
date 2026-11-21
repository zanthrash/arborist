package scan

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zanthrash/arborist/internal/row"
)

// Inputs other tasks feed in. Set them before a scan starts; scans only read them.
var (
	// Protected is the protected-name list given to row.Classify (task 008: config).
	Protected = row.DefaultProtected
	// DefaultHint, if set, names a repo's default branch ("main") ahead of any
	// git lookup (task 006: GitHub's defaultBranchRef). "" falls through.
	DefaultHint func(root string) string
	// RemoteLookup allows `git ls-remote origin` (network) when origin/HEAD is missing.
	RemoteLookup = true
)

// defaultBranch finds the repo's default branch (spec §4) as a full ref
// plus its short name: hint → origin/HEAD → ls-remote --symref (cached,
// 3 s cap) → main → master → main worktree's branch. Never writes origin/HEAD.
// Remote-tracking refs win over local ones (local main may be behind).
// ponytail: only the remote named origin is consulted.
func defaultBranch(ctx context.Context, root, mainBranch string) (ref, name string) {
	out, err := git(ctx, root, "for-each-ref", "--format=%(refname)%00%(symref)", "refs/remotes/origin", "refs/heads")
	if err != nil {
		return "", ""
	}
	have := map[string]bool{}
	var head string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		n, sym, _ := strings.Cut(line, "\x00")
		have[n] = true
		if n == "refs/remotes/origin/HEAD" {
			head = sym
		}
	}
	resolve := func(n string) (string, string) {
		for _, r := range []string{"refs/remotes/origin/" + n, "refs/heads/" + n} {
			if n != "" && n != "HEAD" && have[r] {
				return r, n
			}
		}
		return "", ""
	}
	if DefaultHint != nil {
		if r, n := resolve(DefaultHint(root)); r != "" {
			return r, n
		}
	}
	if head != "" && have[head] {
		return head, strings.TrimPrefix(head, "refs/remotes/origin/")
	}
	if RemoteLookup {
		if r, n := resolve(lsRemoteHead(ctx, root)); r != "" {
			return r, n
		}
	}
	for _, n := range []string{"main", "master", mainBranch} {
		if r, n := resolve(n); r != "" {
			return r, n
		}
	}
	return "", ""
}

var lsRemoteCache sync.Map // root → branch name ("" = failed); one network try per run

// lsRemoteHead asks origin for its HEAD branch. Never prompts; 3 s cap.
func lsRemoteHead(ctx context.Context, root string) string {
	if v, ok := lsRemoteCache.Load(root); ok {
		return v.(string)
	}
	tctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := gitRun(tctx, root, nil, []string{"GIT_TERMINAL_PROMPT=0",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=3"},
		"ls-remote", "--symref", "origin", "HEAD")
	name := ""
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if r, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok {
				name, _, _ = strings.Cut(r, "\t")
				break
			}
		}
	}
	if ctx.Err() == nil { // don't remember a try the caller cancelled
		lsRemoteCache.Store(root, name)
	}
	return name
}

// patchCheck is a branch waiting for the per-repo patch-id lookup.
type patchCheck struct {
	r        *row.Row
	ref      string
	commits  []string // patch-id of each commit in default..branch
	combined string   // patch-id of the branch's whole diff from the merge-base
}

// fillStatus fills git status fields and merge facts on one repo's rows,
// then classifies each (spec §1, §4, §5).
// Calls per repo: 2–3 fixed + 1 per live worktree + 1 per branch at default
// (reflog) + 4 per branch ahead of default + 3 if any branch needs the patch-id index.
func fillStatus(ctx context.Context, root, mainBranch string, rows []row.Row) {
	def, defName := defaultBranch(ctx, root, mainBranch)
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
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		pending []patchCheck
	)
	for i := range rows {
		rows[i].Default = defName
		wg.Add(1)
		go func(r *row.Row) {
			defer wg.Done()
			if sc, ok := rowStatus(ctx, root, def, ab, r); ok {
				mu.Lock()
				pending = append(pending, sc)
				mu.Unlock()
			}
		}(&rows[i])
	}
	wg.Wait()
	patchMatch(ctx, root, def, pending)
	for i := range rows {
		row.Classify(&rows[i], Protected)
	}
}

// rowStatus fills one row; ok=true means it still needs the patch-id lookup.
func rowStatus(ctx context.Context, root, def string, ab map[string][2]int, r *row.Row) (sc patchCheck, ok bool) {
	fail := func(what string) {
		if r.CheckErr == "" {
			r.CheckErr = what
		}
	}
	ref := r.Head
	if r.Branch != "" {
		ref = "refs/heads/" + r.Branch
	}
	if def != "" {
		if v, ok := ab[r.Branch]; ok && r.Branch != "" {
			r.Ahead, r.Behind = v[0], v[1]
		} else if out, err := git(ctx, root, "rev-list", "--left-right", "--count", ref+"..."+def); err == nil {
			r.Ahead, r.Behind, _ = parsePair(string(out))
		} else {
			fail("ahead/behind count failed")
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
		} else {
			fail("unpushed count failed")
		}
	}
	if def != "" && r.CheckErr == "" {
		sc, ok = mergeFacts(ctx, root, def, ref, r)
	}

	if r.WorktreePath == "" || r.Prunable {
		return sc, ok
	}
	fi, err := os.Stat(r.WorktreePath)
	if os.IsNotExist(err) { // git doesn't flag a locked worktree prunable; its folder can still be gone
		r.Prunable = true
		return sc, ok
	}
	if err != nil {
		fail("worktree folder unreadable")
		return sc, ok
	}
	r.LastTouched = fi.ModTime()
	// Ignored files never show without --ignored; untracked dirs count as one entry.
	// ponytail: GIT_OPTIONAL_LOCKS=0 stops status from saving its index refresh, so a
	// worktree with stat-stale files re-hashes them every scan (~0.6 s each in big repos).
	// Dropping the env for this call would fix it at the cost of taking index.lock.
	if out, err := git(ctx, r.WorktreePath, "status", "--porcelain"); err == nil {
		r.Dirty = bytes.Count(out, []byte("\n"))
	} else {
		fail("git status failed")
	}
	return sc, ok
}

// mergeFacts runs the offline merge check (spec §4), cheapest first:
// ahead 0 (with own history, else Empty), then patch-ids of the branch's
// commits (rebase merge, what `git cherry` does) and of its combined diff
// (squash merge), looked up later in one shared per-repo index.
// Any failed step just leaves the branch unproven (the safe direction).
func mergeFacts(ctx context.Context, root, def, ref string, r *row.Row) (patchCheck, bool) {
	if r.Ahead == 0 {
		if r.Branch == "" || ownHistory(ctx, root, r.Branch) {
			r.InDefault = row.ByAncestor
		} else {
			r.Empty = true
		}
		return patchCheck{}, false
	}
	if r.Branch == "" { // detached: only "in default" or "on a remote" count (spec §5)
		return patchCheck{}, false
	}
	// ponytail: not `git cherry` itself: it re-hashes default's history per branch (~0.8 s each
	// in big repos). Same per-commit patch-id test, but against the shared -U0 index.
	log, err := git(ctx, root, patchCmd("log", "-p", "--format=commit %H", def+".."+ref)...)
	if err != nil {
		return patchCheck{}, false
	}
	// Binary files print as "Binary files … differ", but patch-id hashes their
	// blob IDs, so two different binary edits never match (merge_test binsquash).
	diff, err := git(ctx, root, patchCmd("diff", def+"..."+ref)...) // ... = from the merge-base
	if err != nil {
		return patchCheck{}, false
	}
	in := slices.Concat(log, []byte("commit "+strings.Repeat("0", 40)+"\n"), diff)
	out, err := gitRun(ctx, root, in, nil, "patch-id", "--stable")
	if err != nil {
		return patchCheck{}, false
	}
	pc := patchCheck{r: r, ref: ref}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if pid, sha, ok := strings.Cut(line, " "); ok {
			if strings.Trim(sha, "0") == "" {
				pc.combined = pid
			} else {
				pc.commits = append(pc.commits, pid)
			}
		}
	}
	return pc, true
}

// patchCmd builds `git [-c …] <sub> <patch flags> <args>` so one diff and
// log -p print identical patches whatever the user's config. -U0: squash
// commits often land on a newer default, so context lines differ
// (research: 58/60 vs 55/60 detected).
func patchCmd(sub string, args ...string) []string {
	return slices.Concat([]string{"-c", "diff.noprefix=false", "-c", "diff.mnemonicPrefix=false", sub,
		"-U0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames"}, args)
}

// patchMatch builds one patch-id index of default's commits since the
// common merge-base of all pending branches, then marks a branch rebase-merged
// if every commit has a match (merges and empty commits have no patch-id, so
// they block this), or squash-merged if its combined diff has one.
// ponytail: index is per scan, capped at 20k commits; research suggests a disk cache keyed by default's SHA if this gets slow.
func patchMatch(ctx context.Context, root, def string, pending []patchCheck) {
	if len(pending) == 0 {
		return
	}
	args := []string{"merge-base", "--octopus", def}
	for _, p := range pending {
		args = append(args, p.ref)
	}
	out, err := git(ctx, root, args...)
	if err != nil {
		return
	}
	base := strings.TrimSpace(string(out))
	log, err := git(ctx, root, patchCmd("log", "-p", "--no-merges", "--format=commit %H",
		"--max-count=20000", base+".."+def)...)
	if err != nil || len(log) == 0 {
		return
	}
	if out, err = gitRun(ctx, root, log, nil, "patch-id", "--stable"); err != nil {
		return
	}
	index := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if pid, _, ok := strings.Cut(line, " "); ok {
			index[pid] = true
		}
	}
	for _, p := range pending {
		all := len(p.commits) == p.r.Ahead
		for _, c := range p.commits {
			all = all && index[c]
		}
		switch {
		case all:
			p.r.InDefault = row.ByRebase
		case p.combined != "" && index[p.combined]:
			p.r.InDefault = row.BySquash
		}
	}
}

// ownHistory reports whether the branch's reflog shows work made on it
// (a commit, cherry-pick, revert, real merge…), as opposed to only being
// created or fast-forwarded. Tells a merged branch from an Empty one.
// ponytail: no reflog (expired after 90 days, or never kept) counts as no history → Empty (Review), the safe side.
func ownHistory(ctx context.Context, root, branch string) bool {
	out, err := git(ctx, root, "log", "-g", "--format=%gs", "refs/heads/"+branch, "--")
	if err != nil {
		return false
	}
	for _, msg := range strings.Split(string(out), "\n") {
		if strings.Contains(msg, "Fast-forward") {
			continue
		}
		for _, p := range []string{"commit", "cherry-pick", "revert", "merge ", "pull", "am:"} {
			if strings.HasPrefix(msg, p) {
				return true
			}
		}
	}
	return false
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
