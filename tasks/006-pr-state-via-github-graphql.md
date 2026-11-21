---
title: "PR state via GitHub GraphQL"
id: "006"
status: completed
priority: high
effort: medium
type: feature
dependencies: ["005"]
tags: ["afk"]
created_at: "2026-11-20"
completed_at: 2026-11-20
---

# PR state via GitHub GraphQL

## Objective

Batch-fetch PR state for all branches with go-gh and fold it into statuses (Merged, Open PR, Closed unmerged, Changed after merge, PR unknown). Offline / no-auth must not break anything. Spec: `docs/spec-v1.md` §4, §7, §12.

## Tasks

- [x] go-gh `DoWithContext`, ≤100 aliased `pullRequests(headRefName:)` per query
- [x] Filter `headRepositoryOwner`; open first else newest
- [x] Tip ≠ `headRefOid` on merged PR → Changed after merge
- [x] `defaultBranchRef` overrides default branch
- [x] PR column spinner; `offline` / `no auth` + header hint
- [x] Partial results + cancellation

## Acceptance Criteria

- All PRs load ≤ 3 s on this machine
- Unplugged network → `offline`, rest works
- Logged out of gh → `no auth` + hint
