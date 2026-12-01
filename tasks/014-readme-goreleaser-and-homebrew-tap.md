---
title: "README, GoReleaser and Homebrew tap"
id: "014"
status: completed
priority: medium
effort: medium
type: chore
dependencies: ["011", "012"]
tags: ["hitl"]
created_at: "2026-11-20"
completed_at: 2026-12-01
---

# README, GoReleaser and Homebrew tap

## Description

Write the README (every config key documented) and ship via GoReleaser to `zanthrash/homebrew-tap` plus `go install`. Publishing is outward-facing — human does the release. Spec: `docs/spec-v1.md` §11, §13.

## Tasks

- [x] README per §11 outline
- [x] `.goreleaser.yaml` (darwin amd64/arm64, CGO off)
- [x] Tap formula to `zanthrash/homebrew-tap`
- [x] Verify `brew install zanthrash/tap/arborist` and `go install` both run

## Acceptance Criteria

- README covers every config key + undo + gh auth
- Fresh brew install runs `arb` with no Gatekeeper block
