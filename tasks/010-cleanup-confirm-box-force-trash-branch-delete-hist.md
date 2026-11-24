---
title: "Cleanup: confirm box, force, Trash, branch delete, history log"
id: "010"
status: completed
priority: critical
effort: large
type: feature
dependencies: ["007", "009"]
tags: ["hitl"]
created_at: "2026-11-20"
completed_at: 2026-11-24
---

# Cleanup: confirm box, force, Trash, branch delete, history log

## Objective

`x` opens a confirm box for marked rows; on confirm each row is cleaned: open-files check, hidden ref, worktree folder → Trash via NSFileManager (purego), prune, branch delete, history line. Destructive — needs human review. Spec: `docs/spec-v1.md` §8, §9 (log format), §7 (confirm box).

## Tasks

- [x] Confirm box: lists rows, Trash size, branch count; skips Review-needing-force unless `f`; always skips Protected
- [x] Write `refs/arborist/trash/<branch>`
- [x] NSFileManager `trashItemAtURL:resultingItemURL:` via purego; log returned path; `~/.Trash` rename fallback
- [x] Forced locked → `git worktree unlock` first
- [x] `git worktree prune`, `git branch -D`
- [x] Append `history.jsonl` line (all §9 fields)
- [x] Optimistic: rows vanish, ✓/✗ per row; re-check affected repos only

## Acceptance Criteria

- Folder lands in Trash, branch gone, hidden ref exists, log line correct
- Dirty row refused without force
- Protected row impossible to clean
- Human reviewed on a throwaway repo before merge
