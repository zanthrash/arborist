---
title: Performance budget
labels: [wayfinder:grilling]
status: open
assignee: zanthrash
blocked_by: []
parent: map
---

## Question

Set targets the build must hit: cached open to first paint, first-ever scan (fast pass vs full walk), PR-state fetch, refresh after cleanup, memory. Research numbers: fast pass 0.35 s, full walk ~3 s, cached refresh 0.8 s, libproc 2 ms. Which are hard limits vs goals, and what shows while slow work runs?
