---
title: "delete_remote option"
id: "011"
status: completed
priority: low
effort: small
type: feature
dependencies: ["008", "010"]
tags: ["afk"]
created_at: "2026-11-20"
completed_at: 2026-11-30
---

# delete_remote option

## Objective

When config `delete_remote = true`, cleanup also deletes the origin branch, and the confirm box warns that undo will push it back. Spec: `docs/spec-v1.md` §8, §9, §10.

## Tasks

- [x] `git push origin --delete <branch>` after local delete
- [x] Confirm box warning line
- [x] Log `remote deleted`

## Acceptance Criteria

- Off by default
- On: remote branch removed, log records it
