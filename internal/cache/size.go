package cache

// SetSize records a worktree folder's measured size on its cached row, so
// the next launch shows it without re-walking. Safe from any goroutine.
// A later scan that re-reads the repo replaces the row (size unknown again).
func (s *Store) SetSize(repoPath, worktree string, n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.f.Repos[repoPath].Rows {
		if r.WorktreePath == worktree {
			s.f.Repos[repoPath].Rows[i].SizeBytes = n
		}
	}
}

// Save writes the cache now (e.g. on quit, to keep sizes measured after the
// scan finished).
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return nil
	}
	return s.f.Save(s.path)
}
