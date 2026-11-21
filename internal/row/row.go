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

	PR        string // "", "open", "merged", "closed", "offline", "no auth"
	PRNum     int
	SizeBytes int64 // -1 = still computing

	Locked, InUse bool

	Status  string   // worst status, e.g. "Merged", "Dirty"
	Bucket  Bucket
	Reasons []string // every reason, for the details pane
}
