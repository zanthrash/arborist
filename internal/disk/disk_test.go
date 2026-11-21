package disk

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSize(t *testing.T) {
	root := t.TempDir()
	write := func(rel string, n int) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".git", 40)           // linked worktree's .git file: counted
	write("a.bin", 100_000)     // counted
	write("sub/b.bin", 200_000) // counted
	write("nested/.git", 40)    // nested worktree: whole folder skipped
	write("nested/big.bin", 5<<20)
	if err := os.Symlink("/usr", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}

	n, err := Size(root)
	if err != nil {
		t.Fatal(err)
	}
	if n < 300_000 || n > 1<<20 {
		t.Fatalf("size = %d, want ~300 KB (nested worktree and symlink target skipped)", n)
	}

	if _, err := Size(filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing root should error")
	}
}
