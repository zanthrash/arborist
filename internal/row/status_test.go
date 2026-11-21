package row

import (
	"slices"
	"strings"
	"testing"
)

// base: an unremarkable branch with a live worktree, pushed, not merged, PR unknown.
func base() Row {
	return Row{Repo: "r", Branch: "feat", WorktreePath: "/w", Default: "main", Upstream: "refs/remotes/origin/feat", Ahead: 2}
}

func with(f func(*Row)) Row { r := base(); f(&r); return r }

func TestJudgeTable(t *testing.T) {
	cases := []struct {
		name   string
		row    Row
		status string
		bucket Bucket
		force  bool
	}{
		// One per §5 row, worst first.
		{"main worktree", with(func(r *Row) { r.MainWorktree = true }), "Protected", Protected, false},
		{"default branch", with(func(r *Row) { r.Branch = "main" }), "Protected", Protected, false},
		{"protected name glob", with(func(r *Row) { r.Branch = "release/2.0/rc" }), "Protected", Protected, false},
		{"detached main worktree", with(func(r *Row) { r.Branch, r.MainWorktree = "", true }), "Protected", Protected, false},
		{"locked", with(func(r *Row) { r.Locked = true }), "Locked", Review, true},
		{"in use", with(func(r *Row) { r.InUse = true }), "In use", Review, true},
		{"dirty", with(func(r *Row) { r.Dirty = 2 }), "Dirty", Review, true},
		{"unpushed", with(func(r *Row) { r.Unpushed = 2 }), "Unpushed", Review, true},
		{"changed after merge", with(func(r *Row) { r.PR, r.PRNum, r.PRNewCommits = PRMerged, 7, 1 }), "Changed after merge", Review, true},
		{"local only", with(func(r *Row) { r.Upstream, r.PR = "", PRNone }), "Local only", Review, true},
		{"detached orphan", with(func(r *Row) { r.Branch, r.Unpushed = "", 1 }), "Detached orphan", Review, true},
		{"closed unmerged", with(func(r *Row) { r.PR = PRClosed }), "Closed unmerged", Review, false},
		{"open PR", with(func(r *Row) { r.PR = PROpen }), "Open PR", Review, false},
		{"open PR even if in default", with(func(r *Row) { r.PR, r.InDefault = PROpen, ByAncestor }), "Open PR", Review, false},
		{"upstream gone", with(func(r *Row) { r.UpstreamGone, r.PR = true, PRNone }), "Upstream gone", Review, false},
		{"empty", with(func(r *Row) { r.Ahead, r.Empty, r.PR = 0, true, PRNone }), "Empty", Review, false},
		{"PR unknown", base(), "PR unknown", Review, false},
		{"merged PR", with(func(r *Row) { r.PR, r.PRNum = PRMerged, 3 }), "Merged", Cleanable, false},
		{"in default ancestor", with(func(r *Row) { r.Ahead, r.InDefault = 0, ByAncestor }), "In default", Cleanable, false},
		{"in default cherry", with(func(r *Row) { r.InDefault = ByRebase }), "In default", Cleanable, false},
		{"in default squash", with(func(r *Row) { r.InDefault = BySquash }), "In default", Cleanable, false},
		{"prunable, branch merged", with(func(r *Row) { r.Prunable, r.InDefault = true, ByAncestor }), "In default", Cleanable, false},
		{"prunable, detached in default", with(func(r *Row) { r.Branch, r.Prunable, r.InDefault = "", true, ByAncestor }), "In default", Cleanable, false},
		{"detached on remote", with(func(r *Row) { r.Branch = "" }), "On remote", Cleanable, false},

		// Fallbacks and safety.
		{"not merged, PR none, upstream alive", with(func(r *Row) { r.PR = PRNone }), "Not merged", Review, false},
		{"git read failed", with(func(r *Row) { r.CheckErr = "boom"; r.InDefault = ByAncestor }), "Not checked", Review, true},
		{"unknown default never cleanable", with(func(r *Row) { r.Default, r.Ahead = "", 0 }), "PR unknown", Review, false},

		// Worst wins.
		{"dirty + unpushed + merged PR", with(func(r *Row) { r.Dirty, r.Unpushed, r.PR, r.PRNewCommits = 1, 2, PRMerged, 2 }), "Dirty", Review, true},
		{"locked + dirty", with(func(r *Row) { r.Locked, r.Dirty = true, 3 }), "Locked", Review, true},
		{"protected + dirty + in use", with(func(r *Row) { r.Branch, r.Dirty, r.InUse = "develop", 1, true }), "Protected", Protected, false},
		{"open PR + dirty: force from dirty", with(func(r *Row) { r.PR, r.Dirty = PROpen, 1 }), "Dirty", Review, true},
		{"prunable, branch empty", with(func(r *Row) { r.Prunable, r.Ahead, r.Empty = true, 0, true }), "Empty", Review, false},
		{"prunable, branch unpushed", with(func(r *Row) { r.Prunable, r.Unpushed = true, 2 }), "Unpushed", Review, true},
		{"prunable worktree ignores dirty", with(func(r *Row) { r.Prunable, r.Dirty, r.InDefault = true, 4, ByAncestor }), "In default", Cleanable, false},
		{"squash-merged, remote branch deleted", with(func(r *Row) { r.Unpushed, r.UpstreamGone, r.InDefault = 2, true, BySquash }), "In default", Cleanable, false},
		{"merged PR covers unpushed", with(func(r *Row) { r.Unpushed, r.PR = 2, PRMerged }), "Merged", Cleanable, false},
		{"closed PR beats in default", with(func(r *Row) { r.PR, r.InDefault = PRClosed, ByAncestor }), "Closed unmerged", Review, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := Judge(c.row, DefaultProtected)
			if v.Status != c.status || v.Bucket != c.bucket || v.Force != c.force {
				t.Errorf("got %s/%s force=%v, want %s/%s force=%v\n  reasons: %v",
					v.Status, v.Bucket, v.Force, c.status, c.bucket, c.force, v.Reasons)
			}
			if len(v.Reasons) == 0 {
				t.Error("no reasons")
			}
		})
	}
}

