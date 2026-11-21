---
title: "In-use detection and Claude session labels"
id: "007"
status: completed
priority: high
effort: medium
type: feature
dependencies: ["005"]
tags: ["afk"]
created_at: "2026-11-20"
completed_at: 2026-11-20
---

# In-use detection and Claude session labels

## Objective

Mark rows In use when any process cwd is inside the worktree, using one libproc snapshot via purego; add Claude busy/idle labels. Verify the purego struct size first (open risk). Spec: `docs/spec-v1.md` §6, §14.

## Tasks

- [x] Spike: `proc_pidinfo(PROC_PIDVNODEPATHINFO)` struct size via purego
- [x] Snapshot all cwds (~2 ms), longest-prefix match, resolve symlinks, skip self
- [x] Fallback `lsof -d cwd`
- [x] On-demand open-files check helper for cleanup
- [x] `~/.claude/sessions/<pid>.json` busy/idle (validate pid + start time)

## Acceptance Criteria

- Shell `cd`'d into a worktree → In use
- Snapshot ≤ 10 ms
- No CGO
