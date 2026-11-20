---
title: How to get PR state and detect merged branches
labels: [wayfinder:research]
status: closed
assignee:
blocked_by: []
parent: map
---

## Question

How to fetch PR state (open/merged/closed) for many branches across many repos with `gh` cheaply (GraphQL batching, rate limits, fork/head-repo edge cases), and how to detect 'all commits already in default branch' in git including squash/rebase merges (patch-id, `git cherry`, tree compare)? Also: reliable default-branch detection.

## Resolution

Findings: branch `research/pr-and-merge-detection` (37c8c87), `research/pr-and-merge-detection.md`.

PR state: one GraphQL call per ≤100 branches (aliases + `pullRequests(headRefName:)`), ~1 point/100; ~480 hits RESOURCE_LIMITS_EXCEEDED. Filter by `headRepositoryOwner`; prefer open then newest; local tip ≠ PR `headRefOid` after merge ⇒ not cleanable. Use go-gh `DoWithContext` (typed, cancellable, partial data); handle no-auth/offline/partial errors. Merged-without-GitHub: ahead-count → `git cherry` → squash patch-id (`-U0`, cached per repo) — 60/60 detected, 0 FP; `branch --merged` useless; no `merge-tree`. Default branch: `origin/HEAD`, overridden by GraphQL `defaultBranchRef`, offline `ls-remote --symref`; never mutate. Zero-unique-commit branch = "no unique commits", not "merged". Untested: SSO orgs.
