package gh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/zanthrash/arborist/internal/row"
)

// Doer is the part of go-gh's *api.GraphQLClient we use; tests pass a fake.
type Doer interface {
	DoWithContext(ctx context.Context, query string, variables map[string]any, response any) error
}

const (
	maxAliases   = 100 // branch aliases per query; RESOURCE_LIMITS_EXCEEDED shows up near ~480
	prsPerBranch = 5   // newest N PRs per head name; forks reuse names, the owner filter drops them
	parallel     = 4   // queries in flight
)

// Why a branch's PR state is unknown (Result notes).
const (
	NoteOffline = "offline"
	NoteNoAuth  = "no auth"
	NoteError   = "error" // the API answered, but not for this branch
)

// Repo is one GitHub repo and the local branch names to look up.
type Repo struct {
	Key         string // caller's id (repo root)
	Owner, Name string
	Branches    []string
}

// PR is the chosen PR for one branch. State is a row.PR* value.
type PR struct {
	State   string
	Number  int
	HeadOid string
}

// RepoResult is what came back for one Repo. A branch is in PRs (PRNone
// when it has no PR) or in Notes (unknown, and why).
type RepoResult struct {
	Default string // GitHub's default branch; "" unknown
	PRs     map[string]PR
	Notes   map[string]string
}

// Lookup asks GitHub for every branch of every repo. It never fails as a
// whole: unanswered branches get a note and the rest is still used.
func Lookup(ctx context.Context, c Doer, repos []Repo) map[string]*RepoResult {
	out := map[string]*RepoResult{}
	for _, r := range repos {
		out[r.Key] = &RepoResult{PRs: map[string]PR{}, Notes: map[string]string{}}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallel)
	for _, ch := range chunks(repos) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-slots }()
			runChunk(ctx, c, repos, ch, out, &mu)
		}()
	}
	wg.Wait()
	return out
}

type item struct {
	repo   int // index into repos
	branch string
}

// chunks splits all branches into groups of ≤maxAliases, keeping repo order.
// A repo may span two chunks.
func chunks(repos []Repo) [][]item {
	var out [][]item
	var cur []item
	for i, r := range repos {
		for _, b := range r.Branches {
			if len(cur) == maxAliases {
				out, cur = append(out, cur), nil
			}
			cur = append(cur, item{i, b})
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// buildQuery makes one aliased query: r<k> per repo, b<j> per branch.
// Every user string goes in as a variable, never into the query text.
func buildQuery(repos []Repo, items []item) (q string, vars map[string]any, repoAlias map[int]string, branchAlias []string) {
	vars = map[string]any{}
	repoAlias = map[int]string{}
	var decl, body strings.Builder
	open := -1
	for j, it := range items {
		if it.repo != open {
			if open >= 0 {
				body.WriteString("}\n")
			}
			k := len(repoAlias)
			a := fmt.Sprintf("r%d", k)
			repoAlias[it.repo], open = a, it.repo
			vars[fmt.Sprintf("o%d", k)], vars[fmt.Sprintf("n%d", k)] = repos[it.repo].Owner, repos[it.repo].Name
			fmt.Fprintf(&decl, "$o%d:String!,$n%d:String!,", k, k)
			fmt.Fprintf(&body, "%s:repository(owner:$o%d,name:$n%d){defaultBranchRef{name}\n", a, k, k)
		}
		b := fmt.Sprintf("b%d", j)
		branchAlias = append(branchAlias, b)
		vars[fmt.Sprintf("h%d", j)] = it.branch
		fmt.Fprintf(&decl, "$h%d:String!,", j)
		fmt.Fprintf(&body, "%s:pullRequests(headRefName:$h%d,first:%d,orderBy:{field:CREATED_AT,direction:DESC}){nodes{state number headRefOid headRepositoryOwner{login}}}\n", b, j, prsPerBranch)
	}
	if open >= 0 {
		body.WriteString("}\n")
	}
	return "query(" + strings.TrimSuffix(decl.String(), ",") + "){\n" + body.String() + "}", vars, repoAlias, branchAlias
}

type prNode struct {
	State      string `json:"state"`
	Number     int    `json:"number"`
	HeadRefOid string `json:"headRefOid"`
	Owner      *struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
}

func runChunk(ctx context.Context, c Doer, repos []Repo, items []item, out map[string]*RepoResult, mu *sync.Mutex) {
	q, vars, repoAlias, branchAlias := buildQuery(repos, items)
	var data map[string]map[string]json.RawMessage
	err := c.DoWithContext(ctx, q, vars, &data)
	if ctx.Err() != nil {
		return // cancelled: report nothing rather than "offline"
	}
	// Whole-request failure: every branch in the chunk gets the same note.
	note := ""
	var gqlErr *api.GraphQLError
	var httpErr *api.HTTPError
	switch {
	case err == nil, errors.As(err, &gqlErr): // partial data is still data
	case errors.As(err, &httpErr) && httpErr.StatusCode == 401:
		note = NoteNoAuth
	case isNetErr(err):
		note = NoteOffline
	default:
		note = NoteError
	}

	mu.Lock()
	defer mu.Unlock()
	for j, it := range items {
		r := repos[it.repo]
		res := out[r.Key]
		if note != "" {
			res.Notes[it.branch] = note
			continue
		}
		rd := data[repoAlias[it.repo]] // nil: repo not found / no access / resource limit
		if def := defaultName(rd["defaultBranchRef"]); def != "" {
			res.Default = def
		}
		var conn struct{ Nodes []prNode }
		if raw := rd[branchAlias[j]]; raw == nil || json.Unmarshal(raw, &conn) != nil || string(raw) == "null" {
			res.Notes[it.branch] = NoteError
			continue
		}
		// ponytail: RESOURCE_LIMITS_EXCEEDED isn't halved and retried; those branches just stay unknown.
		res.PRs[it.branch] = pick(conn.Nodes, r.Owner)
	}
}

func defaultName(raw json.RawMessage) string {
	var d struct{ Name string }
	if raw != nil && json.Unmarshal(raw, &d) == nil {
		return d.Name
	}
	return ""
}

// pick keeps PRs pushed from the repo owner's branch (forks reuse names
// like "patch-1"), then takes an open one, else the newest (nodes are newest first).
func pick(nodes []prNode, owner string) PR {
	var best *prNode
	for i, n := range nodes {
		if n.Owner == nil || !strings.EqualFold(n.Owner.Login, owner) {
			continue
		}
		if n.State == "OPEN" {
			best = &nodes[i]
			break
		}
		if best == nil {
			best = &nodes[i]
		}
	}
	if best == nil {
		return PR{State: row.PRNone}
	}
	st := map[string]string{"OPEN": row.PROpen, "MERGED": row.PRMerged, "CLOSED": row.PRClosed}[best.State]
	return PR{State: st, Number: best.Number, HeadOid: best.HeadRefOid}
}

// isNetErr: the request never got an HTTP answer (offline, DNS, timeout).
func isNetErr(err error) bool {
	var ue *url.Error
	var ne net.Error
	return errors.As(err, &ue) || errors.As(err, &ne)
}
