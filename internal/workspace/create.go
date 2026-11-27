package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ErrExists is returned when a workspace directory is already present. Pantheon
// never overwrites a workspace, so this is a normal, expected outcome rather than
// an internal failure.
var ErrExists = errors.New("a workspace for this challenge already exists")

// CreateOptions describes a workspace to materialise.
type CreateOptions struct {
	WorkspacesRoot string
	ChallengeID    string
	Version        string
	Language       string
	// StarterDir is the immutable starter tree inside the package cache.
	StarterDir string
	Now        time.Time
}

// Create copies a starter into a new workspace directory and writes its state
// file. It refuses to touch an existing directory.
//
// The copy is staged in a temporary directory and renamed into place, so an
// interrupted create cannot leave a half-populated workspace that looks finished.
func Create(opts CreateOptions) (string, State, error) {
	if opts.Language == "" {
		return "", State{}, errors.New("language must be selected before creating a workspace")
	}
	if err := EnsureDir(opts.WorkspacesRoot); err != nil {
		return "", State{}, err
	}

	target, err := PathFor(opts.WorkspacesRoot, opts.ChallengeID)
	if err != nil {
		return "", State{}, err
	}
	if _, err := os.Stat(target); err == nil {
		return "", State{}, fmt.Errorf("%w: %s", ErrExists, target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", State{}, err
	}

	staging, err := os.MkdirTemp(opts.WorkspacesRoot, ".incoming-*")
	if err != nil {
		return "", State{}, err
	}
	defer os.RemoveAll(staging)

	if err := copyStarter(opts.StarterDir, staging); err != nil {
		return "", State{}, fmt.Errorf("copying the starter: %w", err)
	}

	state := State{
		Schema:           StateSchema,
		ChallengeID:      opts.ChallengeID,
		ChallengeVersion: opts.Version,
		Language:         opts.Language,
		CreatedAt:        opts.Now.UTC(),
	}
	if err := WriteState(staging, state); err != nil {
		return "", State{}, err
	}

	if err := os.Rename(staging, target); err != nil {
		// A rename onto an existing directory fails on every platform, which is
		// exactly the protection we want against a concurrent create.
		if _, statErr := os.Stat(target); statErr == nil {
			return "", State{}, fmt.Errorf("%w: %s", ErrExists, target)
		}
		return "", State{}, err
	}
	return target, state, nil
}

// copyStarter copies regular files and directories from src into dst.
func copyStarter(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", src)
	}

	return filepath.Walk(src, func(path string, file os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		switch {
		case file.IsDir():
			return os.MkdirAll(target, 0o755)
		case file.Mode()&os.ModeSymlink != 0:
			return fmt.Errorf("%s: symlinks are not allowed in a starter", rel)
		case file.Mode().IsRegular():
			return copyFile(path, target, file.Mode().Perm())
		default:
			return fmt.Errorf("%s: unsupported file type in a starter", rel)
		}
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if mode&0o111 != 0 {
		mode = 0o755
	} else {
		mode = 0o644
	}
	return os.WriteFile(dst, data, mode)
}

// EnsureDir creates a directory and its parents.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	return nil
}

// Find looks for a workspace by walking up from dir, so `pantheon test` works in
// a subdirectory of a project.
func Find(dir string) (string, State, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", State{}, err
	}

	for {
		if state, err := ReadState(abs); err == nil {
			return abs, state, nil
		} else if !errors.Is(err, ErrNoState) {
			return "", State{}, err
		}

		parent := filepath.Dir(abs)
		if parent == abs {
			return "", State{}, errors.New("not inside a Pantheon workspace (no " + StateFile + " found)")
		}
		abs = parent
	}
}
