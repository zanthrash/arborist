package clean

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// KeepFor is how long undo is guaranteed (spec §9).
const KeepFor = 30 * 24 * time.Hour

// ReadHistory returns every log line, oldest first. Bad lines are skipped.
func ReadHistory() ([]Entry, error) {
	b, err := os.ReadFile(HistoryPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Batch != "" {
			out = append(out, e)
		}
	}
	return out, nil
}

// writeHistory replaces the log atomically (temp file + rename).
// ponytail: whole-file rewrite; fine for a 30-day log, append-only undo records if it grows.
func writeHistory(es []Entry) error {
	var buf bytes.Buffer
	for _, e := range es {
		b, _ := json.Marshal(e)
		buf.Write(append(b, '\n'))
	}
	tmp := HistoryPath + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, HistoryPath)
}

func attempted(e Entry) bool { return e.Undone || e.UndoFailed != "" }

// LastBatch is the newest batch within KeepFor that still has items `U`
// hasn't tried. Returns its id and those items ("" when nothing to undo).
func LastBatch(es []Entry, now time.Time) (string, []Entry) {
	for i := len(es) - 1; i >= 0; i-- {
		e := es[i]
		if attempted(e) || now.Sub(e.Time) > KeepFor {
			continue
		}
		var items []Entry
		for _, x := range es {
			if x.Batch == e.Batch && !attempted(x) {
				items = append(items, x)
			}
		}
		return e.Batch, items
	}
	return "", nil
}

// CanRestore is the pre-check for the undo box: "" if the item can come back
// fully, else why not. It changes nothing.
func CanRestore(ctx context.Context, e Entry) string {
	if _, err := os.Stat(e.Repo); err != nil {
		return "can't restore: repo folder is gone"
	}
	if e.Worktree != "" && e.TrashPath != "" {
		if _, err := os.Lstat(e.TrashPath); err != nil {
			return "can't restore: folder no longer in Trash"
		}
		if _, err := os.Lstat(e.Worktree); err == nil {
			return "can't restore: something else is at " + e.Worktree + " now"
		}
	}
	if e.AdminStash != "" {
		if _, err := os.Stat(e.AdminStash); err != nil {
			return "can't restore: git's worktree record is gone"
		}
		if _, err := os.Lstat(e.AdminDir); err == nil {
			return "can't restore: git already has a worktree named " + filepath.Base(e.AdminDir)
		}
	}
	if e.BranchDeleted {
		if _, err := git(ctx, e.Repo, "rev-parse", "--verify", "-q", "refs/heads/"+e.Branch); err == nil {
			return "can't restore: branch name " + e.Branch + " is taken"
		}
	}
	if _, err := git(ctx, e.Repo, "cat-file", "-e", e.SHA+"^{commit}"); err != nil {
		return "can't restore: commit " + e.SHA[:min(7, len(e.SHA))] + " is gone"
	}
	return remoteCheck(ctx, e)
}

// remoteCheck: a deleted remote branch can come back only if we can reach
// the remote and the name is free there (or already back where it was).
func remoteCheck(ctx context.Context, e Entry) string {
	if !e.RemoteDeleted {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", e.Repo, "ls-remote", "--exit-code", e.Remote, "refs/heads/"+e.RemoteBranch)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case err == nil && strings.HasPrefix(string(out), e.RemoteSHA):
		return "" // already back
	case err == nil:
		return "can't restore: " + e.Remote + "/" + e.RemoteBranch + " exists again with other commits"
	case errors.As(err, &exit) && exit.ExitCode() == 2:
		return "" // not there: free to push
	}
	return "can't restore: offline, remote branch needs pushing back (try U later or the restore command)"
}

// remotePush puts the remote branch back where it was; the lease makes the
// push fail rather than overwrite a branch someone created meanwhile.
func remotePush(ctx context.Context, e Entry) error {
	ref := "refs/heads/" + e.RemoteBranch
	_, err := git(ctx, e.Repo, "push", "--force-with-lease="+ref+":", e.Remote, e.RemoteSHA+":"+ref)
	return err
}

