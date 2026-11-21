package scan

import "context"

// Git runs one read-only git command in dir under the shared NumCPU cap
// (for other packages, e.g. gh's rev-list counts).
func Git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return git(ctx, dir, args...)
}
