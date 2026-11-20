---
title: App name and how it's installed
labels: [wayfinder:grilling]
status: closed
assignee: zanthrash
blocked_by: []
parent: map
---

## Question

Pick the binary/app name (it sets `~/.config/<app>` and `~/Library/Caches/<app>` paths) and the install path: brew tap, `go install`, GitHub release binaries, signing/notarization needs (libproc via purego, Trash access).

## Resolution

- **Name: arborist**, command **`arb`** (free as a command here and as a brew formula; "tombraider" dropped — trademark risk if shared). Brainstorm considered: deadwood/dw, lop, shears, groundskeeper/gk, mulch, pollard.
- Paths: `~/.config/arborist/config.toml`, `~/Library/Caches/arborist/`, `~/Library/Application Support/arborist/history.jsonl`, `refs/arborist/trash/<branch>`.
- Repo: `zanthrash/arborist` on personal GitHub (accessed via the `gitzan` alias).
- Install: GoReleaser → personal tap `zanthrash/homebrew-tap` (`brew install zanthrash/tap/arborist`); `go install` also supported. No notarization in v1, no browser-download release binaries (Gatekeeper kills quarantined unsigned binaries — see "Can the app move folders to the Trash and back without special permissions").
- Audience: user first, others via the tap later.
- Local working folder renamed `~/work/tombraider` → `~/work/arborist`.
