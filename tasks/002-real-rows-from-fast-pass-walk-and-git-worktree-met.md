---
title: "Real rows from fast-pass walk and git worktree metadata"
id: "002"
status: pending
priority: high
effort: large
type: feature
dependencies: ["001"]
tags: ["afk"]
created_at: "2026-11-20"
---

# Real rows from fast-pass walk and git worktree metadata

## Objective

Replace fake rows with real ones: fastwalk over roots finds repos, each repo's `.git/worktrees/*/gitdir` + local branches give one row per branch (+ worktree). Spec: `docs/spec-v1.md` §1, §2.

## Tasks

- [ ] fastwalk fast pass over `~` (skip `~/Library`) + TUIOS dir; stop at `.git` dir
- [ ] Skip list: network mounts (Getfsstat), `~/.local/state`, tool-managed clones, per-dir cap; count EPERM
- [ ] `.git` file → worktree vs submodule (hide submodules)
- [ ] Read worktrees from repo git metadata (finds /private/tmp → `temp`, missing → prunable)
- [ ] One row per local branch; detached-HEAD worktrees get own row
- [ ] Stream rows into the TUI; header `scanning… N repos`

## Acceptance Criteria

- Real repos/branches/worktrees on this machine show within ~1 s
- Worktrees outside roots appear
- Unit tests on a temp-dir fixture repo with linked worktrees
