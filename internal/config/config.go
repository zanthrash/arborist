// Package config loads the optional ~/.config/arborist/config.toml (spec §10).
// Every key has a default; no file means all defaults.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/zanthrash/arborist/internal/row"
	"github.com/zanthrash/arborist/internal/scan"
)

type CreatorRule struct {
	Path string `toml:"path"`
	Tool string `toml:"tool"`
}

// Config is the file's contents with defaults filled. Paths in Roots and
// Ignore have `~` expanded after Load.
type Config struct {
	Roots             []string      `toml:"roots"`
	Ignore            []string      `toml:"ignore"`
	ProtectedBranches []string      `toml:"protected_branches"`
	CreatorRules      []CreatorRule `toml:"creator_rules"`
	DeleteRemote      bool          `toml:"delete_remote"`
}

// Default is the config with no file.
func Default() Config {
	return Config{
		Roots:             []string{"~", "~/Library/Application Support/tuios/worktrees"},
		Ignore:            []string{},
		ProtectedBranches: slices.Clone(row.DefaultProtected),
		CreatorRules:      []CreatorRule{},
	}
}

// Path is $ARBORIST_CONFIG if set, else ~/.config/arborist/config.toml.
func Path() string {
	if p := os.Getenv("ARBORIST_CONFIG"); p != "" {
		return p
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".config", "arborist", "config.toml")
}

// Load reads path. A missing file gives Default(); a bad file (syntax,
// wrong type, unknown key, empty rule) gives an error that names it.
func Load(path string) (Config, error) {
	c := Default()
	md, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return finish(Default()), nil
	}
	if err != nil {
		return c, fmt.Errorf("config %s: %w", path, err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		return c, fmt.Errorf("config %s: unknown key(s): %s (allowed: roots, ignore, protected_branches, creator_rules, delete_remote)",
			path, strings.Join(keys, ", "))
	}
	if len(c.Roots) == 0 {
		return c, fmt.Errorf("config %s: roots is empty; leave it out to use the default", path)
	}
	for i, r := range c.CreatorRules {
		if r.Path == "" || r.Tool == "" {
			return c, fmt.Errorf("config %s: creator_rules[%d] needs both path and tool", path, i)
		}
	}
	return finish(c), nil
}

func finish(c Config) Config {
	for i, r := range c.Roots {
		c.Roots[i] = filepath.Clean(scan.Expand(r))
	}
	for i, g := range c.Ignore {
		c.Ignore[i] = scan.Expand(g)
	}
	return c
}

// Apply hands the config to the scanner. Call before the first scan.
func (c Config) Apply() {
	scan.Protected = c.ProtectedBranches
	scan.Ignore = c.Ignore
	scan.CreatorRules = make([]scan.CreatorRule, len(c.CreatorRules))
	for i, r := range c.CreatorRules {
		scan.CreatorRules[i] = scan.CreatorRule{Path: r.Path, Tool: r.Tool}
	}
}

// CacheKey changes whenever a key that shapes cached rows changes, so the
// scan cache is dropped instead of showing stale tags or statuses. Roots
// are compared by the cache already.
func (c Config) CacheKey() string {
	b, _ := json.Marshal([]any{c.Ignore, c.ProtectedBranches, c.CreatorRules})
	return string(b)
}
