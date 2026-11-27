package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// AttemptEvent is one recorded run, joined with the challenge it belongs to. It is
// the only history the interface can honestly show: counts and verdicts, never
// per-test names, because the store does not keep them.
type AttemptEvent struct {
	WorkspaceID int64
	Challenge   string
	Version     string
	Verdict     string
	StartedAt   time.Time
	Passed      *int
	Failed      *int
}

// RecentAttempts returns the newest attempts across every workspace.
func (s *Store) RecentAttempts(ctx context.Context, limit int) ([]AttemptEvent, error) {
	if limit <= 0 {
		limit = 20
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT a.workspace_id, w.challenge_id, w.challenge_version, a.verdict, a.started_at,
		       a.tests_passed, a.tests_failed
		FROM attempts a
		JOIN workspaces w ON w.id = a.workspace_id
		ORDER BY a.started_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AttemptEvent
	for rows.Next() {
		var (
			event   AttemptEvent
			started string
			passed  sql.NullInt64
			failed  sql.NullInt64
		)
		if err := rows.Scan(&event.WorkspaceID, &event.Challenge, &event.Version,
			&event.Verdict, &started, &passed, &failed); err != nil {
			return nil, err
		}
		event.StartedAt, _ = parseTime(started)
		if passed.Valid {
			value := int(passed.Int64)
			event.Passed = &value
		}
		if failed.Valid {
			value := int(failed.Int64)
			event.Failed = &value
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

// LastAttempt returns the newest attempt of one workspace, or ErrNotFound.
func (s *Store) LastAttempt(ctx context.Context, workspaceID int64) (AttemptEvent, error) {
	var (
		event   AttemptEvent
		started string
		passed  sql.NullInt64
		failed  sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT a.workspace_id, w.challenge_id, w.challenge_version, a.verdict, a.started_at,
		       a.tests_passed, a.tests_failed
		FROM attempts a
		JOIN workspaces w ON w.id = a.workspace_id
		WHERE a.workspace_id = ?
		ORDER BY a.started_at DESC
		LIMIT 1`, workspaceID).
		Scan(&event.WorkspaceID, &event.Challenge, &event.Version, &event.Verdict,
			&started, &passed, &failed)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AttemptEvent{}, ErrNotFound
		}
		return AttemptEvent{}, err
	}
	event.StartedAt, _ = parseTime(started)
	if passed.Valid {
		value := int(passed.Int64)
		event.Passed = &value
	}
	if failed.Valid {
		value := int(failed.Int64)
		event.Failed = &value
	}
	return event, nil
}
