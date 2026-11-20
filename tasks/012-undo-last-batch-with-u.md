---
title: "Undo last batch with U"
id: "012"
status: pending
priority: high
effort: large
type: feature
dependencies: ["010"]
tags: ["hitl"]
created_at: "2026-11-20"
---

# Undo last batch with U

## Objective

`U` restores the newest not-yet-undone batch (then older ones), within 30 days, all-or-nothing per item, never overwriting. Pre-check confirm shows what comes back and what can't. Spec: `docs/spec-v1.md` §9.

## Tasks

- [ ] Read history log, find newest not-undone batch
- [ ] Pre-check per item: Trash path exists, name/path free, online if remote push needed
- [ ] Confirm box: will restore / can't + why / will push
- [ ] Restore: branch from hidden ref → `os.Rename` back → `git worktree repair` → push if needed → drop hidden ref; re-check before rename
- [ ] Mark lines undone; rows tagged `restored`
- [ ] Prune refs + log lines > 30 days on launch

## Acceptance Criteria

- Clean then `U` puts folder + branch back exactly
- Emptied Trash → item skipped with reason, others restore
- Taken branch name → skipped, nothing overwritten
- Human reviewed before merge
