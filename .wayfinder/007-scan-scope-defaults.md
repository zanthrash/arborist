---
title: What gets scanned and shown by default
labels: [wayfinder:grilling]
status: closed
assignee: zthrash_rba
blocked_by: []
parent: map
---

## Question

Pin defaults and the config surface: default scan roots (home minus Library, plus TUIOS's Library path?), opt-in roots (iCloud, /private/tmp scratchpads), whether to hide tool-managed clones (nvim plugins, Cursor/Claude-managed checkouts) and submodules, how new repos get found (manual rescan only vs daily background walk), and whether a config file exists at all (extra roots, ignore list, creator-tag path rules, protected branch names). See resolutions of "How to scan home fast and cache it" and "Where AI tools put worktrees".

## Resolution

- Roots: `~` (skip `~/Library`) + TUIOS `~/Library/Application Support/tuios/worktrees`. Worktrees elsewhere (e.g. `/private/tmp`) found via repos' git metadata, tagged "temp".
- iCloud: off, opt-in via config `roots`.
- Tool-managed clones (nvim plugins, Go mod cache, cargo registry, Homebrew taps, editor extensions): in default skip list; config can re-include.
- Submodules: hidden.
- Discovery: show cache instantly, background full walk every launch (~3 s), `r` = manual rescan. No daily/background job.
- Config: optional `~/.config/<app>/config.toml`, all keys defaulted: `roots`, `ignore` (path globs), `protected_branches`, `creator_rules` (path → tool, before built-ins), `delete_remote` (false). No in-app settings screen. **Must be fully documented in the README.**
- UI bucket names: Ready to clean (Cleanable) / Needs a look (Review) / Protected. Prototype's "Active" bucket dropped; locked/in-use are Review badges.
