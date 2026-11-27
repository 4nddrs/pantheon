package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "pantheon.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenAppliesMigrations(t *testing.T) {
	s := newStore(t)

	version, err := s.SchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	if version < 1 {
		t.Fatalf("schema version = %d, want at least 1", version)
	}

	var applied int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != version {
		t.Errorf("schema_migrations rows = %d, want %d", applied, version)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	s := newStore(t)
	before, err := s.SchemaVersion()
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		if err := s.Migrate(context.Background()); err != nil {
			t.Fatalf("re-migrating failed: %v", err)
		}
	}

	after, err := s.SchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("schema version changed from %d to %d across re-migration", before, after)
	}

	var rows int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != after {
		t.Errorf("re-migration duplicated migration rows: %d rows for version %d", rows, after)
	}
}

func TestEveryDocumentedTableExists(t *testing.T) {
	s := newStore(t)
	for _, table := range []string{
		"challenges", "challenge_versions", "workspaces",
		"progress", "sessions", "attempts", "preferences",
	} {
		if _, err := s.CountRows(context.Background(), table); err != nil {
			t.Errorf("table %q is missing: %v", table, err)
		}
	}
}

func TestCountRowsRejectsUnknownTable(t *testing.T) {
	s := newStore(t)
	if _, err := s.CountRows(context.Background(), "users; DROP TABLE challenges"); err != nil {
		return // an error is the correct outcome
	}
	t.Fatal("an unknown table name must be rejected, not interpolated")
}

