// Package clean removes rows: worktree folder → Trash, its git record set
// aside, branch deleted, hidden ref + history line kept for undo (spec §8).
package clean

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/zanthrash/arborist/internal/inuse"
	"github.com/zanthrash/arborist/internal/row"
)

// Plan sorts marked rows for the confirm box: rows to clean, rows that need
// force (cleaned only when force is on), and rows never cleaned.
func Plan(rows []row.Row, force bool) (do, needForce []row.Row, never []row.Row) {
	for _, r := range rows {
		switch {
		case isProtected(r):
			never = append(never, r)
		case r.ForceNeeded && !force:
			needForce = append(needForce, r)
		default:
			do = append(do, r)
		}
	}
	return do, needForce, never
}

// isProtected double-checks Protected beyond the bucket: the main checkout
// and the default branch are never touched, whatever the status says.
func isProtected(r row.Row) bool {
	return r.Bucket == row.Protected || r.MainWorktree || (r.Branch != "" && r.Branch == r.Default)
}

// NewBatch returns a batch id, safe inside a ref name: 20261123-150405-1a2b.
func NewBatch() string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return time.Now().Format("20060102-150405-") + hex.EncodeToString(b)
}

// trashFn is swapped in tests so they don't fill the real Trash.
var trashFn = Trash

// Clean removes one row. force means the user pressed f and this row needed
// it; force covers only the reasons known at scan time — anything new
// (branch moved, freshly dirty, someone just cd'd in) refuses.
// deleteRemote (config delete_remote) also deletes the branch it tracks on
// its remote, after the local delete; a remote refusal or failure keeps the
// local cleanup and comes back as the error.
// On partial failure the history line still records what happened.
func Clean(ctx context.Context, r row.Row, force, deleteRemote bool, batch string) (Entry, error) {
	e := Entry{Time: time.Now(), Batch: batch, Repo: r.RepoPath, Branch: r.Branch, SHA: r.Head,
		Worktree: r.WorktreePath, Forced: force && r.ForceNeeded}
	switch {
	case isProtected(r):
		return e, errors.New("protected — never cleaned")
	case r.ForceNeeded && !force:
		return e, errors.New("needs force")
	case r.Head == "":
		return e, errors.New("no commit recorded — rescan")
	}
	if err := recheck(ctx, r); err != nil {
		return e, err
	}

	// From here on things change on disk: always log.
	err := run(ctx, r, &e, deleteRemote)
	if err != nil {
		e.Error = err.Error()
	}
	e.Restore = restoreCmd(e)
	if herr := appendHistory(e); herr != nil && err == nil {
		err = fmt.Errorf("cleaned, but history log failed: %w", herr)
	}
	return e, err
}

