package scan

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/zanthrash/arborist/internal/row"
)

// CreatorRule tags worktrees whose path matches Path (a glob: `~` = home,
// `*` = any run of characters, slashes included) with Tool (spec §3).
type CreatorRule struct{ Path, Tool string }

// Unknown is the tag for a linked worktree no rule matches.
const Unknown = "unknown"

// Inputs set from config before a scan starts (task 008).
var (
	// CreatorRules are user rules, checked before BuiltinRules.
	CreatorRules []CreatorRule
	// Ignore holds extra path globs (`~` already expanded) the walk never enters.
	Ignore []string
)

// BuiltinRules, first match wins (spec §3; research/tool-worktree-locations).
// ponytail: fixed default roots only; tools with a movable root ($CODEX_HOME, Superset, TUIOS $XDG_DATA_HOME) need a user rule.
var BuiltinRules = func() []CreatorRule {
	rules := []CreatorRule{
		{"*/.claude/worktrees/*", "Claude Code"},
		{"~/.supacode/repos/*", "Supacode"},
		{"~/.codex/worktrees/*", "Codex"},
		{"~/.cursor/worktrees/*", "Cursor"},
		{"~/conductor/workspaces/*", "Conductor"},
		{"~/.superset/worktrees/*", "Superset"},
		{"~/.windsurf/worktrees/*", "Windsurf"},
		{"~/Library/Application Support/tuios/worktrees/*", "TUIOS"},
	}
	seen := map[string]bool{}
	for _, d := range []string{os.TempDir(), "/tmp", "/private/tmp", "/private/var/folders"} {
		d = strings.TrimSuffix(d, "/")
		if r, err := filepath.EvalSymlinks(d); err == nil {
			d = r
		}
		if !seen[d] {
			seen[d] = true
			rules = append(rules, CreatorRule{d + "/*", "temp"})
		}
	}
	return rules
}()

// Expand turns a leading `~` into the home dir.
func Expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return h + p[1:]
		}
	}
	return p
}

// toolFor tags a worktree path: user rules, then built-ins, then Unknown.
// A main worktree no rule matches gets no tag: it's the repo itself, not
// something a tool made.
func toolFor(path string, main bool) string {
	paths := []string{path}
	if r, err := filepath.EvalSymlinks(path); err == nil && r != path {
		paths = append(paths, r)
	}
	for _, rules := range [][]CreatorRule{CreatorRules, BuiltinRules} {
		for _, rule := range rules {
			pat := Expand(rule.Path)
			for _, p := range paths {
				if row.GlobMatch(pat, p) {
					return rule.Tool
				}
			}
		}
	}
	if main {
		return ""
	}
	return Unknown
}

// ignored reports whether the walk should skip path (config `ignore`).
func ignored(path string) bool {
	for _, g := range Ignore {
		if row.GlobMatch(g, path) {
			return true
		}
	}
	return false
}
