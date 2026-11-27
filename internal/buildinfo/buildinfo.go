package buildinfo

import (
	"fmt"
	"runtime"
)

// Values are injected at build time with -ldflags. Defaults keep a plain
// `go build` honest rather than printing empty strings.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String renders the long version line shown by `pantheon version`.
func String() string {
	return fmt.Sprintf("pantheon %s (commit %s, built %s, %s, %s/%s)",
		Version, Commit, Date, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

// Short is the one-line form used in headers.
func Short() string { return Version }
