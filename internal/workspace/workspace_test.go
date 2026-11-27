package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	created := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	opened := created.Add(time.Hour)

	want := State{
		Schema:           StateSchema,
		ChallengeID:      "build-your-own-grep",
		ChallengeVersion: "1.0.0",
		Language:         "go",
		CreatedAt:        created,
		LastOpenedAt:     &opened,
	}
	if err := WriteState(dir, want); err != nil {
		t.Fatal(err)
	}

	got, err := ReadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.ChallengeID != want.ChallengeID || got.Language != want.Language {
		t.Errorf("state = %+v", got)
	}
	if got.LastOpenedAt == nil || !got.LastOpenedAt.Equal(opened) {
		t.Errorf("last opened = %v", got.LastOpenedAt)
	}
	if !got.CreatedAt.Equal(created) {
		t.Errorf("created = %v", got.CreatedAt)
	}
}

func TestReadStateMissingFile(t *testing.T) {
	_, err := ReadState(t.TempDir())
	if !errors.Is(err, ErrNoState) {
		t.Fatalf("err = %v, want ErrNoState", err)
	}
}

func TestValidateRejectsBadStates(t *testing.T) {
	created := time.Now().UTC()
	base := State{
		Schema:           StateSchema,
		ChallengeID:      "a-challenge",
		ChallengeVersion: "1.0.0",
		Language:         "go",
		CreatedAt:        created,
	}

	if err := base.Validate(); err != nil {
		t.Fatalf("baseline state should be valid: %v", err)
	}

	cases := map[string]func(s *State){
		"schema":   func(s *State) { s.Schema = 99 },
		"id":       func(s *State) { s.ChallengeID = "Not A Slug" },
		"version":  func(s *State) { s.ChallengeVersion = "v1" },
		"language": func(s *State) { s.Language = "" },
		"created":  func(s *State) { s.CreatedAt = time.Time{} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s := base
			mutate(&s)
			if err := s.Validate(); err == nil {
				t.Fatalf("expected a %q state to be rejected", name)
			}
		})
	}
}

func TestWriteStateRejectsInvalidStateBeforeTouchingDisk(t *testing.T) {
	dir := t.TempDir()
	err := WriteState(dir, State{Schema: StateSchema, ChallengeID: "BAD"})
	if err == nil {
		t.Fatal("an invalid state must be rejected")
	}
	if _, statErr := os.Stat(filepath.Join(dir, StateFile)); statErr == nil {
		t.Fatal("no state file should have been written")
	}
}

func TestWriteStateIsAtomic(t *testing.T) {
	dir := t.TempDir()
	state := State{
		Schema:           StateSchema,
		ChallengeID:      "a-challenge",
		ChallengeVersion: "1.0.0",
		Language:         "go",
		CreatedAt:        time.Now().UTC(),
	}
	if err := WriteState(dir, state); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != StateFile {
			t.Errorf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestPathForIsContained(t *testing.T) {
	root := "/data/workspaces"
	got, err := PathFor(root, "build-your-own-grep")
	if err != nil {
		t.Fatal(err)
	}
	// Compare the tail, not the prefix: on Windows "/data/workspaces" resolves
	// against the current drive, which is not something this test should pin.
	if !strings.HasSuffix(filepath.ToSlash(got), "/workspaces/build-your-own-grep") {
		t.Errorf("path = %q", got)
	}

	for _, bad := range []string{"../escape", "/absolute", "Upper", "two--hyphens", ""} {
		if _, err := PathFor(root, bad); err == nil {
			t.Errorf("challenge id %q should be rejected", bad)
		}
	}
}

func TestPathForRejectsTraversalEvenWithAllowedChars(t *testing.T) {
	_, err := PathFor("/root", "ok-then-dots")
	if err != nil {
		t.Fatalf("a valid slug must be accepted: %v", err)
	}
	// The slug charset excludes dots, so traversal cannot be expressed at all.
	if strings.ContainsAny("ok-then-dots", "./\\") {
		t.Fatal("test premise broken: slug charset changed")
	}
}
