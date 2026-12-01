# arborist

`arb` finds every git worktree and local branch under your home folder, tells you which ones are safe to delete, and cleans them up — folders go to the macOS Trash, and every cleanup can be undone for 30 days.

Built for the pile-up AI coding tools leave behind (Claude Code, Codex, Cursor, Conductor, Supacode, …), but it works on any repo.

macOS only. GitHub only for PR state.

```
arborist  46 repos · 225 rows · 4.1G reclaimable · by status · sort age
╭ Groups ─────────────╮╭ Ready to clean ─────────────────────────────╮╭ Details ──────────────────────────╮
│ Ready to clean 31   ││ ○ ● feat/scan     arborist   #14 merged 3w ││ Branch    feat/scan               │
│ Needs a look 146    ││ ◉ ● fix/bid-race  shop       no PR      5w ││ Status    In default              │
│ Protected 48        ││ ○ ● chore/deps    shop       #812 merged 2mo││ Why                               │
╰─────────────────────╯╰─────────────────────────────────────────────╯│  • every commit is already in main│
tab/h/l pane  j/k move  space mark  a mark ready  u unmark  x clean  U undo  s sort  g group  r rescan  q quit
```

## Install

```sh
brew install zanthrash/tap/arborist
```

or, with Go 1.27+:

```sh
go install github.com/zanthrash/arborist/cmd/arb@latest
```

Both give you the `arb` command. No special macOS permissions are needed (no Full Disk Access, no Automation prompt).

## Quick start

1. Run `arb`. The first scan of your home folder takes a few seconds; after that it opens instantly from a cache and refreshes in the background.
2. Press `a` to mark everything that is **Ready to clean**.
3. Press `x`, check the list, press `y`.
4. Changed your mind? Press `U`.

## What the buckets mean

Every row is one local branch plus its worktree, if it has one. A row gets every status that applies; the worst one decides its bucket, and the **Details** pane lists all of them under **Why**.

| Bucket | Meaning | `a` marks it? | Can be cleaned? |
|---|---|---|---|
| **Ready to clean** | Merged, or every commit is already in the default branch | yes | yes |
| **Needs a look** | Might hold work you want | no | only if you mark it by hand; some need force (`f`) |
| **Protected** | Main checkout, default branch, protected names | no | never, not even with force |

