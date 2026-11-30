//go:build !darwin

package clean

import (
	"errors"
	"os"
)

// Trash is macOS-only (spec: out of scope elsewhere).
func Trash(string) (string, error) { return "", errors.New("Trash needs macOS") }

func renameExcl(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return os.ErrExist
	}
	return os.Rename(from, to)
}
