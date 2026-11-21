package row

// StatusRank orders statuses worst first (0 = Protected). Unknown statuses
// sort last.
func StatusRank(status string) int {
	if i, ok := rank[status]; ok {
		return i
	}
	return len(statuses)
}
