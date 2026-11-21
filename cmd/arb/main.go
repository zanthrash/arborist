package main

import (
	"context"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/zanthrash/arborist/internal/cache"
	"github.com/zanthrash/arborist/internal/scan"
	"github.com/zanthrash/arborist/internal/tui"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := cache.Open(cache.Path(), scan.DefaultRoots())
	m := tui.NewLive(store.Rows(), func() <-chan scan.Result { return store.Refresh(ctx) }).
		WithSizeSink(store.SetSize)
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	_ = store.Save() // keep sizes measured after the scan finished
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
