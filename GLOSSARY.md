# Glossary

**Worktree** — an extra checkout of a repo in its own folder, often made by an AI tool. Belongs to exactly one repo.

**Branch** — a local git branch in a discovered repo, with or without a worktree.

**Row** — one branch plus its worktree, if any. Its status is the worse of the two.

**Status** — the one label a row shows (e.g. Merged, Closed unmerged, Local only). Each status sits in one bucket: Cleanable, Review, or Protected.

**Cleanable** — safe to clean, picked by "clean all"; shown as **Ready to clean**: PR merged, or every commit already in the default branch. A closed-but-unmerged PR is _not_ Cleanable.

**Review** — can be cleaned only when picked by hand, sometimes only with force. Never picked by "clean all". Shown as **Needs a look**.

**Protected** — never cleaned, even with force: main worktree, default branch, branch checked out in the main worktree, protected branch names.

**Cleanup** — removing a worktree folder and deleting its local branch; remote branch deletion is opt-in.

**Force** — the user's explicit override that lets a Review row with Dirty, Unpushed, locked, or in-use state be cleaned. Never overrides Protected.

**Dirty** — a worktree with uncommitted changes or untracked files (ignored files don't count).

**Unpushed** — a branch with commits that are on no remote and not in the default branch.
_Avoid_: using "dirty" for this.

**Scan root** — a folder walked to find repos (default: home, minus `~/Library`, plus the TUIOS worktree folder). Worktrees outside roots are still found through their repo.

**Batch** — the rows cleaned by one confirm. Undo works on a whole batch.

**Undo** — putting a batch back as it was: worktree folders back from the Trash, branches re-created at their old commit. Guaranteed for 30 days.
