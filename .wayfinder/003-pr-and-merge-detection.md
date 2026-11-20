---
title: How to get PR state and detect merged branches
labels: [wayfinder:research]
status: open
assignee:
blocked_by: []
parent: map
---

## Question

How to fetch PR state (open/merged/closed) for many branches across many repos with `gh` cheaply (GraphQL batching, rate limits, fork/head-repo edge cases), and how to detect 'all commits already in default branch' in git including squash/rebase merges (patch-id, `git cherry`, tree compare)? Also: reliable default-branch detection.
