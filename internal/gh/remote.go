// Package gh looks up PR state for local branches on GitHub with one
// batched GraphQL query per ≤100 branches (spec §4).
package gh

import (
	"net/url"
	"strings"
)

// ParseRemote returns the GitHub owner and repo name of a remote URL:
// https://github.com/o/n(.git), git@github.com:o/n(.git), ssh://git@github.com/o/n,
// git://github.com/o/n. ok is false for any other host.
// ponytail: ssh host aliases (git@github-work:o/n) and GHES hosts are skipped (no PR state).
func ParseRemote(raw string) (owner, name string, ok bool) {
	raw = strings.TrimSpace(raw)
	var host, path string
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" && u.Host != "" {
		host, path = u.Hostname(), u.Path
	} else if at, rest, found := strings.Cut(raw, "@"); found && !strings.Contains(at, "/") {
		host, path, found = strings.Cut(rest, ":") // scp-like: user@host:o/n
		if !found {
			return "", "", false
		}
	} else {
		return "", "", false
	}
	if h := strings.ToLower(host); h != "github.com" && h != "ssh.github.com" && h != "www.github.com" {
		return "", "", false
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	owner, name, found := strings.Cut(path, "/")
	if !found || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", "", false
	}
	return owner, name, true
}
