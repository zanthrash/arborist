---
title: Can the app move folders to the Trash and back without special permissions
labels: [wayfinder:research]
status: closed
assignee:
blocked_by: []
parent: map
---

## Question

On current macOS, can an unsigned / non-notarized Go CLI (run from a terminal, built locally or via brew) (1) move a folder to the Trash and learn its resulting path (NSFileManager `trashItemAtURL:resultingItemURL:` via purego/objc, vs rename into `~/.Trash`, vs `osascript` Finder), and (2) move it back out for undo — without Full Disk Access or an Automation prompt? Does the answer change if the terminal app lacks FDA? Do signing/notarization matter for a brew formula vs GitHub release binary (quarantine/Gatekeeper)? Blocks the install half of "App name and how it's installed" and the feasibility of "How to undo a cleanup".

## Resolution

Findings: branch `research/trash-access` (a127973), `research/trash-access.md`.

Works with no FDA and no prompt (verified on this machine, terminal lacks FDA): NSFileManager `trashItemAtURL:resultingItemURL:` via purego (~82 ms) returns the real Trash path (may be renamed on collision, e.g. `name 17-22-47-334`) → must be logged; `os.Rename(trashPath, orig)` restores intact. Listing `~/.Trash` is denied without FDA but stat/move by exact path works → undo checks the logged path to detect "Trash emptied". `osascript`/Finder needs Automation permission → out. Raw rename into `~/.Trash` = fallback only (no Put Back, fails cross-volume). Signing: linker ad-hoc signature suffices; `go install` and brew tap formula (source or bottle) don't set quarantine; browser-downloaded release binary is killed by Gatekeeper → no notarization needed for v1 if shipped via brew tap + `go install`. Untested: Finder "Put Back" after NSFileManager trash. Restore has a check-then-move race to handle.
