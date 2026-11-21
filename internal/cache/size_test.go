package cache

import (
	"path/filepath"
	"testing"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

func TestSetSizePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan.json")
	roots := []string{"/r"}
	s := Open(path, roots)
	s.f.Apply(scan.Result{RepoPath: "/r/a", Rows: []row.Row{
		{RepoPath: "/r/a", Branch: "main", WorktreePath: "/r/a"},
		{RepoPath: "/r/a", Branch: "x", WorktreePath: "/wt/x"},
	}})
	s.SetSize("/r/a", "/wt/x", 4096)
	s.SetSize("/r/gone", "/wt/y", 1) // unknown repo: no-op
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	rows := Open(path, roots).Rows()
	if len(rows) != 2 || rows[1].SizeBytes != 4096 || rows[0].SizeBytes != 0 {
		t.Fatalf("rows = %+v", rows)
	}
}
