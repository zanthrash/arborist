// Package cache keeps the last scan as JSON so the next launch paints at
// once, then refreshes in the background (spec §2). Display only: cleanup
// must re-verify live.
package cache

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

const version = 3 // 2: merge facts + statuses (task 005); 3: creator tags (task 008)

// Key is the config fingerprint (config.CacheKey). A cache saved under
// another key is dropped, like one for other roots. Set before Open.
var Key string

type Repo struct {
	FP   scan.FP   `json:"fp"`
	Rows []row.Row `json:"rows"`
}

type File struct {
	Version    int             `json:"version"`
	ScannedAt  time.Time       `json:"scannedAt"`
	Roots      []string        `json:"roots"`
	Key        string          `json:"key,omitempty"`
	Unreadable int             `json:"unreadable"`
	Repos      map[string]Repo `json:"repos"` // keyed by main worktree path
}

// Path is ~/Library/Caches/arborist/scan-v1.json.
func Path() string {
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "arborist", "scan-v1.json")
}

// Load returns the cached scan, or an empty one if the file is missing,
// unreadable, another version, or for other roots.
func Load(path string, roots []string) *File {
	empty := &File{Version: version, Roots: roots, Key: Key, Repos: map[string]Repo{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return empty
	}
	var f File
	if json.Unmarshal(b, &f) != nil || f.Version != version || f.Key != Key || !slices.Equal(f.Roots, roots) || f.Repos == nil {
		return empty
	}
	return &f
}

// Save writes atomically: temp file in the same dir, then rename.
func (f *File) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".scan-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Rows returns every cached row, grouped by repo in path order.
func (f *File) Rows() []row.Row {
	roots := make([]string, 0, len(f.Repos))
	for r := range f.Repos {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	var out []row.Row
	for _, r := range roots {
		out = append(out, f.Repos[r].Rows...)
	}
	return out
}

// Apply folds one scan result into the cache.
func (f *File) Apply(r scan.Result) {
	switch {
	case r.Done:
		f.ScannedAt, f.Unreadable = time.Now(), r.Unreadable
	case r.Gone:
		delete(f.Repos, r.RepoPath)
	case r.Err == nil: // on error keep the old entry; its stale FP forces a retry next time
		f.Repos[r.RepoPath] = Repo{FP: r.FP, Rows: r.Rows}
	}
}

// Store owns the cache file for one run of the app.
type Store struct {
	path  string
	roots []string
	mu    sync.Mutex
	f     *File
}

func Open(path string, roots []string) *Store {
	return &Store{path: path, roots: roots, f: Load(path, roots)}
}

func (s *Store) Rows() []row.Row {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Rows()
}

// Refresh runs a scan against the cached fingerprints, passing each result
// through and saving the cache when the scan is done.
func (s *Store) Refresh(ctx context.Context) <-chan scan.Result {
	s.mu.Lock()
	known := make(map[string]scan.FP, len(s.f.Repos))
	for p, r := range s.f.Repos {
		known[p] = r.FP
	}
	s.mu.Unlock()

	in := scan.Run(ctx, s.roots, known)
	out := make(chan scan.Result, 64)
	go func() {
		defer close(out)
		for r := range in {
			s.mu.Lock()
			s.f.Apply(r)
			if r.Done && s.path != "" { // ponytail: saved only on Done; quitting mid-scan keeps the old cache
				_ = s.f.Save(s.path) // it's a cache: a failed write just means a slower next launch
			}
			s.mu.Unlock()
			select {
			case out <- r:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}
