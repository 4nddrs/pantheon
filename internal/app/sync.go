package app

import (
	"context"
	"fmt"
	"time"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/store"
)

// PreferenceCatalogVersion remembers the last catalog version written to storage,
// which is what `sync` compares against to report whether anything changed.
const PreferenceCatalogVersion = "catalog_version"

// SyncReport is the outcome of one synchronisation.
type SyncReport struct {
	Source          string
	CatalogVersion  string
	PreviousVersion string
	// Changed is true when the catalog version differs from the last sync.
	Changed     bool
	NotModified bool
	// Offline is true when the network failed and the cached catalog was used.
	// It is not a failure: offline browsing is a supported state.
	Offline bool
	// Warning explains an Offline result.
	Warning string

	Challenges  int
	Unsupported int
	Added       []string
	Removed     []string
}

// Sync fetches the configured catalog, validates it, and records its metadata.
//
// It never downloads challenge packages: a catalog update is an index update, and
// making it a mass download would be both slow and rude. Packages arrive on
// demand in Start.
func (a *App) Sync(ctx context.Context, force bool) (SyncReport, error) {
	source := a.Source()
	report := SyncReport{Source: source}

	result, err := a.Cat.Fetch(ctx, source, !force)
	if err != nil {
		// Offline access is a feature, not a degraded mode: fall back to the last
		// known good catalog and say so.
		cached, cacheErr := a.Cat.Cached()
		if cacheErr == nil {
			report.Offline = true
			report.Warning = err.Error()
			report.CatalogVersion = cached.CatalogVersion
			report.Challenges = len(cached.SupportedEntries())
			report.Unsupported = len(cached.UnsupportedEntries())
			return report, nil
		}
		return report, err
	}

	report.CatalogVersion = result.Catalog.CatalogVersion
	report.Challenges = len(result.Catalog.SupportedEntries())
	report.Unsupported = len(result.Catalog.UnsupportedEntries())
	report.NotModified = result.NotModified

	if result.NotModified {
		if meta := a.Cat.CachedMeta(); meta != nil {
			report.PreviousVersion = meta.CatalogVersion
			if meta.CatalogVersion != "" && meta.CatalogVersion != report.CatalogVersion {
				report.Changed = true
			}
		}
		return report, nil
	}

	if err := a.Cat.Save(source, result); err != nil {
		return report, fmt.Errorf("writing the cached catalog: %w", err)
	}

	previous, _ := a.Store.GetPreference(ctx, PreferenceCatalogVersion)
	report.PreviousVersion = previous
	report.Changed = previous != result.Catalog.CatalogVersion

	existing, err := a.Store.ListChallenges(ctx)
	if err != nil {
		return report, err
	}
	known := make(map[string]bool, len(existing))
	for _, c := range existing {
		known[c.ID] = true
	}

	now := a.Now().UTC()
	seen := make(map[string]bool)
	for _, entry := range result.Catalog.SupportedEntries() {
		if !known[entry.ID] {
			report.Added = append(report.Added, entry.ID)
		}
		seen[entry.ID] = true

		if err := a.Store.UpsertChallenge(ctx, store.Challenge{
			ID:            entry.ID,
			Title:         entry.Title,
			Subtitle:      entry.Subtitle,
			Description:   entry.Description,
			Category:      entry.Category,
			Difficulty:    entry.Difficulty,
			EstimatedTime: entry.EstimatedTime,
			Tags:          entry.Tags,
			UpdatedAt:     now,
		}); err != nil {
			return report, err
		}

		if err := a.Store.UpsertChallengeVersion(ctx, store.ChallengeVersion{
			ChallengeID:   entry.ID,
			Version:       entry.Version,
			SpecVersion:   entry.SpecVersion,
			Languages:     entry.Languages,
			PackageURL:    entry.Package.URL,
			PackageSHA256: entry.Package.SHA256,
			PackageSize:   entry.Package.Size,
		}); err != nil {
			return report, err
		}
	}

	for id := range known {
		if !seen[id] {
			report.Removed = append(report.Removed, id)
		}
	}

	if err := a.Store.SetPreference(ctx, PreferenceCatalogVersion, result.Catalog.CatalogVersion, now); err != nil {
		return report, err
	}
	return report, nil
}

// catalogForUse returns the cached catalog, or an actionable error explaining how
// to obtain one. It never reaches the network: `start` and `test` must work
// offline, and a command that silently downloads is a command that hangs.
func (a *App) catalogForUse() (*catalog.Catalog, error) {
	cached, err := a.Cat.Cached()
	if err == nil {
		return cached, nil
	}
	if err == catalog.ErrNoSource {
		if a.SourceIsDefault() {
			return nil, fmt.Errorf(
				"no catalog available yet: run `pantheon sync` to fetch %s, "+
					"or set challenge.source to a local catalog.json", catalog.OfficialSource)
		}
		return nil, fmt.Errorf("no catalog available yet: run `pantheon sync`")
	}
	return nil, err
}

// nowOr returns a injected clock value.
func (a *App) nowOr() time.Time {
	if a.Now == nil {
		return time.Now().UTC()
	}
	return a.Now().UTC()
}
