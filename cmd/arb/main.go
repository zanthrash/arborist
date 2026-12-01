package main

import (
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/cache"
	"github.com/zanthrash/arborist/internal/clean"
	"github.com/zanthrash/arborist/internal/config"
	"github.com/zanthrash/arborist/internal/gh"
	"github.com/zanthrash/arborist/internal/scan"
	"github.com/zanthrash/arborist/internal/tui"
)

// version is set by GoReleaser (-X main.version=…); `go install` builds read it from build info.
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v":
			if bi, ok := debug.ReadBuildInfo(); ok && version == "dev" && bi.Main.Version != "" {
				version = bi.Main.Version
			}
			fmt.Println("arb", version)
			return
		default:
			fmt.Fprintln(os.Stderr, "usage: arb [--version]\nRun with no arguments to open the TUI. Docs: https://github.com/zanthrash/arborist")
			os.Exit(2)
		}
	}
	cfg, err := config.Load(config.Path())
	if err != nil {
		fmt.Fprintln(os.Stderr, "arb:", err)
		os.Exit(2)
	}
	cfg.Apply()
	cache.Key = cfg.CacheKey()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Undo is kept 30 days; drop older log lines and the refs they kept.
	// Cheap when nothing expired (one small file read), so done before the UI.
	_ = clean.Prune(ctx, time.Now())
	scan.DefaultHint = gh.DefaultHint // GitHub's defaultBranchRef beats origin/HEAD
	store := cache.Open(cache.Path(), cfg.Roots)
	m := tui.NewLive(store.Rows(), func() <-chan scan.Result { return store.Refresh(ctx) }).
		WithPRs(tui.GitHubPRs(ctx)).
		WithSizeSink(store.SetSize).
		WithDeleteRemote(cfg.DeleteRemote)
	_, err = tea.NewProgram(m, tea.WithAltScreen()).Run()
	_ = store.Save() // keep sizes measured after the scan finished
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
