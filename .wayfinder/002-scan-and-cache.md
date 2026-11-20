---
title: How to scan home fast and cache it
labels: [wayfinder:research]
status: open
assignee:
blocked_by: []
parent: map
---

## Question

What's the fastest reliable way in Go to discover all repos and worktrees under $HOME on macOS (`.git` files vs dirs, `.git/worktrees/*/gitdir`, skip list, symlinks, permission-denied dirs), and how should results be cached and invalidated (mtime checks, git's own worktree list)? Include rough timings on this machine.
