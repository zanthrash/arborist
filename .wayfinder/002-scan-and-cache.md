---
title: How to scan home fast and cache it
labels: [wayfinder:research]
status: closed
assignee:
blocked_by: []
parent: map
---

## Question

What's the fastest reliable way in Go to discover all repos and worktrees under $HOME on macOS (`.git` files vs dirs, `.git/worktrees/*/gitdir`, skip list, symlinks, permission-denied dirs), and how should results be cached and invalidated (mtime checks, git's own worktree list)? Include rough timings on this machine.

## Resolution

Findings: branch `research/scan-and-cache` (fb2ee38), `research/scan-and-cache.md`.

Walker: `charlievieth/fastwalk` + skip list, ~2.8 s warm for all of home (WalkDir 9 s, find 30 s). Fast pass not descending into repo trees: 0.35 s, 336/341 repos → show first, full walk fills in. `.git` dir = repo (stop); `.git` file → `/worktrees/` = linked worktree, `/modules/` = submodule. Git `.git/worktrees/*/gitdir` is source of truth (catches /private/tmp, missing, locked). Skip network mounts (Getfsstat — ~/OrbStack is NFS), `~/.local/state`, cap entries per dir; skip `Library` by default, count EPERM; iCloud opt-in. Cache: JSON in `~/Library/Caches/<app>/`, show instantly, stat ~6 git files/repo (44 ms) → refresh changed only (0.8 s all). New repos need rescan/daily walk; FSEvents v2.
