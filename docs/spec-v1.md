# arborist v1 spec

Terminal app (`arb`) that finds every git worktree and local branch under home, shows what each one is, and cleans up the safe ones, with undo. Go + Bubble Tea, macOS only.

Terms: [`/GLOSSARY.md`](../GLOSSARY.md). Source decisions: [`.wayfinder/map.md`](../.wayfinder/map.md). Research details live on the `research/*` branches named per section.

**Out of scope for v1:** creating worktrees, GitLab/Bitbucket, Windows/Linux, scheduled/automatic cleanup, in-app settings screen, redo/history screen, notarized release binaries.

---

## 1. Data model

- **Repo** — a folder with a `.git` directory. Has a default branch and an optional GitHub remote.
- **Row** — one local branch plus its worktree, if any. Every local branch in every discovered repo gets a row, worktree or not. A worktree with a detached HEAD is its own row.
- **Status** — the worst status of the branch and the worktree (table in §5). The details pane lists **every** reason, not just the worst.
- **Bucket** — each status maps to one: Cleanable (shown "Ready to clean"), Review ("Needs a look"), Protected.

Per-row metadata:

| Field | Source |
|---|---|
| Repo | repo path / remote name |
| Branch, worktree path | git |
| Creator tool | path rules (§3) |
| Age: last commit, last touched | `git log -1`; worktree folder mtime |
| Dirty count | `git status --porcelain` (ignored files don't count) |
| Unpushed count | commits on no remote and not in default |
| Ahead/behind default | `git rev-list --left-right --count` |
| PR state | GitHub GraphQL (§4) |
| Disk size | async walk of the worktree folder |
| Badges | locked 🔒, in use (+ Claude busy/idle), temp, restored |

## 2. Scan and cache

Research: `research/scan-and-cache`, `research/tool-worktree-locations`.

**Roots:** `~` (skipping `~/Library`) plus `~/Library/Application Support/tuios/worktrees`. iCloud is off unless added to `roots`.

**Walk:** `charlievieth/fastwalk`.
- `.git` directory → repo; stop descending.
- `.git` file pointing into `/worktrees/` → linked worktree; into `/modules/` → submodule (hidden).
- Skip list: network mounts (via `Getfsstat`; e.g. `~/OrbStack` is NFS), `~/.local/state`, `node_modules`-style heavy dirs, tool-managed clones (nvim plugins, Go mod cache, cargo registry, Homebrew taps, editor extensions). `ignore` globs from config add to it. Cap entries per dir. Count permission-denied dirs; don't fail.
- **Fast pass** first (doesn't descend into repo trees, ~0.35 s) → rows shown; full walk (~3 s) fills in.

**Source of truth for worktrees:** each repo's `.git/worktrees/*/gitdir`, not the walk. This finds worktrees outside roots (e.g. `/private/tmp`, tagged **temp**), missing ones (→ Prunable), and locked ones.

**Cache:** JSON in `~/Library/Caches/arborist/`. On launch: paint from cache, then stat ~6 git files per repo and refresh only changed repos (~0.8 s total), plus a background full walk every launch. `r` = manual rescan. No daemon, no FSEvents in v1.

## 3. Creator tool tag

Ordered path rules; first match wins. Config `creator_rules` run before the built-ins.

| Tool | Path |
|---|---|
| Claude Code | `<repo>/.claude/worktrees/*` |
| Supacode | `~/.supacode/repos/<repo>/*` |
| Codex | `~/.codex/worktrees/<id>/<repo>` |
| Cursor | `~/.cursor/worktrees/<repo>/*` |
| Conductor | `~/conductor/workspaces/<repo>/*` |
| Superset | `~/.superset/worktrees/*` |
| Windsurf | `~/.windsurf/worktrees/*` |
| TUIOS | `~/Library/Application Support/tuios/worktrees/<repo>/*` |
| temp | under `/private/tmp` or `$TMPDIR` |
| unknown | anything else (worktrunk `wt`, cmux, emdash, manual siblings) — user adds a rule |

## 4. PR state and merge detection

Research: `research/pr-and-merge-detection`.

**Default branch:** `origin/HEAD`; overridden by GraphQL `defaultBranchRef` when online; offline fallback `git ls-remote --symref`. Never write `origin/HEAD`. No-remote repos: `main`, else `master`, else the branch in the main worktree.

**PR state (GitHub only, via go-gh `DoWithContext`):**
- One GraphQL query per ≤100 branches using aliases + `pullRequests(headRefName:)`. ~1 point per call. Don't go near ~480 per query (RESOURCE_LIMITS_EXCEEDED).
- Filter by `headRepositoryOwner` (ignore forks' same-named branches). Pick an open PR first, else the newest.
- Merged PR but local tip ≠ PR `headRefOid` → "Changed after merge" (Review), not Cleanable.
- Handle partial data, cancellation, no auth, offline. Untested: SSO-enforced orgs.

**Merged without GitHub (works offline), in order:**
1. Ahead count vs default = 0 and branch has unique history → in default.
2. `git cherry` — every commit has an equivalent in default.
3. Squash check: patch-id (`-U0`) of the branch's combined diff vs patch-ids of default's commits (cached per repo).

Don't use `git branch --merged` or `merge-tree`. A branch with zero unique commits is **Empty**, not Merged.

## 5. Statuses

Research: `.wayfinder/006-cleanable-edge-cases.md`.

**Protected** (never cleaned, even with force): main worktree, default branch, branch checked out in the main worktree, protected names (default `main`, `master`, `develop`, `release/*`, `hotfix/*`; config `protected_branches`).

| Status (worst first) | Bucket | Force allowed | Rule |
|---|---|---|---|
| Protected | Protected | never | see above |
| Locked 🔒 | Review | yes | `git worktree lock` (Claude locks live agents) |
| In use | Review | yes | a process cwd inside the worktree (§6) |
| Dirty | Review | yes | uncommitted or untracked files |
| Unpushed / Changed after merge | Review | yes | commits on no remote and not in default; or tip ≠ merged PR head. Show count. |
| Local only | Review | yes | no PR, no upstream, has unique commits |
| Detached orphan | Review | yes | detached HEAD not in default or any remote |
| Closed unmerged ⊘ | Review | no force needed | PR closed without merge |
| Open PR | Review | no force needed | any open PR, even if commits are in default |
| Upstream gone | Review | no force needed | upstream deleted, no PR, git can't prove merged |
| Empty | Review | no force needed | zero unique commits |
| PR unknown | Review | no force needed | offline / no auth and git can't prove merged |
| Merged / In default | Cleanable | — | PR merged, or all commits in default |
| Prunable | Cleanable | — | worktree folder gone; branch judged separately |

Detached HEAD that's in default or on a remote → Cleanable.

"Force allowed: yes" = row can only be cleaned with `f` in the confirm box. "No force needed" = hand-pick only, cleans without force. One force per row covers all its reasons.

## 6. In-use detection

Research: `research/in-use-detection`.

- One snapshot of all process cwds per refresh: libproc `proc_listallpids` + `proc_pidinfo(PROC_PIDVNODEPATHINFO)` via purego (~2 ms). Longest-prefix match on `worktree + "/"`, symlinks resolved, skip own pid. Unverified: purego struct size — test it first.
- Fallback: `lsof -d cwd` (~0.3 s). Never `lsof +D`.
- Before deleting, an on-demand open-files check of just the selected worktrees.
- Claude Code label: `~/.claude/sessions/<pid>.json` → busy/idle (validate pid + process start time).
- Git lock is its own badge, separate from in use.

## 7. TUI

Prototype: `prototype/tui-layout` (`go run ./prototype/tui`, variant A).

**Layout — three panes, lazygit-style:**
1. **Groups** — buckets/repos/tools depending on grouping, with counts.
2. **Items** — rows in the selected group: branch, repo, status badge, age, size, PR.
3. **Details** — all metadata + a plain-language "Why" list of every reason for the status.

**Header:** totals, reclaimable size, "scanning… N repos" while walking, PR hint (`run gh auth login to see PRs`) when needed.

**Keys:**

| Key | Action |
|---|---|
| `tab` / `h` / `l` | switch pane |
| `j` / `k` | move |
| `space` | mark row; on a group: mark its Ready-to-clean rows |
| `a` | mark all Ready to clean |
| `u` | unmark all |
| `s` | cycle sort: age / repo / status / size / tool |
| `g` | cycle group: repo / status / tool / none |
| `x` | open confirm box for marked rows |
| `f` | (in confirm box) force — include forceable Review rows |
| `U` | undo newest batch (§9) |
| `r` | rescan |
| `q` | quit |

**Confirm box (`x`):** lists rows; Review rows needing force are skipped unless `f`, each showing its reasons; Protected rows are always skipped. Shows Trash size and branch count. If `delete_remote` is on: "Remote branches will be deleted too — undo will push them back."

**Async display:** disk size and PR column show spinners until loaded. PR column shows `offline` or `no auth` when that's the case. Rows update in place; cursor never jumps.

## 8. Cleanup

Per row, in order:
1. On-demand open-files check (§6); if newly in use and not forced, skip with ✗.
2. Write hidden ref `refs/arborist/trash/<branch>` at the branch tip (keeps commits safe from gc).
3. Move worktree folder to Trash via NSFileManager `trashItemAtURL:resultingItemURL:` (purego). Log the **returned** path — macOS may rename on collision. Fallback only if NSFileManager fails: raw rename into `~/.Trash` (no Put Back, fails cross-volume → ✗).
4. `git worktree prune`.
5. `git branch -D <branch>`.
6. If `delete_remote` (default off): `git push origin --delete <branch>`.
7. Append a history line (§9).

Prunable rows skip step 3. Branch-only rows skip 3–4.

Dirty/Unpushed/Locked/In use/Local only/Detached orphan refuse unless forced. Forced locked worktree: `git worktree unlock` before step 3.

**UI:** rows vanish immediately (optimistic); each shows ✓ or ✗ (with reason) when done; only affected repos are re-checked.

## 9. Undo

Research: `research/trash-access`, `.wayfinder/009-restore-flow.md`.

- `U` undoes the newest not-yet-undone batch. Press again to step further back. Works across restarts, for 30 days. No redo, no history screen.
- **Pre-check confirm:** before acting, shows what will come back, what can't and why, and which branches get pushed to origin.
- **All-or-nothing per item; per item, not per batch.** If an item can't fully restore, none of it is touched; other items still restore.
  - Trash emptied → "can't restore: folder no longer in Trash" (stat the logged path; listing `~/.Trash` is denied without FDA).
  - Remote was deleted and offline → "can't restore: offline, remote branch needs pushing back" (retry later).
  - Branch name or folder path now taken → skip, never overwrite.
- Restore steps: recreate branch from hidden ref → `os.Rename(trashPath, originalPath)` → `git worktree repair` → push remote if it was deleted → delete hidden ref. Handle the check-then-move race (re-check right before rename; rename fails if target exists).
- Restored rows tagged "restored" until next scan. History lines marked undone, not deleted.
- **Log:** `~/Library/Application Support/arborist/history.jsonl`, one line per item: time, batch id, repo, branch, SHA, worktree path, Trash path, forced, remote deleted, restore command (for manual restore of older batches).
- Hidden refs and log lines older than 30 days pruned on launch.

No Full Disk Access or Automation prompt needed (verified). `osascript`/Finder is out. Untested: Finder "Put Back" on items trashed this way.

## 10. Config

Optional `~/.config/arborist/config.toml`. Every key has a default; app runs with no file.

| Key | Default | Meaning |
|---|---|---|
| `roots` | `["~", "~/Library/Application Support/tuios/worktrees"]` | folders walked |
| `ignore` | `[]` | extra path globs to skip |
| `protected_branches` | `["main","master","develop","release/*","hotfix/*"]` | never cleaned |
| `creator_rules` | `[]` | `{path = "glob", tool = "name"}`, checked before built-ins |
| `delete_remote` | `false` | also delete `origin` branch on cleanup |

## 11. README outline

Must document **every** config key.

1. What it does (one screenshot)
2. Install: `brew install zanthrash/tap/arborist` or `go install github.com/zanthrash/arborist/cmd/arb@latest`
3. Quick start: run `arb`, `a`, `x`
4. Statuses and buckets (table from §5, plain words)
5. Keys
6. Undo: how `U` works, 30-day limit, manual restore commands in the log
7. Config: each key, default, example; `delete_remote` notes undo pushes branches back
8. GitHub: needs `gh auth login` for PR state; offline behaviour
9. Files it writes: cache, history log, hidden refs
10. Creator tags: built-in rules, how to add one

## 12. Performance budget

**Hard (CI-tested):**
- Cached open → first paint ≤ 150 ms, before any scanning.
- Key response ≤ 50 ms always. All git/gh/fs work off the Bubble Tea update loop (commands/messages).

**Goals:**
- First-ever run: first rows ≤ 1 s, full walk ≤ 5 s, rows stream in.
- Background refresh from cache ≤ 1.5 s.
- PR state for all repos ≤ 3 s.
- < 150 MB RSS at ~500 repos. Concurrent git subprocesses ≤ `NumCPU`.

## 13. Install and release

- Name **arborist**, command **`arb`**. Repo `zanthrash/arborist`.
- Paths: `~/.config/arborist/config.toml`, `~/Library/Caches/arborist/`, `~/Library/Application Support/arborist/history.jsonl`, `refs/arborist/trash/<branch>`.
- GoReleaser → `zanthrash/homebrew-tap`; `go install` also supported. Ad-hoc linker signature only; no notarization. Don't publish browser-download binaries (Gatekeeper kills them).
- macOS only (libproc, NSFileManager via purego; CGO off).

## 14. Open risks to check early in the build

- purego `proc_vnodepathinfo` struct size (§6).
- GraphQL behaviour on SSO-enforced orgs (§4).
- Finder "Put Back" after NSFileManager trash (§9) — nice-to-have only.

## 15. Suggested build slices

Thin end-to-end slices, roughly in order:

1. Skeleton: `arb` binary, Bubble Tea three panes, fake rows, keys `j/k/tab/q`.
2. Fast-pass walk + git worktree metadata → real rows (branch, repo, worktree path).
3. Cache: paint from JSON, stat-refresh, full walk, `r`.
4. Git status fields: dirty, unpushed, ahead/behind, age, locked, prunable.
5. Default branch + offline merge detection → statuses table and buckets, Why list.
6. PR state via GraphQL, `offline` / `no auth`.
7. In-use detection + Claude labels.
8. Creator tags + config file.
9. Sort / group / mark / `a` / `u`, disk size async.
10. Cleanup: confirm box, force, hidden refs, Trash, prune, branch delete, history log, optimistic rows.
11. `delete_remote`.
12. Undo `U` with pre-check confirm.
13. Performance CI checks (first paint, key latency).
14. README + GoReleaser + tap.
