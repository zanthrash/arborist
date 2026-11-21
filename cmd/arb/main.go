package main

import (
	"context"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/cache"
	"github.com/zanthrash/arborist/internal/gh"
	"github.com/zanthrash/arborist/internal/scan"
	"github.com/zanthrash/arborist/internal/tui"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scan.DefaultHint = gh.DefaultHint // GitHub's defaultBranchRef beats origin/HEAD
	store := cache.Open(cache.Path(), scan.DefaultRoots())
	m := tui.NewLive(store.Rows(), func() <-chan scan.Result { return store.Refresh(ctx) }).
		WithPRs(tui.GitHubPRs(ctx))
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
