---
title: Edge cases for what's cleanable and protected
labels: [wayfinder:grilling]
status: open
assignee:
blocked_by: [003]
parent: map
---

## Question

Pin the exact rules: never touch main worktree, default branch, currently checked-out branch, protected names (develop/release/*?); PR closed-unmerged — cleanable or just flagged; open PR but branch in main; branches with no upstream and no PR; detached-HEAD worktrees; worktrees whose folder is gone (prunable); locked worktrees. Output: decision table → status label shown in UI.