| Status | Bucket | Needs force | When |
|---|---|---|---|
| Protected | Protected | — | main worktree, default branch, branch checked out in the main worktree, or a `protected_branches` name |
| Not checked | Needs a look | yes | git couldn't read this repo or branch |
| Locked | Needs a look | yes | `git worktree lock` (Claude Code locks running agents) |
| In use | Needs a look | yes | a program is running inside the worktree |
| Dirty | Needs a look | yes | uncommitted or untracked files (ignored files don't count) |
| Unpushed / Changed after merge | Needs a look | yes | commits on no remote and not in the default branch, or commits added after the PR merged |
| Local only | Needs a look | yes | no PR, no upstream, has its own commits |
| Detached orphan | Needs a look | yes | detached HEAD whose commits are nowhere else |
| Closed unmerged | Needs a look | no | its PR was closed without merging |
| Open PR | Needs a look | no | it has an open PR |
| Upstream gone | Needs a look | no | the remote branch was deleted and git can't prove it was merged |
| Not merged | Needs a look | no | has commits not in the default branch |
| Empty | Needs a look | no | no commits of its own |
| PR unknown | Needs a look | no | offline or not signed in to `gh`, and git can't prove it's merged |
| Merged / In default | Ready to clean | — | PR merged, or every commit is in the default branch (fast-forward, rebase and squash merges are all detected, offline) |
| Prunable | Ready to clean | — | the worktree folder is already gone |

## Keys

| Key | Does |
|---|---|
| `tab` `h` `l` | switch pane |
| `j` `k` | move |
| `space` | mark a row; on a group, mark its Ready-to-clean rows |
| `a` | mark everything Ready to clean |
| `u` | unmark everything |
| `x` | open the clean confirm box for marked rows |
| `f` | in the confirm box: force — include marked rows that need force |
| `y` / `enter` | confirm, `esc` cancels |
| `U` | undo the newest cleanup (press again to go further back) |
| `s` | sort: age / repo / status / size / tool |
| `g` | group: status / repo / tool / none |
| `r` | rescan |
| `q` | quit |

## What a cleanup does

For each row, in order:

1. Re-checks it live. If anything changed since the scan (new commits, new changes, someone `cd`'d in, newly locked), it is skipped with the reason. Force only covers the reasons the confirm box showed you.
2. Saves the branch tip as a hidden ref, `refs/arborist/trash/<batch>/<branch>`, so git never garbage-collects the commits.
3. Moves the worktree folder to the macOS Trash (use `U` to get it back — not Finder's "Put Back", which doesn't restore the branch).
4. Sets git's record for that one worktree aside in `.git/arborist-trash/<batch>/` (other worktrees are not touched).
5. Deletes the local branch.
6. If `delete_remote` is on: deletes the remote branch too, but only if the remote has no commits you don't have locally.
7. Writes one line to the history log.

Rows disappear right away and show ✓ or ✗ when done; anything that failed comes back on the next refresh.

## Undo

Press `U`. A box shows what will come back, what can't (and why), and which branches will be pushed back to the remote. Press `y`.

- Each item comes back **fully or not at all**: folder, git's worktree record, branch, and remote branch. Nothing is ever overwritten.
- It can't come back if: you emptied it from the Trash, the branch name or folder path is taken now, the remote branch exists again with other commits, or you're offline and a remote branch needs pushing back.
- Press `U` again to step further back. Undo works for **30 days**; after that the hidden refs and log lines are removed when `arb` starts.
- Restored rows are marked `↩` until you press `r`.

Every log line also holds a `restore` shell command, so you can undo any item by hand:

```sh
tail -n 1 ~/Library/Application\ Support/arborist/history.jsonl | python3 -c 'import sys,json; print(json.load(sys.stdin)["restore"])'
```

## Config

Optional. `~/.config/arborist/config.toml` (or the path in `$ARBORIST_CONFIG`). Every key has a default, so the app runs with no file. Unknown keys are an error, so typos don't go unnoticed.

```toml
# Folders to scan. Worktrees outside these are still found through their repo.
# Default: your home folder (skipping ~/Library) plus the TUIOS worktree folder.
roots = ["~", "~/Library/Application Support/tuios/worktrees"]

# Extra folders to skip while scanning (globs; * matches anything, including /).
# Default: none. Heavy folders (node_modules, caches, ~/Library, tool-managed
# clones such as nvim plugins and the Go module cache) are always skipped.
ignore = ["~/scratch/*", "~/work/huge-monorepo"]

# Branch names that are never cleaned, even with force. * matches anything.
# Default: ["main", "master", "develop", "release/*", "hotfix/*"]
# Setting this replaces the default list, so include the defaults you want.
protected_branches = ["main", "master", "develop", "release/*", "hotfix/*", "prod"]

# Tag worktrees made by tools arborist doesn't know. Checked in order,
# before the built-in rules. * matches anything.
[[creator_rules]]
path = "~/work/.worktrees/*"
tool = "worktrunk"

# Also delete the branch on the remote when cleaning. Default: false.
# Undo pushes deleted remote branches back (it needs the network for that).
# A remote branch with commits you don't have locally is never deleted.
delete_remote = false
```

| Key | Default | Meaning |
|---|---|---|
| `roots` | `["~", "~/Library/Application Support/tuios/worktrees"]` | folders scanned for repos |
| `ignore` | `[]` | extra path globs to skip |
| `protected_branches` | `["main", "master", "develop", "release/*", "hotfix/*"]` | never cleaned |
| `creator_rules` | `[]` | `{ path, tool }` tag rules, before the built-ins |
| `delete_remote` | `false` | also delete the remote branch |

Changing `roots`, `ignore`, `protected_branches` or `creator_rules` makes the next launch rescan from scratch.

## Tool tags

Each worktree is tagged with the tool that made it, from its path:

| Tool | Path |
|---|---|
| Claude Code | `<repo>/.claude/worktrees/*` |
| Supacode | `~/.supacode/repos/*` |
| Codex | `~/.codex/worktrees/*` |
| Cursor | `~/.cursor/worktrees/*` |
| Conductor | `~/conductor/workspaces/*` |
| Superset | `~/.superset/worktrees/*` |
| Windsurf | `~/.windsurf/worktrees/*` |
| TUIOS | `~/Library/Application Support/tuios/worktrees/*` |
| temp | `/tmp`, `/private/tmp`, `$TMPDIR` |
| unknown | anything else — add a `creator_rules` entry |

Tools that let you move their worktree folder (e.g. `$CODEX_HOME`) need a `creator_rules` entry.

## GitHub

PR state comes from GitHub's API through your `gh` login. Run `gh auth login` once. Without it the PR column shows `no auth`; offline it shows `offline`. Everything else works either way, and merged branches are still detected from git alone.

Only `github.com` remotes named `origin` are looked up (no GitHub Enterprise, no SSH host aliases yet).

## Files it writes

| What | Where |
|---|---|
| Scan cache (safe to delete) | `~/Library/Caches/arborist/` |
| History log (undo) | `~/Library/Application Support/arborist/history.jsonl` |
| Hidden refs (undo, 30 days) | `refs/arborist/trash/…` in each repo |
| Set-aside worktree records (undo, 30 days) | `.git/arborist-trash/…` in each repo |
| Cleaned folders | the macOS Trash |

## Releasing

From a clean `main`, using the zanthrash GitHub login (the same one `gitzan` uses; nothing is stored):

```sh
git tag v0.1.0 && gitzan push origin v0.1.0
GITHUB_TOKEN=$(gh auth token --user zanthrash) HOMEBREW_TAP_TOKEN=$(gh auth token --user zanthrash) \
  go run github.com/goreleaser/goreleaser/v2@latest release --clean
```

This builds both macOS binaries, creates the GitHub release, and updates `Formula/arborist.rb` in `zanthrash/homebrew-tap`.

## License

MIT
