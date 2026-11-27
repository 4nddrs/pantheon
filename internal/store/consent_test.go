package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenMemory()
	if err != nil {
		t.Fatalf("opening storage: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestConsentIsNotAssumed(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	ok, err := s.HasConsent(ctx, "build-your-own-grep", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a fresh installation must not have accepted any code")
	}

	if _, err := s.ConsentAcceptedAt(ctx, "build-your-own-grep", "1.0.0"); !errors.Is(err, ErrNotFound) {
		t.Errorf("ConsentAcceptedAt for an unaccepted version = %v, want ErrNotFound", err)
	}
}

func TestConsentIsPerChallengeVersionAndIdempotent(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	first := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	if err := s.RecordConsent(ctx, "build-your-own-grep", "1.0.0", first); err != nil {
		t.Fatal(err)
	}

	ok, err := s.HasConsent(ctx, "build-your-own-grep", "1.0.0")
	if err != nil || !ok {
		t.Fatalf("HasConsent = %v, %v; want true", ok, err)
	}

	// A new version is new bytes: consent for 1.0.0 says nothing about 1.1.0.
	if ok, _ := s.HasConsent(ctx, "build-your-own-grep", "1.1.0"); ok {
		t.Error("consent must not leak across versions")
	}
	// Nor across challenges.
	if ok, _ := s.HasConsent(ctx, "implement-a-hashmap", "1.0.0"); ok {
		t.Error("consent must not leak across challenges")
	}

	// Re-recording keeps the first acceptance: that is when the user agreed.
	later := first.Add(48 * time.Hour)
	if err := s.RecordConsent(ctx, "build-your-own-grep", "1.0.0", later); err != nil {
		t.Fatal(err)
	}
	accepted, err := s.ConsentAcceptedAt(ctx, "build-your-own-grep", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if !accepted.Equal(first) {
		t.Errorf("accepted_at moved to %s; the first acceptance should stand", accepted)
	}
}

func TestConsentSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/pantheon.db"
	ctx := context.Background()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordConsent(ctx, "build-your-own-shell", "1.0.0", time.Now()); err != nil {
		t.Fatal(err)
	}
	s.Close()

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()

	ok, err := reopened.HasConsent(ctx, "build-your-own-shell", "1.0.0")
	if err != nil || !ok {
		t.Fatalf("consent did not survive a reopen: %v, %v", ok, err)
	}
}
