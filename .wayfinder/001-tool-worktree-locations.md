---
title: Where AI tools put worktrees
labels: [wayfinder:research]
status: closed
assignee:
blocked_by: []
parent: map
---

## Question

Where does each AI/worktree tool (supacode, cmux, wt, tuios, codex, cursor, Claude Code, conductor, others common in 2026) create worktrees, and what path pattern identifies the creator? Check docs/source and this machine's home dir. Output: table tool → path pattern → confidence.

## Resolution

Findings: branch `research/tool-worktree-locations` (a0f0235), `research/tool-worktree-locations.md`.

Creator tag = ordered, user-overridable path rules. Marked paths: Claude Code `<repo>/.claude/worktrees/*`, Supacode `~/.supacode/repos/<repo>/*`, Codex `~/.codex/worktrees/<id>/<repo>`, Cursor `~/.cursor/worktrees/<repo>/*`, Conductor `~/conductor/workspaces/<repo>/*`, Superset `~/.superset/worktrees/*`, Windsurf `~/.windsurf/worktrees/*`, TUIOS `~/Library/Application Support/tuios/worktrees/<repo>/*` (inside ~/Library!). Unmarked siblings (worktrunk `wt`, cmux chief dispatch, emdash, manual) → heuristic/config. This machine: 37 on disk + 26 more only visible via git metadata (13 missing → prunable, 12 in /private/tmp scratchpads). ⇒ Discover worktrees from repos' `.git/worktrees/*/gitdir`, not just the home walk. Claude locks running agent worktrees.
