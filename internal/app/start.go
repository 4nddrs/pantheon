package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/challenge"
	"github.com/4nddrs/pantheon/internal/packages"
	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/store"
	"github.com/4nddrs/pantheon/internal/workspace"
)

// StartReport describes a created workspace.
type StartReport struct {
	Workspace  string
	Challenge  string
	Version    string
	Language   string
	Downloaded bool
	// Authors come from the manifest, so `start` can name whose code the user is
	// about to work with before anything runs (ADR-014).
	Authors []string
	// Toolchain is nil when no runner is registered for the language.
	Toolchain *runner.Toolchain
}

// Start resolves a challenge, ensures its package is installed, and materialises a
// workspace. It never overwrites an existing one.
func (a *App) Start(ctx context.Context, challengeID, language string) (*StartReport, error) {
	if challengeID == "" {
		return nil, errors.New("a challenge id is required")
	}

	cat, err := a.catalogForUse()
	if err != nil {
		return nil, err
	}

	entry, err := latestEntry(cat, challengeID)
	if err != nil {
		return nil, err
	}

	selected, err := selectLanguage(entry, language)
	if err != nil {
		return nil, err
	}

	dir, downloaded, err := a.ensurePackage(ctx, entry)
	if err != nil {
		return nil, err
	}

	manifest, err := challenge.LoadFromDir(dir)
	if err != nil {
		return nil, fmt.Errorf("cached package is unusable: %w", err)
	}
	lang, ok := manifest.LanguageByID(selected)
	if !ok {
		return nil, fmt.Errorf("%s@%s does not declare the %s language", entry.ID, entry.Version, selected)
	}

	starterDir, err := containedJoin(dir, lang.Starter)
	if err != nil {
		return nil, err
	}

	root, state, err := workspace.Create(workspace.CreateOptions{
		WorkspacesRoot: a.Paths.WorkspacesDir(),
		ChallengeID:    entry.ID,
		Version:        entry.Version,
		Language:       selected,
		StarterDir:     starterDir,
		Now:            a.nowOr(),
	})
	if err != nil {
		if errors.Is(err, workspace.ErrExists) {
			return nil, fmt.Errorf("%w\nOpen it with `pantheon test` from %s",
				err, a.Paths.WorkspacesDir()+string(filepath.Separator)+entry.ID)
		}
		return nil, err
	}

	now := a.nowOr()
	if err := a.Store.UpsertChallenge(ctx, store.Challenge{
		ID:            manifest.ID,
		Title:         manifest.Title,
		Subtitle:      manifest.Subtitle,
		Description:   manifest.Description,
		Category:      manifest.Category,
		Difficulty:    manifest.Difficulty,
		EstimatedTime: manifest.EstimatedTime,
		Tags:          manifest.Tags,
		Authors:       manifest.Authors,
		License:       manifest.License,
		UpdatedAt:     now,
	}); err != nil {
		return nil, err
	}
	if err := a.Store.UpsertChallengeVersion(ctx, store.ChallengeVersion{
		ChallengeID: entry.ID,
		Version:     entry.Version,
		SpecVersion: entry.SpecVersion,
		Languages:   entry.Languages,
	}); err != nil {
		return nil, err
	}
	if _, err := a.Store.CreateWorkspace(ctx, store.Workspace{
		ChallengeID:      state.ChallengeID,
		ChallengeVersion: state.ChallengeVersion,
		Language:         state.Language,
		Path:             root,
	}, now); err != nil {
		return nil, err
	}

	report := &StartReport{
		Workspace:  root,
		Challenge:  entry.ID,
		Version:    entry.Version,
		Language:   selected,
		Downloaded: downloaded,
		Authors:    append([]string(nil), manifest.Authors...),
	}

	// Probing after creation is deliberate: the user has a workspace either way,
	// and finding out the toolchain is missing is better done next to the remedy.
	if r, ok := a.Runner.Lookup(lang.Runner); ok {
		probe := r.Probe(ctx, a.Exec)
		report.Toolchain = &probe
	}

	return report, nil
}

// ensurePackage installs the artifact if needed and marks it installed.
func (a *App) ensurePackage(ctx context.Context, entry catalog.Entry) (string, bool, error) {
	dir, cached := a.Pkg.Cached(entry.ID, entry.Version)
	if cached {
		_ = a.Store.MarkVersionInstalled(ctx, entry.ID, entry.Version, dir, a.nowOr())
		return dir, false, nil
	}

	dir, err := a.Pkg.Ensure(ctx, packages.Artifact{
		ID:      entry.ID,
		Version: entry.Version,
		URL:     entry.Package.URL,
		BaseURL: catalog.BaseURL(a.Source()),
		SHA256:  entry.Package.SHA256,
		Size:    entry.Package.Size,
	})
	if err != nil {
		if errors.Is(err, packages.ErrHashMismatch) || errors.Is(err, packages.ErrSizeMismatch) {
			return "", false, fmt.Errorf("%w\nNothing was installed. If this repeats, the catalog and the package disagree.", err)
		}
		return "", false, err
	}

	if err := a.Store.MarkVersionInstalled(ctx, entry.ID, entry.Version, dir, a.nowOr()); err != nil {
		return "", false, err
	}
	return dir, true, nil
}

// latestEntry finds the newest supported version of a challenge.
func latestEntry(cat *catalog.Catalog, id string) (catalog.Entry, error) {
	best := catalog.Entry{}
	found := false
	for _, entry := range cat.SupportedEntries() {
		if entry.ID != id {
			continue
		}
		if !found || newer(entry.Version, best.Version) {
			best = entry
			found = true
		}
	}
	if found {
		return best, nil
	}

	var available []string
	for _, entry := range cat.Latest() {
		available = append(available, entry.ID)
	}
	sort.Strings(available)
	if len(available) == 0 {
		return catalog.Entry{}, fmt.Errorf("challenge %q not found, and the catalog is empty\nRun `pantheon sync` to refresh it", id)
	}
	return catalog.Entry{}, fmt.Errorf("challenge %q not found\nAvailable: %s", id, strings.Join(available, ", "))
}

func newer(a, b string) bool {
	if a == "" {
		return false
	}
	if b == "" {
		return true
	}
	return a > b
}

// selectLanguage honours an explicit choice or falls back to the first declared.
func selectLanguage(entry catalog.Entry, requested string) (string, error) {
	if len(entry.Languages) == 0 {
		return "", fmt.Errorf("%s@%s declares no languages", entry.ID, entry.Version)
	}
	if requested == "" {
		return entry.Languages[0], nil
	}
	for _, lang := range entry.Languages {
		if lang == requested {
			return lang, nil
		}
	}
	return "", fmt.Errorf("%s@%s does not offer %s (available: %s)",
		entry.ID, entry.Version, requested, strings.Join(entry.Languages, ", "))
}

// containedJoin resolves a manifest-declared path inside a package directory.
func containedJoin(root, rel string) (string, error) {
	joined := filepath.Join(root, filepath.FromSlash(rel))
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absJoined, err := filepath.Abs(joined)
	if err != nil {
		return "", err
	}
	if absJoined != absRoot && !strings.HasPrefix(absJoined, absRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("path %q escapes the package", rel)
	}
	return absJoined, nil
}
