// Package scan finds repos under the scan roots and reads their branches and
// worktrees from git (spec §2).
package scan

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/charlievieth/fastwalk"
)

// skipNames are dir names never descended into, anywhere.
var skipNames = map[string]bool{}

func init() {
	for _, n := range strings.Fields(`node_modules .Trash .cache .npm .pnpm-store .yarn .gradle .m2 .cargo
		.rustup .bun .venv venv __pycache__ .next .nuxt .turbo .nx DerivedData Pods .terraform target dist
		build .tox .mypy_cache .pytest_cache .gem .cocoapods .swiftpm .docker .orbstack`) {
		skipNames[n] = true
	}
}

// skipHomePaths are skipped relative to $HOME: heavy media, Library, and
// tool-managed clones (nvim plugins, Go mod cache, editor extensions…).
var skipHomePaths = []string{
	"Library", "Movies", "Music", "Pictures", ".local/state", ".local/share", "go/pkg",
	".cursor/plugins", ".cursor/extensions", ".claude/plugins", ".vscode/extensions", ".windsurf/extensions",
}

// DefaultRoots: home plus the TUIOS worktree folder (it lives inside the skipped ~/Library).
func DefaultRoots() []string {
	h, _ := os.UserHomeDir()
	return []string{h, filepath.Join(h, "Library/Application Support/tuios/worktrees")}
}

type walker struct {
	skipPaths  map[string]bool
	mounts     map[string]bool
	onRepo     func(root string)
	full       bool
	unreadable atomic.Int64
	seen       sync.Map
}

// FastPass walks roots without descending into repos ("stop at repo",
// ~0.35 s for all of home) and calls onRepo once per main repo root, from
// many goroutines. Returns the number of folders it could not read.
func FastPass(roots []string, onRepo func(root string)) int { return Walk(roots, false, onRepo) }

// Walk is FastPass, or with full set, the full walk (spec §2): it also
// descends into repo and worktree trees, so nested repos are found (~3 s).
// ponytail: no per-dir entry cap; add fastwalk.ErrSkipFiles past ~50k entries if a huge flat dir shows up outside the skip list.
func Walk(roots []string, full bool, onRepo func(root string)) int {
	home, _ := os.UserHomeDir()
	w := &walker{skipPaths: map[string]bool{}, mounts: mountPoints(), onRepo: onRepo, full: full}
	for _, p := range skipHomePaths {
		w.skipPaths[filepath.Join(home, p)] = true
	}
	conf := fastwalk.DefaultConfig.Copy()
	for _, root := range roots {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		_ = fastwalk.Walk(conf, root, func(path string, d fs.DirEntry, err error) error {
			return w.visit(root, path, d, err)
		})
	}
	return int(w.unreadable.Load())
}

func (w *walker) visit(root, path string, d fs.DirEntry, err error) error {
	if err != nil {
		if os.IsPermission(err) {
			w.unreadable.Add(1)
		}
		return nil // ENOENT races etc.: keep going
	}
	if !d.IsDir() { // files and symlinks: never followed
		return nil
	}
	if path != root && (skipNames[d.Name()] || w.skipPaths[path] || w.mounts[path] || d.Name() == ".git" || ignored(path)) {
		return fastwalk.SkipDir
	}
	gitPath := filepath.Join(path, ".git")
	fi, err := os.Lstat(gitPath)
	if err != nil {
		return nil
	}
	if fi.IsDir() {
		w.repo(path)
		return w.stop()
	}
	if fi.Mode().IsRegular() {
		// Linked worktree or submodule. A worktree's main repo may sit outside
		// the roots, so resolve it; submodules are hidden.
		if main := mainRepoOf(gitPath); main != "" {
			w.repo(main)
		}
		return w.stop()
	}
	return nil
}

// stop: the fast pass stops at a repo; the full walk keeps going.
func (w *walker) stop() error {
	if w.full {
		return nil
	}
	return fastwalk.SkipDir
}

func (w *walker) repo(root string) {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	if _, dup := w.seen.LoadOrStore(root, true); !dup {
		w.onRepo(root)
	}
}

// mainRepoOf reads a `.git` file. For a linked worktree ("gitdir: X" where X
// has a commondir) it returns the main repo's working dir; otherwise "".
func mainRepoOf(gitFile string) string {
	b, err := os.ReadFile(gitFile)
	if err != nil || !bytes.HasPrefix(b, []byte("gitdir: ")) {
		return ""
	}
	gd := strings.TrimSpace(string(b[len("gitdir: "):]))
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(filepath.Dir(gitFile), gd)
	}
	cd, err := os.ReadFile(filepath.Join(gd, "commondir"))
	if err != nil {
		return "" // submodule
	}
	common := strings.TrimSpace(string(cd))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gd, common)
	}
	common = filepath.Clean(common)
	if filepath.Base(common) != ".git" {
		return "" // bare repo: no working dir to show
	}
	return filepath.Dir(common)
}

// mountPoints returns every mount except the system/data volumes, so the
// walk never wanders into NFS (~/OrbStack), fskit, or disk images.
func mountPoints() map[string]bool {
	out := map[string]bool{}
	n, err := syscall.Getfsstat(nil, 1 /* MNT_WAIT */)
	if err != nil || n == 0 {
		return out
	}
	buf := make([]syscall.Statfs_t, n)
	if n, err = syscall.Getfsstat(buf, 2 /* MNT_NOWAIT */); err != nil {
		return out
	}
	for _, s := range buf[:n] {
		p := cstr(s.Mntonname[:])
		if p != "/" && p != "/System/Volumes/Data" {
			out[p] = true
		}
	}
	return out
}

func cstr(b []int8) string {
	s := make([]byte, 0, len(b))
	for _, c := range b {
		if c == 0 {
			break
		}
		s = append(s, byte(c))
	}
	return string(s)
}
