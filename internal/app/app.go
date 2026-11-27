// Package app wires configuration, paths, storage, the terminal theme, the
// package installer and the runner registry into one object the CLI can use. It
// is the boundary between "what the user asked for" and "what the machine can do".
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/config"
	"github.com/4nddrs/pantheon/internal/editor"
	"github.com/4nddrs/pantheon/internal/packages"
	"github.com/4nddrs/pantheon/internal/paths"
	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/runner/crunner"
	runnerexec "github.com/4nddrs/pantheon/internal/runner/exec"
	"github.com/4nddrs/pantheon/internal/runner/golang"
	"github.com/4nddrs/pantheon/internal/store"
	"github.com/4nddrs/pantheon/internal/ui"
)

// App holds the resolved runtime environment.
type App struct {
	Paths  paths.Paths
	Conf   *config.Loaded
	Store  *store.Store
	Theme  ui.Theme
	Exec   *runnerexec.Executor
	Runner *runner.Registry
	Pkg    *packages.Installer
	Cat    *catalog.Client

	// Now is injected so time-dependent behaviour is testable.
	Now    func() time.Time
	Getenv func(string) string
}

// New resolves paths, loads configuration, opens storage and assembles the
// execution stack. Creating directories and the database here is what makes a
// bare `pantheon` a complete first run.
func New() (*App, error) {
	resolved, err := paths.Resolve()
	if err != nil {
		return nil, err
	}

	for _, dir := range []string{resolved.Data, resolved.Config, resolved.Cache} {
		if err := paths.EnsureDir(dir); err != nil {
			return nil, err
		}
	}

	loaded, err := config.Load(resolved.ConfigFile())
	if err != nil {
		return nil, err
	}

	theme := ui.NewThemeProfile(loaded.Config.Theme,
		ui.DetectProfile(os.Getenv, ui.IsTerminal(os.Stdout)))

	db, err := store.Open(resolved.DatabaseFile())
	if err != nil {
		return nil, fmt.Errorf("initialising local storage: %w", err)
	}

	// The sandbox is HOME and TMPDIR for every child process. It lives in the
	// cache, so it can be deleted at any time without losing work.
	sandbox := filepath.Join(resolved.Cache, "sandbox")
	if err := paths.EnsureDir(sandbox); err != nil {
		db.Close()
		return nil, err
	}

	executor := runnerexec.New()
	executor.SandboxDir = sandbox

	registry := runner.NewRegistry()
	for _, r := range []runner.Runner{golang.New(), crunner.New()} {
		if err := registry.Register(r); err != nil {
			db.Close()
			return nil, err
		}
	}

	return &App{
		Paths:  resolved,
		Conf:   loaded,
		Store:  db,
		Theme:  theme,
		Exec:   executor,
		Runner: registry,
		Pkg:    packages.NewInstaller(resolved.ChallengesDir(), packages.DefaultLimits()),
		Cat:    catalog.NewClient(resolved.CatalogFile()),
		Now:    time.Now,
		Getenv: os.Getenv,
	}, nil
}

// Close releases storage.
func (a *App) Close() error {
	if a == nil || a.Store == nil {
		return nil
	}
	return a.Store.Close()
}

// Source returns the configured catalog source, falling back to the official one.
func (a *App) Source() string {
	if source := a.Conf.Config.Challenge.Source; source != "" {
		return source
	}
	return catalog.OfficialSource
}

// SourceIsDefault reports whether no source was configured.
func (a *App) SourceIsDefault() bool { return a.Conf.Config.Challenge.Source == "" }

// SourceDescription renders the configured source for diagnostics.
func (a *App) SourceDescription() string {
	source := a.Conf.Config.Challenge.Source
	if source == "" {
		return catalog.OfficialSource + " (official, not configured)"
	}
	if config.IsURL(source) {
		return source
	}
	return source
}

// EditorChoice resolves the editor using the documented precedence.
func (a *App) EditorChoice() config.EditorChoice {
	return config.ResolveEditor(a.Conf.Config, a.Getenv, lookupPath)
}

// BuildCacheDir is where runners keep compiler caches.
func (a *App) BuildCacheDir() string { return filepath.Join(a.Paths.Cache, "build") }

// LoadCatalog reads the catalog from the configured source.
func (a *App) LoadCatalog() (*catalog.Catalog, error) {
	source := a.Conf.Config.Challenge.Source
	if source == "" {
		return nil, catalog.ErrNoSource
	}
	return catalog.LoadSource(source)
}

// LoadCachedCatalog returns the last known good catalog, which is what offline
// browsing uses.
func (a *App) LoadCachedCatalog() (*catalog.Catalog, error) {
	return a.Cat.Cached()
}

// SchemaVersion reports the applied database migration.
func (a *App) SchemaVersion(ctx context.Context) (int, error) {
	return a.Store.SchemaVersion()
}

// RowCounts collects the table sizes shown by `pantheon config`.
func (a *App) RowCounts(ctx context.Context) (map[string]int, error) {
	tables := []string{"challenges", "challenge_versions", "workspaces", "sessions", "attempts"}
	counts := make(map[string]int, len(tables))
	for _, table := range tables {
		n, err := a.Store.CountRows(ctx, table)
		if err != nil {
			return nil, err
		}
		counts[table] = n
	}
	return counts, nil
}

// ErrNotImplemented marks functionality that is intentionally absent. It is a
// distinct error so the CLI can exit with a distinct code instead of pretending
// the operation failed.
var ErrNotImplemented = errors.New("not implemented in this phase")

// NotImplemented builds the error returned by commands whose component has not
// landed yet, naming what will make them work.
func NotImplemented(command, needs string) error {
	return fmt.Errorf("%w: %s needs %s", ErrNotImplemented, command, needs)
}

// OpenEditor launches the configured editor in dir and waits for it. It returns
// the command used so the caller can report it, and an empty string when no
// editor is configured.
func (a *App) OpenEditor(ctx context.Context, dir string) (string, error) {
	choice := a.EditorChoice()
	if choice.Command == "" {
		return "", nil
	}

	if err := editor.Interactive(ctx, editor.Options{Spec: editor.Spec{Command: choice.Command, Dir: dir}}); err != nil {
		return choice.Command, err
	}
	return choice.Command, nil
}

// lookupPath resolves a program on PATH. Kept as a package-level helper so the
// editor resolution is testable and so app never imports os/exec.
func lookupPath(name string) (string, error) { return exec.LookPath(name) }
