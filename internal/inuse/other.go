//go:build !darwin

package inuse

import (
	"errors"
	"time"
)

// ponytail: arborist is macOS-only; elsewhere every check goes through lsof.
var errNoLibproc = errors.New("libproc is macOS-only")

func libprocCwds() (map[int32]string, error)              { return nil, errNoLibproc }
func libprocOpenFiles(func(pid int32, path string)) error { return errNoLibproc }

func procInfo(int32) (string, int32, time.Time, bool) { return "", 0, time.Time{}, false }
