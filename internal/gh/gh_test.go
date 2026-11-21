package gh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/zanthrash/arborist/internal/row"
)

func TestParseRemote(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/cli/cli.git\n":      "cli/cli",
		"https://github.com/cli/cli":            "cli/cli",
		"https://user@github.com/o/n/":          "o/n",
		"git@github.com:zanthrash/arborist.git": "zanthrash/arborist",
		"ssh://git@github.com/o/n.git":          "o/n",
		"ssh://git@ssh.github.com:443/o/n.git":  "o/n",
		"git://github.com/o/n":                  "o/n",
		"https://gitlab.com/o/n.git":            "",
		"git@github-work:o/n.git":               "", // ssh alias: skipped
		"git@bitbucket.org:o/n.git":             "",
		"/Users/me/repos/bare.git":              "",
		"https://github.com/onlyowner":          "",
		"https://github.com/o/n/tree/main":      "",
		"":                                      "",
	} {
		o, n, ok := ParseRemote(in)
		got := ""
		if ok {
			got = o + "/" + n
		}
		if got != want {
			t.Errorf("ParseRemote(%q) = %q, want %q", in, got, want)
		}
	}
}

// fake answers each query from a func of the branch name, recording calls.
type fake struct {
	mu      sync.Mutex
	calls   int
	aliases []int // branch aliases per call
	nodes   func(owner, repo, branch string) []prNode
	def     string
	err     func(vars map[string]any) error // optional whole-call error (data still filled)
	nullRep string                          // repo name whose alias comes back null
}

func (f *fake) DoWithContext(ctx context.Context, q string, vars map[string]any, resp any) error {
	f.mu.Lock()
	f.calls++
	f.aliases = append(f.aliases, strings.Count(q, "pullRequests("))
	f.mu.Unlock()
	if f.err != nil {
		if err := f.err(vars); err != nil && !isGQL(err) {
			return err
		}
	}
	data := map[string]map[string]any{}
	for k := 0; ; k++ {
		o, ok := vars[fmt.Sprintf("o%d", k)].(string)
		if !ok {
			break
		}
		n := vars[fmt.Sprintf("n%d", k)].(string)
		if n == f.nullRep {
			data[fmt.Sprintf("r%d", k)] = nil
			continue
		}
		data[fmt.Sprintf("r%d", k)] = map[string]any{"defaultBranchRef": map[string]string{"name": f.def}}
		_ = o
	}
	// Map each b<j> to its repo alias by scanning the query text in order.
	cur := ""
	for _, line := range strings.Split(q, "\n") {
		if a, _, ok := strings.Cut(line, ":repository("); ok {
			cur = a
			continue
		}
		if a, _, ok := strings.Cut(line, ":pullRequests("); ok && data[cur] != nil {
			k := strings.TrimPrefix(cur, "r")
			o := vars["o"+k].(string)
			n := vars["n"+k].(string)
			h := vars["h"+strings.TrimPrefix(a, "b")].(string)
			data[cur][a] = map[string]any{"nodes": f.nodes(o, n, h)}
		}
	}
	b, _ := json.Marshal(data)
	if err := json.Unmarshal(b, resp); err != nil {
		return err
	}
	if f.err != nil {
		return f.err(vars)
	}
	return nil
}

func isGQL(err error) bool { var g *api.GraphQLError; return errors.As(err, &g) }

func node(state string, num int, owner, oid string) prNode {
	n := prNode{State: state, Number: num, HeadRefOid: oid}
	n.Owner = &struct {
		Login string `json:"login"`
	}{owner}
	return n
}

