package scan

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestToolFor(t *testing.T) {
	t.Setenv("HOME", "/Users/me")
	tmp, _ := filepath.EvalSymlinks(os.TempDir())
	cases := []struct {
		path string
		main bool
		want string
	}{
		{"/Users/me/work/app/.claude/worktrees/agent-abc123", false, "Claude Code"},
		{"/Users/me/.supacode/repos/app/brave-otter-001", false, "Supacode"},
		{"/Users/me/.codex/worktrees/1a2b/app", false, "Codex"},
		{"/Users/me/.cursor/worktrees/app/x", false, "Cursor"},
		{"/Users/me/conductor/workspaces/app/provo", false, "Conductor"},
		{"/Users/me/.superset/worktrees/app/ws", false, "Superset"},
		{"/Users/me/.windsurf/worktrees/app/r4nd", false, "Windsurf"},
		{"/Users/me/Library/Application Support/tuios/worktrees/app/feat", false, "TUIOS"},
		{"/private/tmp/claude-501/x/scratchpad/wt", false, "temp"},
		{filepath.Join(tmp, "wt"), false, "temp"},
		{"/private/tmp/app/.claude/worktrees/w", false, "Claude Code"}, // tool rule beats temp
		{"/Users/me/work/.worktrees/app.feat", false, Unknown},
		{"/Users/me/work/app", true, ""},                     // main checkout: no tag
		{"/private/tmp/app", true, "temp"},                   // ...unless a rule matches
		{"/Users/me/.supacodex/repos/app/x", false, Unknown}, // prefix must match whole segment
	}
	for _, c := range cases {
		if got := toolFor(c.path, c.main); got != c.want {
			t.Errorf("toolFor(%q, %v) = %q, want %q", c.path, c.main, got, c.want)
		}
	}
}

// User rules run before built-ins, in order, first match wins.
func TestCreatorRulesOrder(t *testing.T) {
	t.Setenv("HOME", "/Users/me")
	t.Cleanup(func() { CreatorRules = nil })
	CreatorRules = []CreatorRule{
		{"~/work/.worktrees/*", "worktrunk"},
		{"*/.claude/worktrees/agent-*", "Claude subagent"},
		{"*/.claude/worktrees/*", "never reached for agents"},
	}
	cases := map[string]string{
		"/Users/me/work/.worktrees/app.feat":           "worktrunk",
		"/Users/me/work/app/.claude/worktrees/agent-1": "Claude subagent",
		"/Users/me/work/app/.claude/worktrees/feat":    "never reached for agents",
		"/Users/me/.supacode/repos/app/x":              "Supacode",
	}
	for p, want := range cases {
		if got := toolFor(p, false); got != want {
			t.Errorf("toolFor(%q) = %q, want %q", p, got, want)
		}
	}
}

func TestIgnore(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	for _, d := range []string{"keep/r", "archive/old", "x/vendor/dep"} {
		newRepo(t, filepath.Join(root, d))
	}
	found := func() map[string]bool {
		got := map[string]bool{}
		var mu sync.Mutex
		Walk([]string{root}, true, func(r string) {
			mu.Lock()
			got[r] = true
			mu.Unlock()
		})
		return got
	}
	if n := len(found()); n != 3 {
		t.Fatalf("no ignore: found %d repos, want 3", n)
	}
	t.Cleanup(func() { Ignore = nil })
	Ignore = []string{filepath.Join(root, "archive"), root + "/*/vendor"}
	got := found()
	if len(got) != 1 || !got[filepath.Join(root, "keep/r")] {
		t.Fatalf("with ignore: found %v, want only keep/r", got)
	}
}
