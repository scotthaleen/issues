// Package versioninfo holds build-time version info injected via ldflags.
// Version uses CalVer (YYYY.MM.DD) derived from the build date.
package versioninfo

import (
	"fmt"
	"runtime"
)

// These are set at build time via -ldflags.
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)

// String returns a human-readable version string.
func String() string {
	return fmt.Sprintf("%s (commit: %s, built: %s, %s/%s)",
		Version, short(Commit), Date, runtime.GOOS, runtime.GOARCH)
}

// Short returns just the version number.
func Short() string {
	return Version
}

func short(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}
