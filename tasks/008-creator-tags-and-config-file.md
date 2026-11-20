---
title: "Creator tags and config file"
id: "008"
status: pending
priority: medium
effort: medium
type: feature
dependencies: ["005"]
tags: ["afk"]
created_at: "2026-11-20"
---

# Creator tags and config file

## Objective

Tag each worktree with its creator tool via ordered path rules, and load the optional `~/.config/arborist/config.toml` (all keys defaulted). Spec: `docs/spec-v1.md` §3, §10.

## Tasks

- [ ] Built-in creator rules table + `temp` + `unknown`
- [ ] TOML config: `roots`, `ignore`, `protected_branches`, `creator_rules`, `delete_remote`
- [ ] User creator rules run before built-ins
- [ ] Bad config → clear error, not crash

## Acceptance Criteria

- Worktrees on this machine get correct tags
- App runs with no config file
- Each key changes behaviour in a test
