---
title: What the TUI looks and feels like
labels: [wayfinder:prototype]
status: closed
assignee: zanthrash
blocked_by: []
parent: map
---

## Question

What layout and key flow make this intuitive: list vs table vs tree, how grouping shows (collapsible headers?), sort/group switching keys, detail pane contents, status badges/colours, marking + preview + confirm flow, progress for async metadata. Build a rough Bubble Tea prototype with fake data to react to.

## Resolution

Prototype: branch `prototype/tui-layout` (c2f822e), `go run ./prototype/tui` — 3 variants (A three panes, B grouped table, C triage cards), fake data.

**Verdict: A · Three panes (lazygit-style)** — groups | items in group | details. `tab`/`h`/`l` switch pane, `j`/`k` move, `space` marks (on a group: marks its ready items).

Carried along in all variants, not objected to (treat as default, revisit if it grates): `s` cycle sort (age/repo/status/size/tool), `g` cycle group (repo/status/tool/none), `a` mark all ready, `u` unmark, `x` confirm box (lists items, skips "needs a look" unless `f` force, shows Trash size + branch count), status buckets Ready to clean / Needs a look / Active / Protected with plain-language "Why" list in details, async disk-size spinner, header with totals + reclaimable size.
