---
title: Assemble the v1 spec
labels: [wayfinder:task]
status: closed
assignee: zthrash_rba
blocked_by: [008, 009, 010, 012]
parent: map
---

## Question

Merge every resolution on the map into one v1 spec doc ready to split into build tasks: statuses table, scan/cache, PR/merge detection, in-use, TUI layout and keys, cleanup steps, config + README docs outline, performance budget, restore, install.

## Resolution

Spec written: [`docs/spec-v1.md`](../docs/spec-v1.md). 15 sections: data model, scan/cache, creator tags, PR/merge detection, statuses table, in-use, TUI + keys, cleanup steps, undo, config, README outline, perf budget, install, open risks, 14 suggested build slices.

Filled gaps (not decided on any ticket, flagged for review): `q` quits; `r` rescan listed in keys; temp creator tag rule; forced locked worktree → `git worktree unlock` first; undo runs `git worktree repair` after moving folder back; hidden refs/log pruned on launch; build-slice order.
