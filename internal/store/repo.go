package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when a lookup finds nothing.
var ErrNotFound = errors.New("not found")

// Challenge is the persisted version-independent metadata.
type Challenge struct {
	ID            string
	Title         string
	Subtitle      string
	Description   string
	Category      string
	Difficulty    string
	EstimatedTime *int
	Tags          []string
	Authors       []string
	License       string
	UpdatedAt     time.Time
}

// ChallengeVersion is one known version of a challenge and its artefact state.
// InstalledAt is nil until the package has been downloaded and verified.
type ChallengeVersion struct {
	ChallengeID   string
	Version       string
	SpecVersion   string
	Languages     []string
	PackageURL    string
	PackageSHA256 string
	PackageSize   int64
	CachedPath    string
	InstalledAt   *time.Time
}

// Workspace is one user project. The filesystem owns the content; this row owns
// the identity.
type Workspace struct {
	ID               int64
	ChallengeID      string
	ChallengeVersion string
	Language         string
	Path             string
	CreatedAt        time.Time
	UpdatedAt        time.Time
	LastOpenedAt     *time.Time
}

// Progress is the completion state of a workspace.
type Progress struct {
	WorkspaceID int64
	State       string
	CompletedAt *time.Time
	UpdatedAt   time.Time
}

// Progress states.
const (
	StateCreated   = "created"
	StateAttempted = "attempted"
	StateCompleted = "completed"
)

// Session is one launching of Pantheon.
type Session struct {
	ID          int64
	WorkspaceID *int64
	Kind        string
	StartedAt   time.Time
	EndedAt     *time.Time
}

// Attempt is one test run. Nil counts mean "unknown", never zero.
type Attempt struct {
	ID          int64
	WorkspaceID int64
	StartedAt   time.Time
	DurationMS  int64
	Verdict     string
	ExitCode    int
	TestsPassed *int
	TestsFailed *int
	LogPath     string
}

// UpsertChallenge inserts or updates challenge metadata.
func (s *Store) UpsertChallenge(ctx context.Context, c Challenge) error {
	tags, err := json.Marshal(c.Tags)
	if err != nil {
		return err
	}
	authors, err := json.Marshal(c.Authors)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO challenges (id, title, subtitle, description, category, difficulty,
		                        estimated_time, tags, authors, license, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			subtitle = excluded.subtitle,
			description = excluded.description,
			category = excluded.category,
			difficulty = excluded.difficulty,
			estimated_time = excluded.estimated_time,
			tags = excluded.tags,
			authors = excluded.authors,
			license = excluded.license,
			updated_at = excluded.updated_at`,
		c.ID, c.Title, c.Subtitle, c.Description, c.Category, c.Difficulty,
		c.EstimatedTime, string(tags), string(authors), c.License, formatTime(c.UpdatedAt))
	return err
}

// GetChallenge loads one challenge by id.
func (s *Store) GetChallenge(ctx context.Context, id string) (Challenge, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, title, subtitle, description, category, difficulty,
		       estimated_time, tags, authors, license, updated_at
		FROM challenges WHERE id = ?`, id)

	var c Challenge
	var estimated sql.NullInt64
	var tags, authors, updated string
	if err := row.Scan(&c.ID, &c.Title, &c.Subtitle, &c.Description, &c.Category, &c.Difficulty,
		&estimated, &tags, &authors, &c.License, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Challenge{}, ErrNotFound
		}
		return Challenge{}, err
	}

	if estimated.Valid {
		value := int(estimated.Int64)
		c.EstimatedTime = &value
	}
	_ = json.Unmarshal([]byte(tags), &c.Tags)
	_ = json.Unmarshal([]byte(authors), &c.Authors)
	t, err := parseTime(updated)
	if err != nil {
		return Challenge{}, err
	}
	c.UpdatedAt = t
	return c, nil
}

