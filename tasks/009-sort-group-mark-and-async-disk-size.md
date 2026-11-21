---
title: "Sort, group, mark and async disk size"
id: "009"
status: completed
priority: medium
effort: medium
type: feature
dependencies: ["005"]
tags: ["afk"]
created_at: "2026-11-20"
completed_at: 2026-11-20
---

# Sort, group, mark and async disk size

## Objective

Add the triage keys: `s` sort, `g` group, `space` mark (group = its ready rows), `a` mark all Ready to clean, `u` unmark; disk size computed in background with header reclaimable total. Spec: `docs/spec-v1.md` §7.

## Tasks

- [x] `s` cycles age/repo/status/size/tool
- [x] `g` cycles repo/status/tool/none
- [x] `space`, `a`, `u` marking rules (never marks Protected; `a` only Cleanable)
- [x] Async disk size with spinner; header reclaimable size

## Acceptance Criteria

- Keys respond ≤ 50 ms with 500 repos
- `a` never marks Review or Protected
