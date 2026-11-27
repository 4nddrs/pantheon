package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// CacheEntry is one installed challenge version on disk.
type CacheEntry struct {
	ChallengeID string
	Version     string
	Path        string
	Bytes       int64
	// InUse is true when at least one workspace is pinned to this version.
	InUse bool
}

// CacheList reports what is installed on disk.
func (a *App) CacheList(ctx context.Context) ([]CacheEntry, error) {
	refs, err := a.Store.WorkspaceReferences(ctx)
	if err != nil {
		return nil, err
	}

	root := a.Paths.ChallengesDir()
	ids, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	var entries []CacheEntry
	for _, idEntry := range ids {
		if !idEntry.IsDir() || idEntry.Name() == ".incoming" {
			continue
		}
		versions, err := os.ReadDir(filepath.Join(root, idEntry.Name()))
		if err != nil {
			return nil, err
		}
		for _, versionEntry := range versions {
			if !versionEntry.IsDir() {
				continue
			}
			dir := filepath.Join(root, idEntry.Name(), versionEntry.Name())
			entries = append(entries, CacheEntry{
				ChallengeID: idEntry.Name(),
				Version:     versionEntry.Name(),
				Path:        dir,
				Bytes:       dirSize(dir),
				InUse:       refs[idEntry.Name()+"@"+versionEntry.Name()],
			})
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].ChallengeID != entries[j].ChallengeID {
			return entries[i].ChallengeID < entries[j].ChallengeID
		}
		return entries[i].Version < entries[j].Version
	})
	return entries, nil
}

// CacheClean removes cached versions that no workspace depends on.
//
// It will not delete a version that ANY workspace is pinned to, including
// abandoned ones: deleting content a user might still need is worse than using
// disk. `--dry-run` reports without deleting.
func (a *App) CacheClean(ctx context.Context, dryRun bool) (removed, kept []CacheEntry, err error) {
	entries, err := a.CacheList(ctx)
	if err != nil {
		return nil, nil, err
	}

	for _, entry := range entries {
		if entry.InUse {
			kept = append(kept, entry)
			continue
		}
		if !dryRun {
			if err := os.RemoveAll(entry.Path); err != nil {
				return removed, kept, fmt.Errorf("removing %s: %w", entry.Path, err)
			}
			_ = a.Store.ClearVersionCache(ctx, entry.ChallengeID, entry.Version)
			// Drop the now-empty challenge directory.
			_ = os.Remove(filepath.Dir(entry.Path))
		}
		removed = append(removed, entry)
	}
	return removed, kept, nil
}

// dirSize sums the size of regular files under root.
func dirSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}
