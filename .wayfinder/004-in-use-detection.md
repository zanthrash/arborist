---
title: How to tell a worktree is in use
labels: [wayfinder:research]
status: closed
assignee:
blocked_by: []
parent: map
---

## Question

On macOS, how can a Go program cheaply tell whether any process has its cwd or open files inside a given folder (lsof cost, libproc/proc_pidinfo, sysctl), and are there tool-specific signals (lock files, tmux/terminal panes, agent session files)? Recommend an approach with cost per worktree.

## Resolution

Findings: branch `research/in-use-detection` (fd23e9e), `research/in-use-detection.md`.

One snapshot of all process cwds via libproc (`proc_listallpids` + `proc_pidinfo(PROC_PIDVNODEPATHINFO)`, purego, ~2 ms) then longest-prefix match (`wt+"/"`, symlinks resolved, skip self). `lsof -d cwd` (~0.3 s) as fallback; full open-files scan only on demand before delete; never `lsof +D`. Claude Code `~/.claude/sessions/<pid>.json` adds busy/idle label (validate pid+procStart). Git `locked` = separate badge, refuses cleanup unless forced. Unverified: purego struct size.