func TestChallengeRoundTrip(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	minutes := 120

	want := Challenge{
		ID:            "build-your-own-grep",
		Title:         "Build your own grep",
		Subtitle:      "A pattern-matching engine",
		Description:   "Implement the matching core of grep.",
		Category:      "low-level",
		Difficulty:    "intermediate",
		EstimatedTime: &minutes,
		Tags:          []string{"cli", "regexp"},
		Authors:       []string{"Pantheon"},
		License:       "MIT",
		UpdatedAt:     now,
	}
	if err := s.UpsertChallenge(ctx, want); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetChallenge(ctx, want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != want.Title || got.Category != want.Category {
		t.Errorf("got %+v", got)
	}
	if got.EstimatedTime == nil || *got.EstimatedTime != minutes {
		t.Errorf("estimated time = %v", got.EstimatedTime)
	}
	if len(got.Tags) != 2 || got.Tags[1] != "regexp" {
		t.Errorf("tags = %v", got.Tags)
	}

	// Upsert must update rather than duplicate.
	want.Title = "Renamed"
	if err := s.UpsertChallenge(ctx, want); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListChallenges(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Title != "Renamed" {
		t.Errorf("list = %+v", list)
	}
}

func TestGetChallengeNotFound(t *testing.T) {
	s := newStore(t)
	if _, err := s.GetChallenge(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestChallengeVersionUpsertPreservesInstallation(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)

	if err := s.UpsertChallenge(ctx, Challenge{ID: "c", Title: "C", Category: "algorithms",
		Difficulty: "beginner", UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}

	version := ChallengeVersion{
		ChallengeID:   "c",
		Version:       "1.0.0",
		SpecVersion:   "1.0",
		Languages:     []string{"go"},
		PackageURL:    "challenges/c/1.0.0.tar.gz",
		PackageSHA256: "abc",
		PackageSize:   100,
	}
	if err := s.UpsertChallengeVersion(ctx, version); err != nil {
		t.Fatal(err)
	}

	// Now record it as installed, then re-sync the metadata without the
	// installation timestamp: the installed state must survive, because a
	// metadata refresh is not an uninstall.
	version.InstalledAt = &now
	if err := s.UpsertChallengeVersion(ctx, version); err != nil {
		t.Fatal(err)
	}

	version.InstalledAt = nil
	version.PackageSHA256 = "def"
	if err := s.UpsertChallengeVersion(ctx, version); err != nil {
		t.Fatal(err)
	}

	versions, err := s.ListChallengeVersions(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 1 {
		t.Fatalf("versions = %d, want 1", len(versions))
	}
	if versions[0].InstalledAt == nil {
		t.Error("installation record was lost by a metadata refresh")
	}
	if versions[0].PackageSHA256 != "def" {
		t.Errorf("sha = %q, want the refreshed value", versions[0].PackageSHA256)
	}
}

func TestWorkspaceLifecycle(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)

	id, err := s.CreateWorkspace(ctx, Workspace{
		ChallengeID:      "build-your-own-grep",
		ChallengeVersion: "1.0.0",
		Language:         "go",
		Path:             "/data/workspaces/build-your-own-grep",
	}, now)
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.GetWorkspaceByPath(ctx, "/data/workspaces/build-your-own-grep")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id || got.Language != "go" {
		t.Errorf("workspace = %+v", got)
	}

	// A workspace starts in the created state.
	progress, err := s.GetProgress(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if progress.State != StateCreated {
		t.Errorf("initial state = %q, want %q", progress.State, StateCreated)
	}

	// Completing records a timestamp...
	if err := s.SetProgress(ctx, id, StateCompleted, now); err != nil {
		t.Fatal(err)
	}
	progress, err = s.GetProgress(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if progress.State != StateCompleted || progress.CompletedAt == nil {
		t.Errorf("progress = %+v", progress)
	}

	// ...and leaving the completed state clears it, so state and timestamp cannot
	// disagree.
	if err := s.SetProgress(ctx, id, StateAttempted, now); err != nil {
		t.Fatal(err)
	}
	progress, err = s.GetProgress(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if progress.CompletedAt != nil {
		t.Errorf("completed_at should be cleared, got %v", progress.CompletedAt)
	}
}

func TestWorkspacePathIsUnique(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Now()

	workspace := Workspace{ChallengeID: "c", ChallengeVersion: "1.0.0", Language: "go", Path: "/same"}
	if _, err := s.CreateWorkspace(ctx, workspace, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateWorkspace(ctx, workspace, now); err == nil {
		t.Fatal("two workspaces at the same path must be rejected")
	}
}

func TestProgressCascadesOnWorkspaceDelete(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	id, err := s.CreateWorkspace(ctx, Workspace{
		ChallengeID: "c", ChallengeVersion: "1.0.0", Language: "go", Path: "/w",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.DB().ExecContext(ctx, `DELETE FROM workspaces WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetProgress(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("progress should have been cascaded away, got err = %v", err)
	}
}

func TestSessions(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	start := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)

	id, err := s.RecordSession(ctx, Session{Kind: "browse", StartedAt: start})
	if err != nil {
		t.Fatal(err)
	}
	end := start.Add(5 * time.Minute)
	if err := s.EndSession(ctx, id, end); err != nil {
		t.Fatal(err)
	}

	sessions, err := s.ListSessions(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("sessions = %d, want 1", len(sessions))
	}
	if sessions[0].EndedAt == nil {
		t.Error("ended_at was not stored")
	}
}

func TestAttemptUnknownCountsStayUnknown(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	workspaceID, err := s.CreateWorkspace(ctx, Workspace{
		ChallengeID: "c", ChallengeVersion: "1.0.0", Language: "go", Path: "/w",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.RecordAttempt(ctx, Attempt{
		WorkspaceID: workspaceID,
		StartedAt:   time.Now(),
		DurationMS:  1500,
		Verdict:     "pass",
	}); err != nil {
		t.Fatal(err)
	}

	attempts, err := s.ListAttempts(ctx, workspaceID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(attempts) != 1 {
		t.Fatalf("attempts = %d", len(attempts))
	}
	// Nil means "the runner could not attribute results". It must never be
	// coerced to zero, which would read as "no tests ran".
	if attempts[0].TestsPassed != nil || attempts[0].TestsFailed != nil {
		t.Errorf("unknown counts became %v/%v", attempts[0].TestsPassed, attempts[0].TestsFailed)
	}

	passed, failed := 4, 2
	if _, err := s.RecordAttempt(ctx, Attempt{
		WorkspaceID: workspaceID, StartedAt: time.Now(), Verdict: "fail",
		TestsPassed: &passed, TestsFailed: &failed,
	}); err != nil {
		t.Fatal(err)
	}
	attempts, err = s.ListAttempts(ctx, workspaceID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(attempts) != 2 || attempts[0].TestsPassed == nil || *attempts[0].TestsPassed != 4 {
		t.Errorf("known counts not round-tripped: %+v", attempts)
	}
}

func TestPreferences(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Now()

	if err := s.SetPreference(ctx, "theme", "nord", now); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPreference(ctx, "theme", "gruvbox", now); err != nil {
		t.Fatal(err)
	}

	value, err := s.GetPreference(ctx, "theme")
	if err != nil {
		t.Fatal(err)
	}
	if value != "gruvbox" {
		t.Errorf("preference = %q", value)
	}

	if _, err := s.GetPreference(ctx, "absent"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
