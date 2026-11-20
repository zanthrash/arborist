---
title: Edge cases for what's cleanable and protected
labels: [wayfinder:grilling]
status: closed
assignee: zthrash_rba
blocked_by: [003]
parent: map
---

## Question

Pin the exact rules: never touch main worktree, default branch, currently checked-out branch, protected names (develop/release/*?); PR closed-unmerged — cleanable or just flagged; open PR but branch in main; branches with no upstream and no PR; detached-HEAD worktrees; worktrees whose folder is gone (prunable); locked worktrees. Output: decision table → status label shown in UI.

## Resolution

Row = branch + its worktree (if any); status = worst of the two, details pane lists **every** reason. Buckets: **Cleanable** (picked by "clean all"), **Review** (hand-pick only), **Protected** (never, even with force). One force per row covers all its reasons; confirm box lists them. Terms in `/GLOSSARY.md`.

Protected: main worktree, default branch, branch checked out in main worktree, protected names (default `main`, `master`, `develop`, `release/*`, `hotfix/*`; configurable).

| Status (worst first) | Bucket | Force? | Rule |
|---|---|---|---|
| Protected | Protected | — | see above |
| Locked 🔒 | Review | yes | `git worktree lock` (Claude locks live agents) |
| In use | Review | yes | process cwd inside worktree |
| Dirty | Review | yes | uncommitted or untracked files (ignored don't count) |
| Unpushed / Changed after merge | Review | yes | commits on no remote and not in default; or local tip ≠ merged PR head (show count) |
| Local only | Review | yes | no PR, no upstream, unique commits |
| Detached orphan | Review | yes | detached HEAD not in default nor any remote |
| Closed unmerged ⊘ | Review | no | PR closed without merge; show canceled-PR indicator |
| Open PR | Review | no | any open PR, even if commits already in default |
| Upstream gone | Review | no | upstream deleted, no PR, git can't prove merged |
| Empty | Review | no | zero unique commits |
| PR unknown | Review | no | offline / no `gh` auth and git can't prove merged |
| Merged / In default | Cleanable | — | PR merged, or all commits in default (git check works offline) |
| Prunable | Cleanable | — | worktree folder gone → `git worktree prune`; branch judged separately |

No-remote repos: default = `main`, `master`, else the branch in the main worktree; same git check.
Detached HEAD in default or on a remote → Cleanable.
