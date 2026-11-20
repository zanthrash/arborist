---
title: "PR state via GitHub GraphQL"
id: "006"
status: pending
priority: high
effort: medium
type: feature
dependencies: ["005"]
tags: ["afk"]
created_at: "2026-11-20"
---

# PR state via GitHub GraphQL

## Objective

Batch-fetch PR state for all branches with go-gh and fold it into statuses (Merged, Open PR, Closed unmerged, Changed after merge, PR unknown). Offline / no-auth must not break anything. Spec: `docs/spec-v1.md` §4, §7, §12.

## Tasks

- [ ] go-gh `DoWithContext`, ≤100 aliased `pullRequests(headRefName:)` per query
- [ ] Filter `headRepositoryOwner`; open first else newest
- [ ] Tip ≠ `headRefOid` on merged PR → Changed after merge
- [ ] `defaultBranchRef` overrides default branch
- [ ] PR column spinner; `offline` / `no auth` + header hint
- [ ] Partial results + cancellation

## Acceptance Criteria

- All PRs load ≤ 3 s on this machine
- Unplugged network → `offline`, rest works
- Logged out of gh → `no auth` + hint
