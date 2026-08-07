package main

import (
	"net/url"
	"strings"
)

// isInScope reports whether target falls under base's host and path prefix.
//
// The base path is treated as a directory prefix: a base of "/test" matches
// "/test" itself and anything under "/test/...", but not "/test2".
func isInScope(base, target *url.URL) bool {
	if !strings.EqualFold(base.Host, target.Host) {
		return false
	}

	basePath := base.Path
	if basePath == "" {
		basePath = "/"
	}
	targetPath := target.Path
	if targetPath == "" {
		targetPath = "/"
	}

	if targetPath == basePath {
		return true
	}

	prefix := strings.TrimSuffix(basePath, "/") + "/"
	return strings.HasPrefix(targetPath, prefix)
}

// canonicalKey returns a string key used to de-duplicate URLs, ignoring
// fragments since they don't affect what gets fetched.
func canonicalKey(u *url.URL) string {
	stripped := *u
	stripped.Fragment = ""
	return stripped.String()
}
