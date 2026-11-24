//go:build !darwin

package clean

import "errors"

// Trash is macOS-only (spec: out of scope elsewhere).
func Trash(string) (string, error) { return "", errors.New("Trash needs macOS") }
