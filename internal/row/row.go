// Package row holds the Row: one local branch plus its worktree, if any (spec §1).
package row

import "time"

type Bucket int

const (
	Cleanable Bucket = iota // shown "Ready to clean"
	Review                  // shown "Needs a look"
	Protected
)

func (b Bucket) String() string {
	return [...]string{"Ready to clean", "Needs a look", "Protected"}[b]
}

type Row struct {
	Repo         string // display name
	RepoPath     string // main worktree path (identity)
	Branch       string // "" = detached HEAD
	Head         string // commit SHA
	WorktreePath string // "" = branch only
	MainWorktree bool   // WorktreePath is the repo's main worktree
	Prunable     bool   // worktree folder is gone
	Tool         string // creator tool tag

	LastCommit  time.Time
	LastTouched time.Time

	Dirty, Unpushed int
	Ahead, Behind   int

	// Merge facts (scan, task 005). Default is the default branch's short
	// name ("main"); "" = unknown, so nothing can be proven merged.
	Default      string
	Upstream     string // tracking ref, "" = none
	UpstreamGone bool
	InDefault    string // ByAncestor/ByCherry/BySquash; "" = git can't prove merged
	Empty        bool   // zero unique commits ever (not Merged)
	CheckErr     string // a git read failed: never Cleanable

	PR           string // PRUnknown/PRNone/PROpen/PRMerged/PRClosed (status.go)
	PRNum        int
	PRNewCommits int   // merged PR: local commits beyond the PR's head (task 006)
	SizeBytes    int64 // -1 = still computing

	Locked, InUse bool
	InUseBy       string // who is inside, e.g. "Claude (busy), zsh" (task 007)

	// Set by Classify from the facts above.
	Status      string // worst status, e.g. "Merged", "Dirty"
	Bucket      Bucket
	ForceNeeded bool     // Review row that cleans only with force
	Reasons     []string // every reason, for the details pane
}
