---
title: "Git status fields per row"
id: "004"
status: completed
priority: high
effort: medium
type: feature
dependencies: ["002"]
tags: ["afk"]
created_at: "2026-11-20"
completed_at: 2026-11-20
---

# Git status fields per row

## Objective

Fill row metadata from git: dirty count, unpushed count, ahead/behind default, last commit + last touched age, locked, prunable. Git subprocesses capped at NumCPU. Spec: `docs/spec-v1.md` §1, §12.

## Tasks

- [x] Bounded git job pool (≤ NumCPU)
- [x] Dirty via `status --porcelain` (ignored don't count)
- [x] Unpushed, ahead/behind
- [x] Age: last commit, folder mtime
- [x] Locked / prunable from worktree metadata
- [x] Show in items + details panes

## Acceptance Criteria

- Fields match git on fixture repos
- UI stays responsive while jobs run
