---
title: "Default branch, offline merge check, statuses and buckets"
id: "005"
status: pending
priority: critical
effort: large
type: feature
dependencies: ["004"]
tags: ["afk"]
created_at: "2026-11-20"
---

# Default branch, offline merge check, statuses and buckets

## Objective

Work out each repo's default branch and whether each branch is already in it (incl. squash merges, offline), then assign every row its status, bucket and full Why list per the statuses table. This is the safety core. Spec: `docs/spec-v1.md` §4, §5.

## Tasks

- [ ] Default branch: `origin/HEAD` → `ls-remote --symref`; no-remote fallback main/master/main-worktree branch; never write origin/HEAD
- [ ] Merge check: ahead count → `git cherry` → squash patch-id (`-U0`, cached per repo)
- [ ] Empty = zero unique commits (not Merged)
- [ ] Protected rules incl. default protected names
- [ ] Status table (worst wins) + bucket + force flag
- [ ] Details pane Why list shows every reason
- [ ] Groups pane shows Ready to clean / Needs a look / Protected

## Acceptance Criteria

- Table-driven tests: one fixture per status in §5
- Squash-merged and rebase-merged branches detected; 0 false Cleanable
- Protected rows can never be marked cleanable
