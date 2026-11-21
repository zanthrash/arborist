---
title: "Performance checks in CI"
id: "013"
status: completed
priority: medium
effort: medium
type: chore
dependencies: ["003"]
tags: ["afk"]
created_at: "2026-11-20"
completed_at: 2026-11-20
---

# Performance checks in CI

## Description

Add CI tests for the hard limits: cached open → first paint ≤ 150 ms, key response ≤ 50 ms. Spec: `docs/spec-v1.md` §12.

## Tasks

- [x] Synthetic cache with ~500 repos
- [x] Measure first paint from cache
- [x] Measure key handling time
- [x] GitHub Actions on macOS runner

## Acceptance Criteria

- CI fails when either limit is broken
