package gh

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

// Fact is one branch's PR facts, ready to fold into its row.
type Fact struct {
	PR         string // row.PR*; PRUnknown when Note says why
	Num        int
	NewCommits int    // merged PR: local commits after its head
	Tip        string // row.Head the facts were worked out for
	Note       string // NoteOffline/NoteNoAuth/NoteError/NoteNoGitHub, or "" (not looked up)
}

// NoteNoGitHub: origin isn't on github.com, so there's no PR state to get.
const NoteNoGitHub = "no GitHub"

// Update is one Fetch's outcome.
type Update struct {
	Facts   map[string]Fact      // by Key(repoPath, branch)
	Reread  map[string][]row.Row // repos re-read because GitHub's default branch differs
	NoAuth  bool
	Offline bool
	Took    time.Duration
}

func Key(repoPath, branch string) string { return repoPath + "\x00" + branch }

// NewClient builds the GraphQL client from gh's auth (GH_TOKEN, config,
// keyring via `gh auth token`). Tests swap it for a fake.
var NewClient = func() (Doer, error) { return api.DefaultGraphQLClient() }

var (
	hints sync.Map // root → GitHub's default branch name
	tried sync.Map // root+"\x00"+default → already re-read once this run
)

// DefaultHint is GitHub's default branch for a repo root, for scan.DefaultHint.
func DefaultHint(root string) string {
	v, _ := hints.Load(root)
	s, _ := v.(string)
	return s
}

// Fetch looks up PR state for every branch row. Slow (git + network):
// call it from a tea.Cmd, never from Update.
func Fetch(ctx context.Context, rows []row.Row) Update {
	t0 := time.Now()
	up := Update{Facts: map[string]Fact{}, Reread: map[string][]row.Row{}}
	byRepo := map[string][]row.Row{}
	var roots []string
	for _, r := range rows {
		if r.Branch == "" {
			continue // detached: no PR to find
		}
		if _, ok := byRepo[r.RepoPath]; !ok {
			roots = append(roots, r.RepoPath)
		}
		byRepo[r.RepoPath] = append(byRepo[r.RepoPath], r)
	}

	// origin → owner/name, one git call per repo, in parallel under scan's NumCPU cap.
	repos := make([]Repo, len(roots))
	var wg sync.WaitGroup
	for i, root := range roots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			repos[i].Key = root
			out, err := scan.Git(ctx, root, "config", "--get", "remote.origin.url")
			if err == nil {
				repos[i].Owner, repos[i].Name, _ = ParseRemote(string(out))
			}
		}()
	}
	wg.Wait()

	var gh []Repo
	for _, rp := range repos {
		rs := byRepo[rp.Key]
		for _, r := range rs {
			switch {
			case rp.Owner == "":
				up.Facts[Key(r.RepoPath, r.Branch)] = Fact{Tip: r.Head, Note: NoteNoGitHub}
			case r.Branch == r.Default: // always Protected; its PRs are fork noise
				up.Facts[Key(r.RepoPath, r.Branch)] = Fact{Tip: r.Head}
			default:
				rp.Branches = append(rp.Branches, r.Branch)
			}
		}
		if len(rp.Branches) > 0 {
			gh = append(gh, rp)
		}
	}
	if len(gh) == 0 {
		up.Took = time.Since(t0)
		return up
	}

	c, err := NewClient()
	if err != nil { // no token anywhere
		up.NoAuth = true
		for _, rp := range gh {
			for _, b := range rp.Branches {
				r := findRow(byRepo[rp.Key], b)
				up.Facts[Key(rp.Key, b)] = Fact{Tip: r.Head, Note: NoteNoAuth}
			}
		}
		up.Took = time.Since(t0)
		return up
	}
	res := Lookup(ctx, c, gh)

	var mu sync.Mutex
	for _, rp := range gh {
		rr := res[rp.Key]
		for _, b := range rp.Branches {
			r := findRow(byRepo[rp.Key], b)
			f := Fact{Tip: r.Head, Note: rr.Notes[b]}
			switch f.Note {
			case NoteNoAuth:
				up.NoAuth = true
			case NoteOffline:
				up.Offline = true
			}
			if pr, ok := rr.PRs[b]; ok {
				f.PR, f.Num = pr.State, pr.Number
				if pr.State == row.PRMerged && pr.HeadOid != r.Head {
					wg.Add(1)
					go func() {
						defer wg.Done()
						f.NewCommits = NewCommits(ctx, rp.Key, b, pr.HeadOid)
						mu.Lock()
						up.Facts[Key(rp.Key, b)] = f
						mu.Unlock()
					}()
					continue
				}
			}
			mu.Lock()
			up.Facts[Key(rp.Key, b)] = f
			mu.Unlock()
		}
		// GitHub's default wins over origin/HEAD (spec §4): re-read the repo once with the hint.
		// ponytail: hints live in memory only and re-read rows skip the cache file, so each launch
		// paints the origin/HEAD verdict first and re-reads after the first PR lookup.
		if old := byRepo[rp.Key][0].Default; rr.Default != "" && rr.Default != old {
			hints.Store(rp.Key, rr.Default)
			if _, done := tried.LoadOrStore(rp.Key+"\x00"+rr.Default, true); !done {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if rs, err := scan.ReadRepo(ctx, rp.Key); err == nil {
						mu.Lock()
						up.Reread[rp.Key] = rs
						mu.Unlock()
					}
				}()
			}
		}
	}
	wg.Wait()
	up.Took = time.Since(t0)
	return up
}

func findRow(rs []row.Row, branch string) row.Row {
	for _, r := range rs {
		if r.Branch == branch {
			return r
		}
	}
	return row.Row{}
}

// NewCommits counts local commits on branch after a merged PR's head.
// If git can't tell (headOid not fetched locally), it says 1: unsafe to call merged.
func NewCommits(ctx context.Context, root, branch, headOid string) int {
	if headOid == "" {
		return 1
	}
	out, err := scan.Git(ctx, root, "rev-list", "--count", headOid+"..refs/heads/"+branch, "--")
	if err != nil {
		return 1
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 1
	}
	return n
}

// Apply folds a fact into a row and re-classifies it. A fact worked out for
// another tip only keeps its note: the PR may not cover the new commits.
func Apply(r *row.Row, f Fact, protected []string) {
	r.PR, r.PRNum, r.PRNewCommits = row.PRUnknown, 0, 0
	if f.Tip == r.Head {
		r.PR, r.PRNum, r.PRNewCommits = f.PR, f.Num, f.NewCommits
	}
	row.Classify(r, protected)
}