func TestBatching(t *testing.T) {
	var branches []string
	for i := range 250 {
		branches = append(branches, fmt.Sprintf("feat/b-%d \"quoted\"", i))
	}
	f := &fake{def: "main", nodes: func(o, n, b string) []prNode {
		var num int
		fmt.Sscanf(b, "feat/b-%d", &num)
		return []prNode{node("MERGED", num, o, "abc")}
	}}
	repos := []Repo{
		{Key: "/a", Owner: "me", Name: "a", Branches: branches[:150]},
		{Key: "/b", Owner: "me", Name: "b", Branches: branches[150:]},
	}
	res := Lookup(context.Background(), f, repos)
	if f.calls != 3 {
		t.Fatalf("calls = %d, want 3 (250 branches / 100)", f.calls)
	}
	for _, n := range f.aliases {
		if n > maxAliases {
			t.Fatalf("query with %d aliases", n)
		}
	}
	for i, b := range branches {
		key := "/a"
		if i >= 150 {
			key = "/b"
		}
		got := res[key].PRs[b]
		if got.State != row.PRMerged || got.Number != i || got.HeadOid != "abc" {
			t.Fatalf("%s %q = %+v", key, b, got)
		}
	}
	if res["/a"].Default != "main" || res["/b"].Default != "main" {
		t.Fatalf("defaults %q %q", res["/a"].Default, res["/b"].Default)
	}
}

func TestPick(t *testing.T) {
	cases := []struct {
		name  string
		nodes []prNode
		want  PR
	}{
		{"none", nil, PR{State: row.PRNone}},
		{"fork only", []prNode{node("OPEN", 9, "someone", "x")}, PR{State: row.PRNone}},
		{"null owner", []prNode{{State: "MERGED", Number: 3}}, PR{State: row.PRNone}},
		{"open beats newer merged", []prNode{node("MERGED", 5, "me", "m"), node("OPEN", 4, "Me", "o")}, PR{row.PROpen, 4, "o"}},
		{"newest when none open", []prNode{node("CLOSED", 7, "me", "c"), node("MERGED", 6, "me", "m")}, PR{row.PRClosed, 7, "c"}},
		{"fork open ignored", []prNode{node("OPEN", 8, "fork", "f"), node("MERGED", 2, "me", "m")}, PR{row.PRMerged, 2, "m"}},
	}
	for _, c := range cases {
		if got := pick(c.nodes, "me"); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	repos := []Repo{{Key: "/a", Owner: "me", Name: "a", Branches: []string{"x", "y"}},
		{Key: "/b", Owner: "me", Name: "gone", Branches: []string{"z"}}}
	nodes := func(o, n, b string) []prNode { return []prNode{node("OPEN", 1, o, "h")} }
	cases := []struct {
		name string
		err  error
		want map[string]string // branch → note ("" = PR known)
	}{
		{"offline", &url.Error{Op: "Post", URL: "https://api.github.com/graphql", Err: &net.OpError{Op: "dial", Err: errors.New("refused")}},
			map[string]string{"x": NoteOffline, "y": NoteOffline, "z": NoteOffline}},
		{"bad token", &api.HTTPError{StatusCode: 401, Message: "Bad credentials"},
			map[string]string{"x": NoteNoAuth, "y": NoteNoAuth, "z": NoteNoAuth}},
		{"server error", &api.HTTPError{StatusCode: 502},
			map[string]string{"x": NoteError, "y": NoteError, "z": NoteError}},
		{"partial", &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Path: []any{"r1"}}}},
			map[string]string{"x": "", "y": "", "z": NoteError}},
	}
	for _, c := range cases {
		f := &fake{nodes: nodes, nullRep: "gone", err: func(map[string]any) error { return c.err }}
		res := Lookup(context.Background(), f, repos)
		for b, want := range c.want {
			key := "/a"
			if b == "z" {
				key = "/b"
			}
			got := res[key].Notes[b]
			if got != want {
				t.Errorf("%s: %s note %q, want %q", c.name, b, got, want)
			}
			if _, known := res[key].PRs[b]; known != (want == "") {
				t.Errorf("%s: %s known=%v", c.name, b, known)
			}
		}
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := &fake{nodes: func(o, n, b string) []prNode { return nil }, err: func(map[string]any) error { return context.Canceled }}
	res := Lookup(ctx, f, []Repo{{Key: "/a", Owner: "me", Name: "a", Branches: []string{"x"}}})
	if len(res["/a"].Notes)+len(res["/a"].PRs) != 0 {
		t.Fatalf("cancelled lookup reported %+v", res["/a"])
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// A merged PR whose head isn't the local tip → Changed after merge.
func TestFetchChangedAfterMerge(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "remote", "add", "origin", "git@github.com:me/repo.git")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "base")
	git(t, dir, "switch", "-q", "-c", "feat")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "in PR")
	prHead := git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "after merge")
	tip := git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "switch", "-q", "-c", "same")
	git(t, dir, "switch", "-q", "-c", "missing")

	f := &fake{def: "main", nodes: func(o, n, b string) []prNode {
		switch b {
		case "feat":
			return []prNode{node("MERGED", 12, "me", prHead)}
		case "same":
			return []prNode{node("MERGED", 13, "me", tip)}
		case "missing":
			return []prNode{node("MERGED", 14, "me", strings.Repeat("ab", 20))}
		}
		return nil
	}}
	old := NewClient
	NewClient = func() (Doer, error) { return f, nil }
	defer func() { NewClient = old }()

	mk := func(b string) row.Row {
		return row.Row{Repo: "repo", RepoPath: dir, Branch: b, Head: tip, Default: "main", Ahead: 2, Unpushed: 0, Upstream: "refs/remotes/origin/" + b}
	}
	rows := []row.Row{mk("main"), mk("feat"), mk("same"), mk("missing"), {RepoPath: dir, Head: tip}}
	up := Fetch(context.Background(), rows)

	want := map[string]struct {
		newc   int
		status string
	}{"feat": {1, "Changed after merge"}, "same": {0, "Merged"}, "missing": {1, "Changed after merge"}}
	for b, w := range want {
		r := mk(b)
		f := up.Facts[Key(dir, b)]
		Apply(&r, f, row.DefaultProtected)
		if r.PRNewCommits != w.newc || r.Status != w.status {
			t.Errorf("%s: new=%d status=%q (%v), want %d %q", b, r.PRNewCommits, r.Status, r.Reasons, w.newc, w.status)
		}
	}
	if f := up.Facts[Key(dir, "main")]; f.PR != row.PRUnknown || f.Note != "" {
		t.Errorf("default branch fact %+v", f)
	}
	if len(up.Reread) != 0 {
		t.Errorf("unexpected reread %v", up.Reread)
	}
	// Tip moved since the lookup: PR facts don't apply.
	r := mk("same")
	r.Head = "different"
	Apply(&r, up.Facts[Key(dir, "same")], row.DefaultProtected)
	if r.PR != row.PRUnknown {
		t.Errorf("stale fact applied: %q", r.PR)
	}
}

