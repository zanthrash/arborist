---
title: "arb skeleton: three-pane TUI with fake rows"
id: "001"
status: completed
priority: high
effort: medium
type: feature
dependencies: []
tags: ["afk"]
created_at: "2026-11-20"
completed_at: 2026-11-20
---

# arb skeleton: three-pane TUI with fake rows

## Objective

Stand up the Go module and `arb` binary with a Bubble Tea three-pane layout (groups | items | details) on fake data, so every later slice has a screen to land in. Spec: `docs/spec-v1.md` §7, §13; reference prototype branch `prototype/tui-layout` variant A.

## Tasks

- [x] `go mod init github.com/zanthrash/arborist`, `cmd/arb/main.go`
- [x] Three panes + header with totals placeholder
- [x] Keys `j/k`, `tab/h/l`, `q`
- [x] Row model (§1) with fake rows
- [x] All work off the update loop from day one (tea.Cmd)

## Acceptance Criteria

- `go run ./cmd/arb` shows three panes with fake rows
- `j/k/tab/h/l/q` work
- `go test ./...` passes
