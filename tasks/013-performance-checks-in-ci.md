---
title: "Performance checks in CI"
id: "013"
status: pending
priority: medium
effort: medium
type: chore
dependencies: ["003"]
tags: ["afk"]
created_at: "2026-11-20"
---

# Performance checks in CI

## Description

Add CI tests for the hard limits: cached open → first paint ≤ 150 ms, key response ≤ 50 ms. Spec: `docs/spec-v1.md` §12.

## Tasks

- [ ] Synthetic cache with ~500 repos
- [ ] Measure first paint from cache
- [ ] Measure key handling time
- [ ] GitHub Actions on macOS runner

## Acceptance Criteria

- CI fails when either limit is broken
