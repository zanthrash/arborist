package row

import (
	"fmt"
	"strings"
)

// PR states for Row.PR. Task 006 sets them; until then every row is
// PRUnknown, which is the correct offline behaviour.
const (
	PRUnknown = ""       // not looked up, offline, or no auth
	PRNone    = "none"   // looked up: no PR for this branch
	PROpen    = "open"   // any open PR
	PRMerged  = "merged" // newest PR merged (see Row.PRNewCommits)
	PRClosed  = "closed" // closed without merge
)

// How git proved every commit of a branch is in the default branch (Row.InDefault).
const (
	ByAncestor = "ancestor" // tip reachable from default (true merge, fast-forward)
	ByRebase   = "rebase"   // every commit has an equal patch in default (rebase merge)
	BySquash   = "squash"   // combined diff equals one default commit (squash merge)
)

// DefaultProtected is the protected_branches default (spec §5). `*` matches
// any run of characters, slashes included.
var DefaultProtected = []string{"main", "master", "develop", "release/*", "hotfix/*"}

// Verdict is what Judge decides for one row.
type Verdict struct {
	Status  string
	Bucket  Bucket
	Force   bool     // Review row that can only be cleaned with force
	Reasons []string // every applicable reason, worst first
}

// statuses, worst first (spec §5). Index = rank.
var statuses = []struct {
	name   string
	bucket Bucket
	force  bool
}{
	{"Protected", Protected, false},
	// ponytail: "Not checked" (a git read failed) isn't in §5; ranked just below Protected so a failed read can never look safe.
	{"Not checked", Review, true},
	{"Locked", Review, true},
	{"In use", Review, true},
	{"Dirty", Review, true},
	{"Unpushed", Review, true},
	{"Changed after merge", Review, true},
	{"Local only", Review, true},
	{"Detached orphan", Review, true},
	{"Closed unmerged", Review, false},
	{"Open PR", Review, false},
	{"Upstream gone", Review, false},
	// ponytail: "Not merged" isn't in §5: PR known to be absent, upstream still there, git can't prove merged. Fallback only.
	{"Not merged", Review, false},
	{"Empty", Review, false},
	{"PR unknown", Review, false},
	{"Merged", Cleanable, false},
	{"In default", Cleanable, false},
	{"On remote", Cleanable, false},
	{"Prunable", Cleanable, false},
}

var rank = func() map[string]int {
	m := map[string]int{}
	for i, s := range statuses {
		m[s.name] = i
	}
	return m
}()

// Classify sets r's Status, Bucket, ForceNeeded and Reasons from its facts.
// Call it again after changing any input (PR, InUse, protected list).
func Classify(r *Row, protected []string) {
	v := Judge(*r, protected)
	r.Status, r.Bucket, r.ForceNeeded, r.Reasons = v.Status, v.Bucket, v.Force, v.Reasons
}

