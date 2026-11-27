package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// HasConsent reports whether this machine has accepted the content of one
// challenge version for execution (ADR-014).
//
// The question is keyed by (challenge, version) because packages are immutable
// once published: the same pair always names the same bytes.
func (s *Store) HasConsent(ctx context.Context, challengeID, version string) (bool, error) {
	var accepted string
	err := s.db.QueryRowContext(ctx,
		`SELECT accepted_at FROM consents WHERE challenge_id = ? AND version = ?`,
		challengeID, version).Scan(&accepted)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// RecordConsent stores acceptance of one challenge version. It is idempotent: a
// second acceptance keeps the first timestamp, because that is when the user
// actually agreed.
func (s *Store) RecordConsent(ctx context.Context, challengeID, version string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO consents (challenge_id, version, accepted_at) VALUES (?, ?, ?)
		ON CONFLICT(challenge_id, version) DO NOTHING`,
		challengeID, version, formatTime(now))
	return err
}

// ConsentAcceptedAt returns when a challenge version was accepted, or ErrNotFound.
func (s *Store) ConsentAcceptedAt(ctx context.Context, challengeID, version string) (time.Time, error) {
	var accepted string
	err := s.db.QueryRowContext(ctx,
		`SELECT accepted_at FROM consents WHERE challenge_id = ? AND version = ?`,
		challengeID, version).Scan(&accepted)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, ErrNotFound
		}
		return time.Time{}, err
	}
	return parseTime(accepted)
}
