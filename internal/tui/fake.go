package tui

import (
	"time"

	"github.com/zanthrash/arborist/internal/row"
)

// FakeRows is placeholder data until the real scan lands (task 002).
func FakeRows() []row.Row {
	d := func(days int) time.Time { return time.Now().AddDate(0, 0, -days) }
	return []row.Row{
		{Repo: "arborist", Branch: "main", WorktreePath: "~/work/arborist", LastCommit: d(0),
			Status: "Protected", Bucket: row.Protected, Reasons: []string{"default branch"}},
		{Repo: "arborist", Branch: "feat/scan", WorktreePath: "~/work/arborist/.claude/worktrees/scan", Tool: "Claude Code",
			LastCommit: d(12), PR: "merged", PRNum: 14, SizeBytes: 220 << 20,
			Status: "Merged", Bucket: row.Cleanable, Reasons: []string{"PR #14 was merged"}},
		{Repo: "arborist", Branch: "spike/purego", LastCommit: d(40), Ahead: 3, SizeBytes: 0,
			Status: "Local only", Bucket: row.Review, Reasons: []string{"no PR, no upstream", "3 commits only here"}},
		{Repo: "auction-web", Branch: "fix/bid-race", WorktreePath: "~/.codex/worktrees/a1/auction-web", Tool: "Codex",
			LastCommit: d(3), Dirty: 2, PR: "open", PRNum: 812, SizeBytes: -1,
			Status: "Dirty", Bucket: row.Review, Reasons: []string{"2 uncommitted files", "PR #812 is still open"}},
		{Repo: "auction-web", Branch: "chore/deps", LastCommit: d(90),
			Status: "In default", Bucket: row.Cleanable, Reasons: []string{"every commit is already in main"}},
		{Repo: "dotfiles", Branch: "master", WorktreePath: "~/dotfiles", LastCommit: d(5),
			Status: "Protected", Bucket: row.Protected, Reasons: []string{"default branch"}},
	}
}