func run(ctx context.Context, r row.Row, e *Entry, deleteRemote bool) error {
	name := r.Branch
	if name == "" {
		name = "detached-" + r.Head[:min(12, len(r.Head))]
	}
	e.HiddenRef = "refs/arborist/trash/" + e.Batch + "/" + name
	if _, err := git(ctx, r.RepoPath, "update-ref", e.HiddenRef, r.Head); err != nil {
		e.HiddenRef = ""
		return fmt.Errorf("keep commits safe: %w", err) // nothing touched yet
	}

	if r.WorktreePath != "" {
		admin, err := adminDir(ctx, r)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(r.WorktreePath); err == nil {
			if e.TrashPath, err = trashFn(r.WorktreePath); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// ponytail: one worktree's admin dir set aside instead of `git worktree prune`,
		// which would prune every missing worktree in the repo and can't be undone.
		if admin != "" {
			stash := filepath.Join(filepath.Dir(filepath.Dir(admin)), "arborist-trash", e.Batch, filepath.Base(admin))
			if err := os.MkdirAll(filepath.Dir(stash), 0o755); err != nil {
				return err
			}
			if err := os.Rename(admin, stash); err != nil {
				return fmt.Errorf("set aside git worktree record: %w", err)
			}
			e.AdminDir, e.AdminStash = admin, stash
		}
	}

	if r.Branch != "" {
		if deleteRemote && r.Upstream != "" {
			// Read before branch -D, which drops the branch's config.
			e.Remote, e.RemoteBranch = tracking(ctx, r)
		}
		if _, err := git(ctx, r.RepoPath, "branch", "-D", "--", r.Branch); err != nil {
			return fmt.Errorf("delete branch: %w", err)
		}
		e.BranchDeleted = true
		if e.Remote != "" {
			if err := deleteRemoteBranch(ctx, r, e); err != nil {
				return fmt.Errorf("cleaned locally, remote branch kept: %w", err)
			}
		}
	}
	return nil
}

// tracking returns the remote and remote branch name r.Branch tracks, or ""
// when it tracks nothing on a remote (no upstream, or a local branch).
func tracking(ctx context.Context, r row.Row) (remote, branch string) {
	rem, err1 := git(ctx, r.RepoPath, "config", "--get", "branch."+r.Branch+".remote")
	mrg, err2 := git(ctx, r.RepoPath, "config", "--get", "branch."+r.Branch+".merge")
	remote = strings.TrimSpace(string(rem))
	branch, ok := strings.CutPrefix(strings.TrimSpace(string(mrg)), "refs/heads/")
	if err1 != nil || err2 != nil || remote == "" || remote == "." || !ok {
		return "", ""
	}
	return remote, branch
}

// deleteRemoteBranch deletes e.RemoteBranch on e.Remote, only if it still
// points at r.Head or an ancestor of it: never drop commits we don't have.
func deleteRemoteBranch(ctx context.Context, r row.Row, e *Entry) error {
	ref := "refs/heads/" + e.RemoteBranch
	out, err := git(ctx, r.RepoPath, "ls-remote", "--", e.Remote, ref)
	if err != nil {
		return err
	}
	sha, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
	if sha == "" {
		return nil // already gone on the remote: nothing to delete
	}
	if _, err := git(ctx, r.RepoPath, "merge-base", "--is-ancestor", sha, r.Head); err != nil {
		return fmt.Errorf("%s/%s has commits not in this branch", e.Remote, e.RemoteBranch)
	}
	// The lease makes the push refuse if the remote moved since ls-remote.
	if _, err := git(ctx, r.RepoPath, "push", "--force-with-lease="+ref+":"+sha, e.Remote, "--delete", ref); err != nil {
		return err
	}
	e.RemoteSHA, e.RemoteDeleted = sha, true
	return nil
}

// adminDir finds the .git/worktrees/<id> whose gitdir points at r's worktree.
func adminDir(ctx context.Context, r row.Row) (string, error) {
	out, err := git(ctx, r.RepoPath, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	base := filepath.Join(strings.TrimSpace(string(out)), "worktrees")
	ents, err := os.ReadDir(base)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	want := resolve(r.WorktreePath)
	for _, d := range ents {
		b, err := os.ReadFile(filepath.Join(base, d.Name(), "gitdir"))
		if err != nil {
			continue
		}
		if resolve(filepath.Dir(strings.TrimSpace(string(b)))) == want {
			return filepath.Join(base, d.Name()), nil
		}
	}
	return "", nil // already pruned
}

// recheck re-verifies the row live just before deleting (the scan may be
// stale). Problems known at scan time were accepted by force; new ones refuse.
func recheck(ctx context.Context, r row.Row) error {
	if r.Branch != "" {
		out, err := git(ctx, r.RepoPath, "rev-parse", "--verify", "-q", "refs/heads/"+r.Branch)
		if err != nil {
			return errors.New("branch is gone or moved since the scan — rescan")
		}
		if strings.TrimSpace(string(out)) != r.Head {
			return errors.New("branch has new commits since the scan — rescan")
		}
	}
	if r.WorktreePath == "" {
		return nil
	}
	if !r.Locked {
		admin, err := adminDir(ctx, r)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(admin, "locked")); admin != "" && err == nil {
			return errors.New("worktree was locked since the scan — rescan")
		}
	}
	if _, err := os.Lstat(r.WorktreePath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil // folder already gone: only git records left
		}
		return err
	}
	if out, err := git(ctx, r.WorktreePath, "rev-parse", "HEAD"); err == nil && strings.TrimSpace(string(out)) != r.Head {
		return errors.New("worktree moved to another commit since the scan — rescan")
	}
	if r.Dirty == 0 {
		out, err := git(ctx, r.WorktreePath, "status", "--porcelain")
		if err != nil {
			return fmt.Errorf("check for changes: %w", err)
		}
		if len(bytes.TrimSpace(out)) > 0 {
			return errors.New("has uncommitted changes now — rescan")
		}
	}
	if !r.InUse {
		wt := []string{r.WorktreePath}
		used, err := inuse.Check(wt)
		if err == nil && len(used) == 0 {
			used, err = inuse.OpenFiles(wt)
		}
		if err != nil {
			return fmt.Errorf("check if in use: %w", err)
		}
		for _, u := range used {
			return errors.New("in use right now by " + u.Label())
		}
	}
	return nil
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0") // remote ops fail, never hang on a password prompt
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func resolve(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if r, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(r, filepath.Base(p)) // leaf gone (prunable)
	}
	return filepath.Clean(p)
}
