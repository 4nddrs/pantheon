// Package security holds the containment primitives used whenever Pantheon
// handles paths that came from content it did not write.
//
// The rules are deliberately small and boring. A path is either contained or it
// is rejected; there is no "best effort" mode, because the failure mode of a
// lenient check is arbitrary file access.
package security

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrNotContained is returned when a path escapes its root.
var ErrNotContained = fmt.Errorf("path escapes its root")

// ValidateRelativePath rejects absolute paths, parent traversal, backslashes,
// drive letters, empty segments, and null bytes.
//
// It is the Go mirror of the `relativePath` pattern in the published JSON Schema.
// Both exist on purpose: the schema tells an author what is allowed, and this
// tells Core what is safe, without trusting the schema to have been applied.
func ValidateRelativePath(p string) error {
	if p == "" {
		return fmt.Errorf("path is empty")
	}
	if strings.ContainsRune(p, 0) {
		return fmt.Errorf("path contains a null byte")
	}
	if strings.ContainsRune(p, '\\') {
		return fmt.Errorf("path %q contains a backslash; use forward slashes", p)
	}
	if strings.HasPrefix(p, "/") || filepath.IsAbs(p) {
		return fmt.Errorf("path %q is absolute; a relative path is required", p)
	}
	if len(p) >= 2 && p[1] == ':' {
		return fmt.Errorf("path %q is drive-qualified", p)
	}
	for _, segment := range strings.Split(p, "/") {
		switch segment {
		case "":
			return fmt.Errorf("path %q has an empty segment", p)
		case ".", "..":
			return fmt.Errorf("path %q contains a %q segment", p, segment)
		}
	}
	return nil
}

// JoinWithin joins rel onto root and verifies the result is still inside root.
// The returned path is absolute and cleaned.
func JoinWithin(root, rel string) (string, error) {
	if err := ValidateRelativePath(rel); err != nil {
		return "", err
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	joined := filepath.Join(absRoot, filepath.FromSlash(rel))

	// Compare on the cleaned absolute forms, with a separator so that
	// "/data/x-evil" is not accepted for root "/data/x".
	if joined != absRoot && !strings.HasPrefix(joined, absRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: %q", ErrNotContained, rel)
	}
	return joined, nil
}

// FindSymlinks returns the relative paths of every symlink under root.
func FindSymlinks(root string) ([]string, error) {
	var links []string
	err := filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			rel = p
		}
		links = append(links, filepath.ToSlash(rel))
		return nil
	})
	return links, err
}

// IsContained reports whether child is root or inside it.
func IsContained(root, child string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absChild, err := filepath.Abs(child)
	if err != nil {
		return false
	}
	return absChild == absRoot || strings.HasPrefix(absChild, absRoot+string(os.PathSeparator))
}
