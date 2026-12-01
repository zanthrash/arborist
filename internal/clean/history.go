package clean

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Entry is one history.jsonl line: one cleaned row (spec §9). Undo (task 012)
// reads these back.
type Entry struct {
	Time          time.Time `json:"time"`
	Batch         string    `json:"batch"`
	Repo          string    `json:"repo"`
	Branch        string    `json:"branch,omitempty"` // "" = detached HEAD
	SHA           string    `json:"sha"`
	HiddenRef     string    `json:"hidden_ref,omitempty"`
	Worktree      string    `json:"worktree,omitempty"`
	TrashPath     string    `json:"trash_path,omitempty"`
	AdminDir      string    `json:"admin_dir,omitempty"`   // .git/worktrees/<id> it came from
	AdminStash    string    `json:"admin_stash,omitempty"` // where that dir was moved
	BranchDeleted bool      `json:"branch_deleted,omitempty"`
	Forced        bool      `json:"forced,omitempty"`
	RemoteDeleted bool      `json:"remote_deleted,omitempty"`
	Remote        string    `json:"remote,omitempty"`        // remote the branch tracked, e.g. "origin"; set when delete_remote tried
	RemoteBranch  string    `json:"remote_branch,omitempty"` // branch name on that remote
	RemoteSHA     string    `json:"remote_sha,omitempty"`    // where the remote branch pointed when deleted
	Error         string    `json:"error,omitempty"`         // partial cleanup: what failed
	Restore       string    `json:"restore"`                 // shell commands that undo it by hand

	// Set by undo (task 012). An attempted item is never retried by `U`, so
	// pressing it again steps further back; Restore still works by hand.
	Undone     bool      `json:"undone,omitempty"`
	UndoneAt   time.Time `json:"undone_at,omitempty"`
	UndoFailed string    `json:"undo_failed,omitempty"` // why it couldn't come back
}

// HistoryPath is overridable for tests.
var HistoryPath = func() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library/Application Support/arborist/history.jsonl")
}()

func appendHistory(e Entry) error {
	if err := os.MkdirAll(filepath.Dir(HistoryPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(HistoryPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(e)
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// restoreCmd builds the by-hand undo for e, for batches older than `U` reaches.
func restoreCmd(e Entry) string {
	var p []string
	if e.TrashPath != "" {
		p = append(p, "mv "+q(e.TrashPath)+" "+q(e.Worktree))
	}
	if e.AdminStash != "" {
		p = append(p, "mv "+q(e.AdminStash)+" "+q(e.AdminDir))
	}
	if e.BranchDeleted {
		p = append(p, "git -C "+q(e.Repo)+" branch "+q(e.Branch)+" "+e.SHA)
	}
	if e.TrashPath != "" {
		p = append(p, "git -C "+q(e.Repo)+" worktree repair "+q(e.Worktree))
	}
	if e.RemoteDeleted {
		p = append(p, "git -C "+q(e.Repo)+" push "+q(e.Remote)+" "+q(e.RemoteSHA+":refs/heads/"+e.RemoteBranch))
	}
	return strings.Join(p, " && ")
}

func q(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
