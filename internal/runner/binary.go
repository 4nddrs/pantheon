package runner

import (
	"path/filepath"
	"runtime"
)

// BinaryName appends the platform's executable suffix to a build output path.
//
// This is a correctness issue, not cosmetics: on Windows `go build -o prog`
// writes a file named prog, but the loader will not execute it without the .exe
// suffix, so script mode failed with "toolchain not found" for a binary that had
// just been built.
func BinaryName(path string) string {
	if runtime.GOOS == "windows" {
		return path + ".exe"
	}
	return path
}

// BinaryPath joins a directory and a base name, adding the suffix.
func BinaryPath(dir, name string) string {
	return BinaryName(filepath.Join(dir, name))
}
