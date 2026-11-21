package row

// GlobMatch is the protected-branch matcher, shared with creator rules and
// ignore globs: `*` matches any run of characters, slashes included.
func GlobMatch(pattern, s string) bool { return globMatch(pattern, s) }
