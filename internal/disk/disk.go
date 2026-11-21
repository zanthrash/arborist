// Package disk measures worktree folders for the size column (spec §1).
package disk

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// Size is the disk space a folder uses: allocated blocks of every file and
// dir under root, symlinks not followed. Nested repos and worktrees (a
// subfolder holding a .git) are skipped, as they are rows of their own.
// Unreadable subfolders are skipped; only an unreadable root is an error.
// ponytail: hard links are counted once per link.
func Size(root string) (int64, error) {
	fi, err := os.Lstat(root)
	if err != nil {
		return 0, err
	}
	total := used(fi)
	if !fi.IsDir() {
		return total, nil
	}
	var walk func(dir string, top bool) error
	walk = func(dir string, top bool) error {
		es, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		if !top {
			for _, e := range es {
				if e.Name() == ".git" {
					return nil
				}
			}
		}
		for _, e := range es {
			info, err := e.Info()
			if err != nil {
				continue
			}
			total += used(info)
			if e.IsDir() {
				_ = walk(filepath.Join(dir, e.Name()), false)
			}
		}
		return nil
	}
	if err := walk(root, true); err != nil {
		return 0, err
	}
	return total, nil
}

func used(fi fs.FileInfo) int64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Blocks * 512
	}
	return fi.Size()
}