func TestFetchNoAuthAndNoGitHub(t *testing.T) {
	gh := t.TempDir()
	git(t, gh, "init", "-q", "-b", "main")
	git(t, gh, "remote", "add", "origin", "https://github.com/me/r")
	other := t.TempDir()
	git(t, other, "init", "-q", "-b", "main")
	git(t, other, "remote", "add", "origin", "https://gitlab.com/me/r")

	old := NewClient
	NewClient = func() (Doer, error) { return nil, errors.New("authentication token not found for host github.com") }
	defer func() { NewClient = old }()
	up := Fetch(context.Background(), []row.Row{
		{RepoPath: gh, Branch: "feat", Default: "main"},
		{RepoPath: other, Branch: "feat", Default: "main"},
	})
	if !up.NoAuth || up.Facts[Key(gh, "feat")].Note != NoteNoAuth || up.Facts[Key(other, "feat")].Note != NoteNoGitHub {
		t.Fatalf("%+v", up)
	}
}

func TestFetchDefaultMismatchRereads(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "master")
	git(t, dir, "remote", "add", "origin", "git@github.com:me/repo.git")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "base")
	git(t, dir, "branch", "trunk")
	f := &fake{def: "trunk", nodes: func(o, n, b string) []prNode { return nil }}
	old := NewClient
	NewClient = func() (Doer, error) { return f, nil }
	defer func() { NewClient = old }()

	up := Fetch(context.Background(), []row.Row{{RepoPath: dir, Branch: "trunk", Default: "master"}})
	if DefaultHint(dir) != "trunk" {
		t.Fatalf("hint = %q", DefaultHint(dir))
	}
	// scan.DefaultHint isn't wired here (main does that), so just check a re-read happened.
	if _, ok := up.Reread[dir]; !ok {
		t.Fatal("repo not re-read")
	}
	if up2 := Fetch(context.Background(), []row.Row{{RepoPath: dir, Branch: "trunk", Default: "master"}}); len(up2.Reread) != 0 {
		t.Fatal("re-read twice for the same hint")
	}
}
