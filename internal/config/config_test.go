package config

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func newRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
}

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// resetScan undoes Apply after a test.
func resetScan(t *testing.T) {
	t.Cleanup(func() { scan.Protected, scan.Ignore, scan.CreatorRules = row.DefaultProtected, nil, nil })
}

func TestMissingFileIsDefaults(t *testing.T) {
	t.Setenv("HOME", "/Users/me")
	c, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Roots:             []string{"/Users/me", "/Users/me/Library/Application Support/tuios/worktrees"},
		Ignore:            []string{},
		ProtectedBranches: []string{"main", "master", "develop", "release/*", "hotfix/*"},
		CreatorRules:      []CreatorRule{},
	}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("got %+v\nwant %+v", c, want)
	}
	// An empty file is the same as none.
	if c2, err := Load(write(t, "")); err != nil || !reflect.DeepEqual(c2, want) {
		t.Fatalf("empty file: %+v, %v", c2, err)
	}
}

func TestPathEnvOverride(t *testing.T) {
	t.Setenv("ARBORIST_CONFIG", "/x/y.toml")
	if Path() != "/x/y.toml" {
		t.Fatal(Path())
	}
	t.Setenv("ARBORIST_CONFIG", "")
	t.Setenv("HOME", "/Users/me")
	if Path() != "/Users/me/.config/arborist/config.toml" {
		t.Fatal(Path())
	}
}

func TestBadFiles(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"unknown key":    {`rootz = ["~"]`, "unknown key(s): rootz"},
		"unknown nested": {"[[creator_rules]]\npath = \"x\"\ntool = \"y\"\ncolour = \"red\"", "creator_rules.colour"},
		"syntax":         {`roots = [`, "config "},
		"wrong type":     {`delete_remote = "yes"`, "delete_remote"},
		"empty roots":    {`roots = []`, "roots is empty"},
		"half rule":      {"[[creator_rules]]\npath = \"x\"", "creator_rules[0] needs both"},
	}
	for name, c := range cases {
		p := write(t, c.body)
		_, err := Load(p)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), p) {
			t.Errorf("%s: err = %v, want it to mention %q and the path", name, err, c.want)
		}
	}
}

// Each key changes behaviour.
func TestKeys(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("HOME", home)
	newRepo(t, filepath.Join(home, "work/app"))
	newRepo(t, filepath.Join(home, "work/archive/old"))
	newRepo(t, filepath.Join(home, "extra/side"))
	app := filepath.Join(home, "work/app")
	git(t, app, "branch", "keep/me")
	git(t, app, "branch", "feat")
	git(t, app, "worktree", "add", "-q", filepath.Join(home, "work/.worktrees/app.feat"), "feat")

	walk := func(c Config) []string {
		var mu sync.Mutex
		var got []string
		scan.Walk(c.Roots, true, func(r string) {
			mu.Lock()
			got = append(got, strings.TrimPrefix(r, home+"/"))
			mu.Unlock()
		})
		return got
	}
	rowsOf := func() map[string]row.Row {
		rows, err := scan.ReadRepo(context.Background(), app)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]row.Row{}
		for _, r := range rows {
			out[r.Branch] = r
		}
		return out
	}

	cases := []struct {
		name  string
		body  string
		check func(t *testing.T, c Config)
	}{
		{"roots", `roots = ["~/extra"]`, func(t *testing.T, c Config) {
			if got := walk(c); !reflect.DeepEqual(got, []string{"extra/side"}) {
				t.Errorf("walk = %v", got)
			}
		}},
		{"ignore", `
roots = ["~/work"]
ignore = ["~/work/archive"]`, func(t *testing.T, c Config) {
			if got := walk(c); !reflect.DeepEqual(got, []string{"work/app"}) {
				t.Errorf("walk = %v", got)
			}
		}},
		{"protected_branches", `protected_branches = ["keep/*"]`, func(t *testing.T, c Config) {
			r := rowsOf()
			if r["keep/me"].Bucket != row.Protected {
				t.Errorf("keep/me = %s", r["keep/me"].Status)
			}
			if r["feat"].Bucket == row.Protected {
				t.Errorf("feat protected")
			}
		}},
		{"creator_rules", `
[[creator_rules]]
path = "~/work/.worktrees/*"
tool = "worktrunk"`, func(t *testing.T, c Config) {
			if got := rowsOf()["feat"].Tool; got != "worktrunk" {
				t.Errorf("tool = %q", got)
			}
		}},
		{"delete_remote", `delete_remote = true`, func(t *testing.T, c Config) {
			if !c.DeleteRemote {
				t.Error("delete_remote not loaded")
			}
		}},
	}
	// Baseline with defaults: home walk sees all three repos, keep/me is
	// not protected, the sibling-style worktree is not "worktrunk" (it is
	// "temp" here: the fake home lives in $TMPDIR).
	resetScan(t)
	def, _ := Load(filepath.Join(home, "none.toml"))
	def.Apply()
	if got := walk(def); len(got) != 3 {
		t.Fatalf("default walk = %v", got)
	}
	if r := rowsOf(); r["keep/me"].Bucket == row.Protected || r["feat"].Tool == "worktrunk" {
		t.Fatalf("defaults: keep/me %s, feat tool %q", r["keep/me"].Status, r["feat"].Tool)
	}
	if def.DeleteRemote {
		t.Fatal("delete_remote defaults on")
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetScan(t)
			c, err := Load(write(t, tc.body))
			if err != nil {
				t.Fatal(err)
			}
			c.Apply()
			if c.CacheKey() == def.CacheKey() && tc.name != "roots" && tc.name != "delete_remote" {
				t.Error("cache key unchanged")
			}
			tc.check(t, c)
		})
	}
}
