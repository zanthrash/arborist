---
title: Performance budget
labels: [wayfinder:grilling]
status: closed
assignee: zanthrash
blocked_by: []
parent: map
---

## Question

Set targets the build must hit: cached open to first paint, first-ever scan (fast pass vs full walk), PR-state fetch, refresh after cleanup, memory. Research numbers: fast pass 0.35 s, full walk ~3 s, cached refresh 0.8 s, libproc 2 ms. Which are hard limits vs goals, and what shows while slow work runs?

## Resolution

Hard limits (CI-tested):
- Cached open → first paint ≤ 150 ms, before any scanning.
- Key response ≤ 50 ms always; all git/gh/fs work off the UI loop.

Goals:
- First-ever run: first rows ≤ 1 s (fast pass), full walk ≤ 5 s; header shows "scanning… N repos", rows stream in.
- Background refresh from cache ≤ 1.5 s; rows update in place, per-row spinner, cursor never jumps.
- PR state for all repos ≤ 3 s; PR column spinner until then. Offline → column shows `offline`. Online but no `gh` login → `no auth` + header hint "run `gh auth login` to see PRs". Rest of app unaffected either way.
- Memory < 150 MB RSS at ~500 repos; concurrent git subprocesses ≤ NumCPU.

Rule: after cleanup, rows vanish immediately (optimistic), each shows ✓/✗ when done; only affected repos re-checked.
