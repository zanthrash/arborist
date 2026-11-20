---
title: How to tell a worktree is in use
labels: [wayfinder:research]
status: open
assignee:
blocked_by: []
parent: map
---

## Question

On macOS, how can a Go program cheaply tell whether any process has its cwd or open files inside a given folder (lsof cost, libproc/proc_pidinfo, sysctl), and are there tool-specific signals (lock files, tmux/terminal panes, agent session files)? Recommend an approach with cost per worktree.
