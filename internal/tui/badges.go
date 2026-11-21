package tui

import (
	"fmt"
	"strings"

	"github.com/zanthrash/arborist/internal/row"
)

// badges is the compact git-status cell in the items pane: "◉ ~2 ↑3" =
// in use, 2 dirty files, 3 unpushed commits. Empty when none apply.
func badges(r row.Row) string {
	var b []string
	if r.InUse {
		b = append(b, "◉") // a process is inside the worktree
	}
	if r.Dirty > 0 {
		b = append(b, fmt.Sprintf("~%d", r.Dirty))
	}
	if r.Unpushed > 0 {
		b = append(b, fmt.Sprintf("↑%d", r.Unpushed))
	}
	return strings.Join(b, " ")
}

// touched is the worktree folder's age; "—" for branch-only rows.
func touched(r *row.Row) string {
	if r.LastTouched.IsZero() {
		return dim.Render("—")
	}
	return age(r.LastTouched) + " ago"
}

func count(n int, unit string) string {
	switch n {
	case 0:
		return dim.Render("none")
	case 1:
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// vsDefault is "2 ahead · 1 behind main"; dimmed when no default was found.
func vsDefault(r *row.Row) string {
	if r.Default == "" {
		return dim.Render("unknown default branch")
	}
	return fmt.Sprintf("%d ahead · %d behind %s", r.Ahead, r.Behind, r.Default)
}
