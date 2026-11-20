# Local wayfinder tracker

- `map.md` — the map (label `wayfinder:map`).
- `NNN-slug.md` — child tickets. Frontmatter: `title`, `labels` (`wayfinder:<type>`), `status` (open|closed), `assignee` (empty = unclaimed), `blocked_by` (ticket ids).
- Frontier = open, all `blocked_by` closed, no assignee.
- Resolution = `## Resolution` section appended, status → closed, gist line added to map's Decisions so far.