// Reasons lists every applicable reason, worst first.
func TestJudgeListsEveryReason(t *testing.T) {
	r := with(func(r *Row) { r.Locked, r.Dirty, r.Unpushed, r.UpstreamGone, r.PR = true, 3, 2, true, PRNone })
	v := Judge(r, DefaultProtected)
	want := []string{"locked", "3 files uncommitted", "2 commits on no remote", "upstream branch was deleted"}
	if len(v.Reasons) != len(want) {
		t.Fatalf("reasons = %q", v.Reasons)
	}
	for i, w := range want {
		if !strings.Contains(v.Reasons[i], w) {
			t.Errorf("reason %d = %q, want it to mention %q", i, v.Reasons[i], w)
		}
	}
}

// Protected rows can never be Cleanable or force-cleanable, whatever else is true.
func TestProtectedNeverCleanable(t *testing.T) {
	for _, b := range []string{"main", "master", "develop", "release/x", "hotfix/a/b", "custom"} {
		r := with(func(r *Row) {
			r.Branch, r.InDefault, r.PR, r.Prunable, r.Ahead = b, ByAncestor, PRMerged, true, 0
		})
		v := Judge(r, append(slices.Clone(DefaultProtected), "custom"))
		if v.Bucket != Protected || v.Force {
			t.Errorf("%s: %s/%s force=%v", b, v.Status, v.Bucket, v.Force)
		}
	}
	// Not protected: names that only look similar.
	for _, b := range []string{"mainline", "release", "my/release/x"} {
		if v := Judge(with(func(r *Row) { r.Branch = b }), DefaultProtected); v.Bucket == Protected {
			t.Errorf("%s wrongly protected", b)
		}
	}
}

func TestClassifySetsRow(t *testing.T) {
	r := with(func(r *Row) { r.Dirty = 1 })
	Classify(&r, nil)
	if r.Status != "Dirty" || r.Bucket != Review || !r.ForceNeeded || len(r.Reasons) == 0 {
		t.Fatalf("%+v", r)
	}
}
