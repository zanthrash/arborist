---
title: arborist — worktree & branch cleanup TUI
labels: [wayfinder:map]
status: open
---

## Destination

A v1 spec for a well-designed, intuitive terminal app (Go + Bubble Tea, macOS) that scans home for git worktrees/branches, shows their metadata, sorts/groups them, and cleans them up safely — ready to split into build tasks.

## Notes

- Domain: git worktrees/branches, GitHub via `gh`. Terms in `/GLOSSARY.md`.
- Skills: grilling + domain-modeling for HITL; research for AFK; prototype for UI.
- Settled at charting:
  - Form: TUI, lazygit-style; must be intuitive and polished.
  - Stack: Go + Bubble Tea.
  - Cleanable = PR merged OR all commits in default branch (closed-unmerged is Review; see edge-case ticket).
  - Scope: all local branches in every discovered repo, not just worktree ones.
  - Forge: GitHub only via `gh`.
  - Cleanup: worktree folder → macOS Trash, `git worktree prune`, delete local branch; remote delete opt-in (off). Dirty refuses unless forced. Log deleted branch tip SHAs for restore.
  - Scan: walk home skipping heavy dirs, cache results, manual rescan.
  - Tag each worktree with creator tool (from path).
  - Warn when a worktree is in use by a process.
  - Metadata: age (last commit + last touched), dirty/unpushed counts, ahead/behind default, PR state, disk size (async), creator tool, repo.
  - Bulk: mark many / "all cleanable", preview, confirm.

## Decisions so far

- [Where AI tools put worktrees](001-tool-worktree-locations.md): most tools use a tool-named path → ordered overridable rules; sibling-style tools (wt, cmux, manual) need heuristics; TUIOS lives in ~/Library; find worktrees via repo git metadata, not just the walk.
- [How to scan home fast and cache it](002-scan-and-cache.md): fastwalk + skip list (~3 s full, 0.35 s fast pass first); git worktree metadata is source of truth; JSON cache in ~/Library/Caches, stat-based refresh (~0.8 s).
- [How to get PR state and detect merged branches](003-pr-and-merge-detection.md): batched GraphQL via go-gh (≤100/call); owner filter + tip-vs-headRefOid check; git cherry + squash patch-id for offline merge detection; origin/HEAD for default branch.
- [How to tell a worktree is in use](004-in-use-detection.md): one libproc cwd snapshot (~2 ms) + prefix match; lsof fallback; Claude session files for labels; git lock is its own badge.
- [What the TUI looks and feels like](005-tui-layout-prototype.md): lazygit-style three panes (groups | items | details); shared keys s/g/a/x + confirm box with skip/force.
- [Edge cases for what's cleanable and protected](006-cleanable-edge-cases.md): row = branch+worktree, worst status wins; 14 statuses in Cleanable / Review / Protected buckets; "clean all" only takes Cleanable; one force per row, never on Protected.
- [What gets scanned and shown by default](007-scan-scope-defaults.md): home + TUIOS path, git metadata finds the rest; skip tool clones & submodules; walk every launch + `r`; optional TOML config (5 keys, README-documented); UI buckets Ready to clean / Needs a look / Protected.
- [Performance budget](008-performance-budget.md): hard — cached open ≤150 ms, keys ≤50 ms; goals — first rows 1 s / full 5 s, refresh 1.5 s, PRs 3 s (`offline` / `no auth` states), <150 MB, git jobs ≤ cores.
- [How to undo a cleanup](009-restore-flow.md): `U` steps back one batch at a time (30 days), pre-checked confirm; each item restores fully or not at all, never overwrites; hidden refs keep commits; jsonl history log.
- [Can the app move folders to the Trash and back without special permissions](012-trash-access.md): yes — NSFileManager via purego (log returned path), os.Rename back; no FDA/prompt; brew tap + `go install` need no notarization.
- [App name and how it's installed](010-install-and-name.md): **arborist** / `arb`; repo zanthrash/arborist (personal); GoReleaser → brew tap zanthrash/homebrew-tap + `go install`; no notarization v1.
- [Assemble the v1 spec](011-assemble-spec.md): done → `docs/spec-v1.md`, 15 sections + 14 build slices; way to destination clear.

## Not yet specified

- (none — map complete)

## Out of scope

- Creating worktrees; GitLab/Bitbucket; Windows/Linux; scheduled/automatic cleanup.