// Judge is the status table of spec §5 as a pure function of a row's facts:
// no git, no I/O. Worst status wins; Reasons lists every applicable one.
func Judge(r Row, protected []string) Verdict {
	type hit struct {
		rank int
		why  string
	}
	var hits []hit
	add := func(status, why string, args ...any) {
		hits = append(hits, hit{rank[status], fmt.Sprintf(why, args...)})
	}
	def := r.Default
	if def == "" {
		def = "the default branch"
	}
	pr := "PR"
	if r.PRNum > 0 {
		pr = fmt.Sprintf("PR #%d", r.PRNum)
	}
	live := r.WorktreePath != "" && !r.Prunable

	// Protected: main worktree, default branch, branch checked out in main worktree, protected names.
	isProtected := false
	if r.MainWorktree {
		isProtected = true
		if r.Branch != "" {
			add("Protected", "checked out in the repo's main worktree")
		} else {
			add("Protected", "the repo's main worktree")
		}
	}
	if r.Branch != "" && r.Branch == r.Default {
		isProtected = true
		add("Protected", "the default branch")
	}
	for _, p := range protected {
		if r.Branch != "" && globMatch(p, r.Branch) {
			isProtected = true
			add("Protected", "protected branch name (%s)", p)
		}
	}

	if r.CheckErr != "" {
		add("Not checked", "couldn't read git state: %s", r.CheckErr)
	}
	if r.Locked && r.WorktreePath != "" {
		add("Locked", "worktree is locked (git worktree lock)")
	}
	if r.InUse && live {
		if r.InUseBy != "" {
			add("In use", "in use by %s", r.InUseBy)
		} else {
			add("In use", "a program is running inside the worktree")
		}
	}
	if r.Dirty > 0 && live {
		add("Dirty", "%s uncommitted or untracked", plural(r.Dirty, "file"))
	}

	// proven: every commit is known to be in default, by git or by a merged PR the tip matches.
	proven := r.InDefault != "" || (r.PR == PRMerged && r.PRNewCommits == 0)
	hasPR := r.PR == PROpen || r.PR == PRMerged || r.PR == PRClosed

	switch {
	case r.Branch == "": // detached HEAD: in default, on a remote, or orphan
		switch {
		case r.CheckErr != "": // nothing provable; "Not checked" already says why
		case r.InDefault != "":
			add("In default", "detached commit is already in %s", def)
		case r.Unpushed == 0:
			add("On remote", "detached commit is on a remote")
		default:
			add("Detached orphan", "detached HEAD with %s not in %s or any remote", plural(r.Unpushed, "commit"), def)
		}
	case isProtected:
		if r.Unpushed > 0 && r.InDefault == "" {
			add("Unpushed", "%s on no remote and not in %s", plural(r.Unpushed, "commit"), def)
		}
	default:
		if r.PR == PRMerged && r.PRNewCommits > 0 {
			add("Changed after merge", "%s merged, but %s came after", pr, plural(r.PRNewCommits, "local commit"))
		}
		if r.Unpushed > 0 && !proven {
			add("Unpushed", "%s on no remote and not in %s", plural(r.Unpushed, "commit"), def)
		}
		// Unknown default: can't count unique commits, so assume there are some.
		unique := r.Ahead > 0 || r.Default == ""
		// ponytail: PR unknown counts as "no PR" here and for Upstream gone: stricter (Local only needs force).
		if !hasPR && r.Upstream == "" && unique && !proven {
			add("Local only", "no PR and no upstream; has commits not in %s", def)
		}
		if r.PR == PRClosed {
			add("Closed unmerged", "%s was closed without merging", pr)
		}
		if r.PR == PROpen {
			add("Open PR", "%s is still open", pr)
		}
		if r.UpstreamGone && !hasPR && !proven {
			add("Upstream gone", "upstream branch was deleted and git can't prove it's merged")
		}
		if r.Empty && !proven {
			add("Empty", "no commits of its own yet")
		}
		if r.PR == PRUnknown && !proven {
			add("PR unknown", "PR state unknown (offline or not checked) and git can't prove it's merged")
		}
		if r.PR == PRMerged && r.PRNewCommits == 0 {
			add("Merged", "%s was merged", pr)
		}
		switch r.InDefault {
		case ByAncestor:
			add("In default", "every commit is already in %s", def)
		case ByRebase:
			add("In default", "every commit has a copy in %s (rebase merge)", def)
		case BySquash:
			add("In default", "all its changes are in one %s commit (squash merge)", def)
		}
	}
	if r.Prunable {
		add("Prunable", "worktree folder is gone (git worktree prune)")
	}

	worst, needForce := len(statuses), false
	for _, h := range hits {
		worst = min(worst, h.rank)
		needForce = needForce || statuses[h.rank].force
	}
	if !proven && r.Branch != "" && worst >= rank["Merged"] {
		add("Not merged", "has commits not in %s", def)
		worst = min(worst, rank["Not merged"])
	}
	if worst == len(statuses) { // nothing matched: never guess Cleanable
		add("Not checked", "no status rule matched")
		worst, needForce = rank["Not checked"], true
	}

	// Stable sort by rank keeps the order rules were added within a rank.
	reasons := make([]string, 0, len(hits))
	for rk := range statuses {
		for _, h := range hits {
			if h.rank == rk {
				reasons = append(reasons, h.why)
			}
		}
	}
	s := statuses[worst]
	return Verdict{Status: s.name, Bucket: s.bucket, Force: needForce && s.bucket == Review, Reasons: reasons}
}

// globMatch reports whether name matches pattern, where `*` matches any run
// of characters (slashes too), so release/* also covers release/1/hotfix.
func globMatch(pattern, name string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == name
	}
	if !strings.HasPrefix(name, parts[0]) {
		return false
	}
	name = name[len(parts[0]):]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(name, p)
		if i < 0 {
			return false
		}
		name = name[i+len(p):]
	}
	return strings.HasSuffix(name, parts[len(parts)-1])
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
