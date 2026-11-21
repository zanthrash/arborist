---
title: "Cache, background refresh and r rescan"
id: "003"
status: completed
priority: high
effort: medium
type: feature
dependencies: ["002"]
tags: ["afk"]
created_at: "2026-11-20"
completed_at: 2026-11-20
---

# Cache, background refresh and r rescan

## Objective

Paint instantly from a JSON cache, then refresh only changed repos and run a full walk in the background every launch; `r` rescans. Spec: `docs/spec-v1.md` §2, §12.

## Tasks

- [x] JSON cache in `~/Library/Caches/arborist/`
- [x] Stat ~6 git files per repo → re-read changed only
- [x] Background full walk every launch
- [x] `r` key = manual rescan
- [x] Rows update in place, cursor never jumps

## Acceptance Criteria

- Second launch paints before any scanning
- Changed repo updates; unchanged untouched
- New repo appears after `r`
