# Glossary

**Worktree** — an extra checkout of a repo in its own folder, often made by an AI tool. Belongs to exactly one repo.

**Branch** — a local git branch in a discovered repo, with or without a worktree.

**Cleanable** — a branch or worktree whose PR is merged/closed, or whose commits are all already in the default branch.

**Cleanup** — removing a worktree folder and deleting its local branch; remote branch deletion is opt-in.

**Dirty** — has uncommitted or unpushed changes. Cleanup refuses dirty items unless forced.
