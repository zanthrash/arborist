---
title: "Cache, background refresh and r rescan"
id: "003"
status: pending
priority: high
effort: medium
type: feature
dependencies: ["002"]
tags: ["afk"]
created_at: "2026-11-20"
---

# Cache, background refresh and r rescan

## Objective

Paint instantly from a JSON cache, then refresh only changed repos and run a full walk in the background every launch; `r` rescans. Spec: `docs/spec-v1.md` §2, §12.

## Tasks

- [ ] JSON cache in `~/Library/Caches/arborist/`
- [ ] Stat ~6 git files per repo → re-read changed only
- [ ] Background full walk every launch
- [ ] `r` key = manual rescan
- [ ] Rows update in place, cursor never jumps

## Acceptance Criteria

- Second launch paints before any scanning
- Changed repo updates; unchanged untouched
- New repo appears after `r`
