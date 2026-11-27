// Package paths resolves Pantheon's on-disk locations.
//
// Linux follows the XDG Base Directory specification. macOS and Windows use the
// platform-native conventions (Application Support / LOCALAPPDATA) so that
// Pantheon behaves like the other tools on those systems. See ADR-010.
//
// Every location can be overridden for development and testing with
// PANTHEON_DATA_HOME, PANTHEON_CONFIG_HOME and PANTHEON_CACHE_HOME.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Environment variables that override the resolved base directories.
const (
	EnvDataHome   = "PANTHEON_DATA_HOME"
	EnvConfigHome = "PANTHEON_CONFIG_HOME"
	EnvCacheHome  = "PANTHEON_CACHE_HOME"
)

// Paths holds the three base directories Pantheon uses.
type Paths struct {
	Data   string
	Config string
	Cache  string
}

// Resolve returns the locations for the current platform.
func Resolve() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, fmt.Errorf("cannot determine the user home directory: %w", err)
	}
	return ResolveFor(runtime.GOOS, os.Getenv, home)
}

// ResolveFor is the testable form of Resolve: the platform and the environment
// are inputs rather than globals.
func ResolveFor(goos string, getenv func(string) string, home string) (Paths, error) {
	if home == "" {
		return Paths{}, fmt.Errorf("home directory is empty")
	}

	// A blank override is treated as unset, which is what os.Getenv does anyway
	// and what a shell user expects from `VAR=` on the command line.
	fromEnv := func(name string) string {
		if getenv == nil {
			return ""
		}
		return strings.TrimSpace(getenv(name))
	}

	var p Paths
	switch goos {
	case "windows":
		localAppData := fromEnv("LOCALAPPDATA")
		appData := fromEnv("APPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		p = Paths{
			Data:   filepath.Join(localAppData, "pantheon"),
			Config: filepath.Join(appData, "pantheon"),
			Cache:  filepath.Join(localAppData, "pantheon", "cache"),
		}
	case "darwin":
		support := filepath.Join(home, "Library", "Application Support")
		p = Paths{
			Data:   filepath.Join(support, "pantheon"),
			Config: filepath.Join(support, "pantheon"),
			Cache:  filepath.Join(home, "Library", "Caches", "pantheon"),
		}
	default:
		p = Paths{
			Data:   filepath.Join(xdgBase(fromEnv("XDG_DATA_HOME"), home, ".local", "share"), "pantheon"),
			Config: filepath.Join(xdgBase(fromEnv("XDG_CONFIG_HOME"), home, ".config"), "pantheon"),
			Cache:  filepath.Join(xdgBase(fromEnv("XDG_CACHE_HOME"), home, ".cache"), "pantheon"),
		}
	}

	if override := fromEnv(EnvDataHome); override != "" {
		p.Data = override
	}
	if override := fromEnv(EnvConfigHome); override != "" {
		p.Config = override
	}
	if override := fromEnv(EnvCacheHome); override != "" {
		p.Cache = override
	}
	return p, nil
}

// xdgBase applies the XDG rule: a relative value is invalid and must be ignored
// rather than silently resolved against the working directory.
func xdgBase(value, home string, fallback ...string) string {
	// XDG paths are POSIX: "/xdg/data" is absolute everywhere, even when this
	// binary is running on Windows and filepath.IsAbs would say otherwise.
	if strings.HasPrefix(value, "/") {
		return value
	}
	return filepath.Join(append([]string{home}, fallback...)...)
}

// ConfigFile is the path to the user configuration file.
func (p Paths) ConfigFile() string { return filepath.Join(p.Config, "config.yaml") }

// DatabaseFile is the path to the SQLite database.
func (p Paths) DatabaseFile() string { return filepath.Join(p.Data, "pantheon.db") }

// CatalogFile is the path to the last known good catalog.
func (p Paths) CatalogFile() string { return filepath.Join(p.Data, "catalog", "catalog.json") }

// ChallengesDir is the immutable cache of extracted challenge packages.
func (p Paths) ChallengesDir() string { return filepath.Join(p.Data, "challenges") }

// WorkspacesDir is where user code lives. Pantheon writes here only on creation.
func (p Paths) WorkspacesDir() string { return filepath.Join(p.Data, "workspaces") }

// DownloadsDir holds artefacts in flight. Safe to delete at any time.
func (p Paths) DownloadsDir() string { return filepath.Join(p.Cache, "downloads") }

// EnsureDir creates a directory and its parents.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	return nil
}
