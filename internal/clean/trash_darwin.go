package clean

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/sys/unix"
)

var loadFoundation = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation",
		purego.RTLD_GLOBAL|purego.RTLD_NOW)
	return err
})

// Trash moves path to the macOS Trash with NSFileManager (no FDA, no prompt)
// and returns where it actually landed: macOS renames on collision, so the
// returned path is the only correct one (spec §8). Falls back to a rename
// into ~/.Trash (no Finder "Put Back", same volume only).
func Trash(path string) (string, error) {
	if err := loadFoundation(); err == nil {
		if out, err := nsTrash(path); err == nil {
			return out, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dst := filepath.Join(home, ".Trash", fmt.Sprintf("%s %s", filepath.Base(path), time.Now().Format("15-04-05.000")))
	if err := os.Rename(path, dst); err != nil {
		return "", fmt.Errorf("move to Trash: %w", err)
	}
	return dst, nil
}

func nsTrash(path string) (string, error) {
	sel := objc.RegisterName
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))

	cs := append([]byte(path), 0)
	ns := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), unsafe.Pointer(&cs[0]))
	url := objc.ID(objc.GetClass("NSURL")).Send(sel("fileURLWithPath:"), ns)
	fm := objc.ID(objc.GetClass("NSFileManager")).Send(sel("defaultManager"))

	var out, nserr objc.ID
	if !objc.Send[bool](fm, sel("trashItemAtURL:resultingItemURL:error:"), url, unsafe.Pointer(&out), unsafe.Pointer(&nserr)) {
		msg := "unknown error"
		if nserr != 0 {
			msg = goString(nserr.Send(sel("localizedDescription")))
		}
		return "", fmt.Errorf("trash %s: %s", path, msg)
	}
	if out == 0 {
		return "", fmt.Errorf("trash %s: no resulting path", path)
	}
	return goString(out.Send(sel("path"))), nil
}

func goString(ns objc.ID) string {
	p := objc.Send[*byte](ns, objc.RegisterName("UTF8String"))
	if p == nil {
		return ""
	}
	var b []byte
	for ; *p != 0; p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1)) {
		b = append(b, *p)
	}
	return string(b)
}

// renameExcl moves from → to but never replaces anything at to (closes the
// check-then-move race on undo).
func renameExcl(from, to string) error { return unix.RenamexNp(from, to, unix.RENAME_EXCL) }
