---
title: Can the app move folders to the Trash and back without special permissions
labels: [wayfinder:research]
status: open
assignee:
blocked_by: []
parent: map
---

## Question

On current macOS, can an unsigned / non-notarized Go CLI (run from a terminal, built locally or via brew) (1) move a folder to the Trash and learn its resulting path (NSFileManager `trashItemAtURL:resultingItemURL:` via purego/objc, vs rename into `~/.Trash`, vs `osascript` Finder), and (2) move it back out for undo — without Full Disk Access or an Automation prompt? Does the answer change if the terminal app lacks FDA? Do signing/notarization matter for a brew formula vs GitHub release binary (quarantine/Gatekeeper)? Blocks the install half of "App name and how it's installed" and the feasibility of "How to undo a cleanup".
