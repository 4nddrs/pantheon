package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// MarkVersionInstalled records that a package is present in the cache.
func (s *Store) MarkVersionInstalled(ctx context.Context, challengeID, version, cachedPath string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE challenge_versions
		SET installed_at = ?, cached_path = ?
		WHERE challenge_id = ? AND version = ?`,
		formatTime(now), cachedPath, challengeID, version)
	return err
}

// ClearVersionCache forgets a package's on-disk location without deleting the
// version's metadata: the challenge is still known, just not downloaded.
func (s *Store) ClearVersionCache(ctx context.Context, challengeID, version string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE challenge_versions
		SET installed_at = NULL, cached_path = ''
		WHERE challenge_id = ? AND version = ?`, challengeID, version)
	return err
}

// ListInstalledVersions returns every version recorded as downloaded.
func (s *Store) ListInstalledVersions(ctx context.Context) ([]ChallengeVersion, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT challenge_id, version, spec_version, languages, package_url,
		       package_sha256, package_size, cached_path, installed_at
		FROM challenge_versions
		WHERE installed_at IS NOT NULL
		ORDER BY challenge_id, version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ChallengeVersion
	for rows.Next() {
		var v ChallengeVersion
		var languages string
		var installed sql.NullString
		if err := rows.Scan(&v.ChallengeID, &v.Version, &v.SpecVersion, &languages,
			&v.PackageURL, &v.PackageSHA256, &v.PackageSize, &v.CachedPath, &installed); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(languages), &v.Languages)
		if v.InstalledAt, err = parseNullableTime(installed); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// WorkspaceReferences returns the set of "challengeID@version" pairs that at least
// one workspace is pinned to. Cache cleanup must never remove these.
func (s *Store) WorkspaceReferences(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT challenge_id, challenge_version FROM workspaces`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	refs := make(map[string]bool)
	for rows.Next() {
		var challengeID, version string
		if err := rows.Scan(&challengeID, &version); err != nil {
			return nil, err
		}
		refs[challengeID+"@"+version] = true
	}
	return refs, rows.Err()
}