// ListChallenges returns every stored challenge ordered by id.
func (s *Store) ListChallenges(ctx context.Context) ([]Challenge, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, title, subtitle, description, category, difficulty,
		       estimated_time, tags, authors, license, updated_at
		FROM challenges ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Challenge
	for rows.Next() {
		var c Challenge
		var estimated sql.NullInt64
		var tags, authors, updated string
		if err := rows.Scan(&c.ID, &c.Title, &c.Subtitle, &c.Description, &c.Category, &c.Difficulty,
			&estimated, &tags, &authors, &c.License, &updated); err != nil {
			return nil, err
		}
		if estimated.Valid {
			value := int(estimated.Int64)
			c.EstimatedTime = &value
		}
		_ = json.Unmarshal([]byte(tags), &c.Tags)
		_ = json.Unmarshal([]byte(authors), &c.Authors)
		if t, err := parseTime(updated); err == nil {
			c.UpdatedAt = t
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpsertChallengeVersion inserts or updates one version, preserving an existing
// installation record: re-syncing metadata must not claim a package is installed
// when it is not.
func (s *Store) UpsertChallengeVersion(ctx context.Context, v ChallengeVersion) error {
	languages, err := json.Marshal(v.Languages)
	if err != nil {
		return err
	}

	var installed any
	if v.InstalledAt != nil {
		installed = formatTime(*v.InstalledAt)
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO challenge_versions
			(challenge_id, version, spec_version, languages, package_url,
			 package_sha256, package_size, cached_path, installed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(challenge_id, version) DO UPDATE SET
			spec_version = excluded.spec_version,
			languages = excluded.languages,
			package_url = excluded.package_url,
			package_sha256 = excluded.package_sha256,
			package_size = excluded.package_size,
			cached_path = excluded.cached_path,
			installed_at = COALESCE(challenge_versions.installed_at, excluded.installed_at)`,
		v.ChallengeID, v.Version, v.SpecVersion, string(languages), v.PackageURL,
		v.PackageSHA256, v.PackageSize, v.CachedPath, installed)
	return err
}

// ListChallengeVersions returns every known version of a challenge, newest
// string order first (versions are compared for display only here).
func (s *Store) ListChallengeVersions(ctx context.Context, challengeID string) ([]ChallengeVersion, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT challenge_id, version, spec_version, languages, package_url,
		       package_sha256, package_size, cached_path, installed_at
		FROM challenge_versions WHERE challenge_id = ? ORDER BY version DESC`, challengeID)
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

// CreateWorkspace records a workspace and its initial progress state.
func (s *Store) CreateWorkspace(ctx context.Context, w Workspace, now time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO workspaces (challenge_id, challenge_version, language, path,
		                        created_at, updated_at, last_opened_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		w.ChallengeID, w.ChallengeVersion, w.Language, w.Path,
		formatTime(now), formatTime(now), formatTime(now))
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO progress (workspace_id, state, updated_at) VALUES (?, ?, ?)`,
		id, StateCreated, formatTime(now)); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// GetWorkspaceByPath loads a workspace by its directory.
func (s *Store) GetWorkspaceByPath(ctx context.Context, path string) (Workspace, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, challenge_id, challenge_version, language, path,
		       created_at, updated_at, last_opened_at
		FROM workspaces WHERE path = ?`, path)

	var w Workspace
	var created, updated string
	var opened sql.NullString
	var err error
	if scanErr := row.Scan(&w.ID, &w.ChallengeID, &w.ChallengeVersion, &w.Language, &w.Path,
		&created, &updated, &opened); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return Workspace{}, ErrNotFound
		}
		return Workspace{}, scanErr
	}
	if w.CreatedAt, err = parseTime(created); err != nil {
		return Workspace{}, err
	}
	if w.UpdatedAt, err = parseTime(updated); err != nil {
		return Workspace{}, err
	}
	if w.LastOpenedAt, err = parseNullableTime(opened); err != nil {
		return Workspace{}, err
	}
	return w, nil
}

// ListWorkspaces returns every workspace, newest first.
func (s *Store) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, challenge_id, challenge_version, language, path,
		       created_at, updated_at, last_opened_at
		FROM workspaces ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Workspace
	for rows.Next() {
		var w Workspace
		var created, updated string
		var opened sql.NullString
		if err := rows.Scan(&w.ID, &w.ChallengeID, &w.ChallengeVersion, &w.Language, &w.Path,
			&created, &updated, &opened); err != nil {
			return nil, err
		}
		if w.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		if w.UpdatedAt, err = parseTime(updated); err != nil {
			return nil, err
		}
		if w.LastOpenedAt, err = parseNullableTime(opened); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// SetProgress updates completion state. Completing sets completed_at; moving away
// from completed clears it, so state and timestamp cannot disagree.
func (s *Store) SetProgress(ctx context.Context, workspaceID int64, state string, now time.Time) error {
	var completed any
	if state == StateCompleted {
		completed = formatTime(now)
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE progress SET state = ?, completed_at = ?, updated_at = ?
		WHERE workspace_id = ?`, state, completed, formatTime(now), workspaceID)
	return err
}

// GetProgress returns the progress row for a workspace.
func (s *Store) GetProgress(ctx context.Context, workspaceID int64) (Progress, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT workspace_id, state, completed_at, updated_at
		FROM progress WHERE workspace_id = ?`, workspaceID)

	var p Progress
	var completed sql.NullString
	var updated string
	if err := row.Scan(&p.WorkspaceID, &p.State, &completed, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Progress{}, ErrNotFound
		}
		return Progress{}, err
	}
	var err error
	if p.CompletedAt, err = parseNullableTime(completed); err != nil {
		return Progress{}, err
	}
	if p.UpdatedAt, err = parseTime(updated); err != nil {
		return Progress{}, err
	}
	return p, nil
}

// RecordSession stores the start of a session and returns its id.
func (s *Store) RecordSession(ctx context.Context, session Session) (int64, error) {
	var workspace any
	if session.WorkspaceID != nil {
		workspace = *session.WorkspaceID
	}
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (workspace_id, kind, started_at, ended_at)
		VALUES (?, ?, ?, NULL)`, workspace, session.Kind, formatTime(session.StartedAt))
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// EndSession marks a session finished.
func (s *Store) EndSession(ctx context.Context, id int64, endedAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET ended_at = ? WHERE id = ?`, formatTime(endedAt), id)
	return err
}

// ListSessions returns the most recent sessions first.
func (s *Store) ListSessions(ctx context.Context, limit int) ([]Session, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, kind, started_at, ended_at
		FROM sessions ORDER BY started_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Session
	for rows.Next() {
		var session Session
		var workspace sql.NullInt64
		var started string
		var ended sql.NullString
		if err := rows.Scan(&session.ID, &workspace, &session.Kind, &started, &ended); err != nil {
			return nil, err
		}
		if workspace.Valid {
			id := workspace.Int64
			session.WorkspaceID = &id
		}
		if session.StartedAt, err = parseTime(started); err != nil {
			return nil, err
		}
		if session.EndedAt, err = parseNullableTime(ended); err != nil {
			return nil, err
		}
		out = append(out, session)
	}
	return out, rows.Err()
}

// RecordAttempt stores one test run.
func (s *Store) RecordAttempt(ctx context.Context, a Attempt) (int64, error) {
	var passed, failed any
	if a.TestsPassed != nil {
		passed = *a.TestsPassed
	}
	if a.TestsFailed != nil {
		failed = *a.TestsFailed
	}
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO attempts (workspace_id, started_at, duration_ms, verdict,
		                      exit_code, tests_passed, tests_failed, log_path)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.WorkspaceID, formatTime(a.StartedAt), a.DurationMS, a.Verdict,
		a.ExitCode, passed, failed, a.LogPath)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// ListAttempts returns attempts for a workspace, newest first.
func (s *Store) ListAttempts(ctx context.Context, workspaceID int64, limit int) ([]Attempt, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, started_at, duration_ms, verdict,
		       exit_code, tests_passed, tests_failed, log_path
		FROM attempts WHERE workspace_id = ?
		ORDER BY started_at DESC, id DESC LIMIT ?`, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Attempt
	for rows.Next() {
		var a Attempt
		var started string
		var passed, failed sql.NullInt64
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &started, &a.DurationMS, &a.Verdict,
			&a.ExitCode, &passed, &failed, &a.LogPath); err != nil {
			return nil, err
		}
		if passed.Valid {
			v := int(passed.Int64)
			a.TestsPassed = &v
		}
		if failed.Valid {
			v := int(failed.Int64)
			a.TestsFailed = &v
		}
		if a.StartedAt, err = parseTime(started); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetPreference stores a key/value preference.
func (s *Store) SetPreference(ctx context.Context, key, value string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO preferences (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, formatTime(now))
	return err
}

// GetPreference returns a stored preference.
func (s *Store) GetPreference(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM preferences WHERE key = ?`, key).Scan(&value)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return value, nil
}

// CountRows returns the number of rows in a named table. Used by the diagnostic
// output of `pantheon config` and by tests; the table name is not interpolated
// from user input.
func (s *Store) CountRows(ctx context.Context, table string) (int, error) {
	switch table {
	case "challenges", "challenge_versions", "workspaces", "progress", "sessions", "attempts", "preferences":
	default:
		return 0, fmt.Errorf("unknown table %q", table)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
