// Package app wires configuration, paths, storage and the terminal theme into a
// single object the CLI can use. It is the boundary between "what the user asked
// for" and "what the machine can do".
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/config"
	"github.com/4nddrs/pantheon/internal/paths"
	"github.com/4nddrs/pantheon/internal/store"
	"github.com/4nddrs/pantheon/internal/ui"
)

// App holds the resolved runtime environment.
type App struct {
	Paths paths.Paths
	Conf  *config.Loaded
	Store *store.Store
	Theme ui.Theme

	// Now is injected so time-dependent behaviour is testable.
	Now    func() time.Time
	Getenv func(string) string
}

// New resolves paths, loads configuration, and opens (initialising if needed)
// local storage. Creating directories and the database here is what makes a bare
// `pantheon` a complete first run.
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

	theme := ui.NewTheme(loaded.Config.Theme, ui.ColorEnabled(os.Getenv, ui.IsTerminal(os.Stdout)))

	db, err := store.Open(resolved.DatabaseFile())
	if err != nil {
		return nil, fmt.Errorf("initialising local storage: %w", err)
	}

	return &App{
		Paths:  resolved,
		Conf:   loaded,
		Store:  db,
		Theme:  theme,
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

// EditorChoice resolves the editor using the documented precedence.
func (a *App) EditorChoice() config.EditorChoice {
	return config.ResolveEditor(a.Conf.Config, a.Getenv, exec.LookPath)
}

// LoadCatalog reads the catalog from the configured source. Errors are returned
// as-is so the CLI can distinguish "not configured" from "not implemented" from
// "broken file".
func (a *App) LoadCatalog() (*catalog.Catalog, error) {
	source := a.Conf.Config.Challenge.Source
	if source == "" {
		return nil, catalog.ErrNoSource
	}
	return catalog.LoadSource(source)
}

// SourceDescription renders the configured source for diagnostics.
func (a *App) SourceDescription() string {
	source := a.Conf.Config.Challenge.Source
	switch {
	case source == "":
		return "not configured"
	case config.IsURL(source):
		return source + " (remote, not implemented yet)"
	default:
		return source
	}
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

// ErrNotImplemented marks functionality that is intentionally absent in this
// phase. It is a distinct error so the CLI can exit with a distinct code instead
// of pretending the operation failed.
var ErrNotImplemented = errors.New("not implemented in this phase")

// NotImplemented builds the error returned by commands whose component has not
// landed yet, naming what will make them work.
func NotImplemented(command, needs string) error {
	return fmt.Errorf("%w: %s needs %s", ErrNotImplemented, command, needs)
}