// Restore puts one item back fully or not at all (spec §9): every step done
// is reversed if a later one fails. Never overwrites.
func Restore(ctx context.Context, e Entry) error {
	if why := CanRestore(ctx, e); why != "" {
		return errors.New(why)
	}
	var undo []func()
	rollback := func(err error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
		return err
	}

	if e.AdminStash != "" {
		if err := os.MkdirAll(filepath.Dir(e.AdminDir), 0o755); err != nil {
			return err
		}
		if err := renameExcl(e.AdminStash, e.AdminDir); err != nil {
			return fmt.Errorf("can't restore: put back git's worktree record: %w", err)
		}
		undo = append(undo, func() { _ = os.Rename(e.AdminDir, e.AdminStash) })
	}
	if e.Worktree != "" && e.TrashPath != "" {
		if err := os.MkdirAll(filepath.Dir(e.Worktree), 0o755); err != nil {
			return rollback(err)
		}
		if err := renameExcl(e.TrashPath, e.Worktree); err != nil {
			return rollback(fmt.Errorf("can't restore: move folder back from Trash: %w", err))
		}
		undo = append(undo, func() { _ = os.Rename(e.Worktree, e.TrashPath) })
	}
	if e.BranchDeleted {
		// No "-f": fails rather than overwrite a branch made since the check.
		if _, err := git(ctx, e.Repo, "branch", "--", e.Branch, e.SHA); err != nil {
			return rollback(fmt.Errorf("can't restore: recreate branch: %w", err))
		}
		undo = append(undo, func() { _, _ = git(context.Background(), e.Repo, "branch", "-D", "--", e.Branch) })
	}
	if e.RemoteDeleted {
		if err := remotePush(ctx, e); err != nil {
			return rollback(fmt.Errorf("can't restore: push remote branch back: %w", err))
		}
	}
	// From here the item is back; leftovers below are tidy-ups, not failures.
	if e.Worktree != "" && e.TrashPath != "" {
		_, _ = git(ctx, e.Repo, "worktree", "repair", e.Worktree)
	}
	if e.HiddenRef != "" {
		_, _ = git(ctx, e.Repo, "update-ref", "-d", e.HiddenRef)
	}
	if e.AdminStash != "" {
		_ = os.Remove(filepath.Dir(e.AdminStash)) // empty batch dir only
	}
	return nil
}

// Outcome is one item's undo result: Why "" = restored.
type Outcome struct {
	E   Entry
	Why string
}

// MarkUndo records the outcome of one `U`: restored items Undone, the rest
// UndoFailed with their reason. Matching is by batch + repo + branch + SHA.
func MarkUndo(batch string, results []Outcome, now time.Time) error {
	es, err := ReadHistory()
	if err != nil {
		return err
	}
	for i, e := range es {
		if e.Batch != batch || attempted(e) {
			continue
		}
		for _, o := range results {
			item, why := o.E, o.Why
			if item.Repo == e.Repo && item.Branch == e.Branch && item.SHA == e.SHA && item.Worktree == e.Worktree {
				if why == "" {
					es[i].Undone, es[i].UndoneAt = true, now
				} else {
					es[i].UndoFailed = why
				}
			}
		}
	}
	return writeHistory(es)
}

// Prune drops log lines older than KeepFor and the hidden refs and set-aside
// git records they kept alive (spec §9). Trash contents are left to macOS.
func Prune(ctx context.Context, now time.Time) error {
	es, err := ReadHistory()
	if err != nil || len(es) == 0 {
		return err
	}
	keep := es[:0:0]
	for _, e := range es {
		if now.Sub(e.Time) <= KeepFor {
			keep = append(keep, e)
			continue
		}
		if e.HiddenRef != "" && !e.Undone {
			_, _ = git(ctx, e.Repo, "update-ref", "-d", e.HiddenRef)
		}
		if e.AdminStash != "" && !e.Undone {
			_ = os.RemoveAll(e.AdminStash)
			_ = os.Remove(filepath.Dir(e.AdminStash))
		}
	}
	if len(keep) == len(es) {
		return nil
	}
	return writeHistory(keep)
}
