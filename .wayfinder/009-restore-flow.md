---
title: How to undo a cleanup
labels: [wayfinder:grilling]
status: closed
assignee: zanthrash
blocked_by: []
parent: map
---

## Question

Is there an in-app undo of the last cleanup (restore folder from Trash + recreate branch from logged SHA + `git worktree repair`), or only the SHA log plus a printed restore command? Where the log lives, its format, retention, and what happens if Trash was emptied.

## Resolution

- **`U` undoes the newest not-yet-undone Batch**; press again to step further back, within 30 days, confirm each time; works across restarts. No redo, no history screen in v1 (older batches: restore command per item in the log).
- **Pre-check confirm**: before acting, undo box shows what will come back, what can't and why, and which branches get pushed to origin.
- **All-or-nothing per item** (user's rule: partial restores mislead). Can't restore fully → nothing of that item is recreated; reason shown. Cases: Trash emptied → "can't restore: folder no longer in Trash"; remote was deleted + offline → "can't restore: offline, remote branch needs pushing back" (retry later); branch name or path now taken → skip, never overwrite.
- **Per item, not per batch**: other items in the batch still restore.
- Restored rows tagged "restored" until next scan; history lines marked undone, not deleted.
- **Log**: `~/Library/Application Support/arborist/history.jsonl`, one line per item: time, batch id, repo, branch, SHA, worktree path, Trash path, forced, remote deleted, restore command.
- **Commit safety**: before branch delete, write hidden `refs/arborist/trash/<branch>` so gc keeps commits. Refs + log lines pruned after 30 days (undo guaranteed for 30 days).
- **Remote push-back awareness**: (1) cleanup confirm adds "Remote branches will be deleted too — undo will push them back" when `delete_remote` on; (2) undo confirm lists pushes; (3) README next to `delete_remote`.
