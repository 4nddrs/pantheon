// Package workspace owns the lifecycle metadata of a user project directory.
//
// A workspace is two things that must never disagree: a directory on disk and a
// row in the database. The directory also carries its own state file so that a
// workspace restored from a backup, copied between machines, or orphaned by a
// database reset still knows what it is. Divergence is surfaced, never resolved
// silently (ADR-006).
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/4nddrs/pantheon/internal/security"
)

// StateFile is the metadata file written inside every workspace.
const StateFile = ".pantheon-state.json"

// StateSchema is the current state-file version.
const StateSchema = 1

// State is a workspace's self-description.
type State struct {
	Schema           int        `json:"schema"`
	ChallengeID      string     `json:"challenge_id"`
	ChallengeVersion string     `json:"challenge_version"`
	Language         string     `json:"language"`
	CreatedAt        time.Time  `json:"created_at"`
	LastOpenedAt     *time.Time `json:"last_opened_at,omitempty"`
}

var (
	challengeIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	versionPattern     = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)`)
)

// ErrNoState is returned when a directory has no state file.
var ErrNoState = errors.New("workspace state file not found")

// Validate checks a state value in isolation, without touching the filesystem.
func (s State) Validate() error {
	if s.Schema != StateSchema {
		return fmt.Errorf("unsupported state schema %d (this build understands %d)", s.Schema, StateSchema)
	}
	if !challengeIDPattern.MatchString(s.ChallengeID) {
		return fmt.Errorf("invalid challenge id %q", s.ChallengeID)
	}
	if !versionPattern.MatchString(s.ChallengeVersion) {
		return fmt.Errorf("invalid challenge version %q", s.ChallengeVersion)
	}
	if s.Language == "" {
		return errors.New("language is empty")
	}
	if s.CreatedAt.IsZero() {
		return errors.New("created_at is zero")
	}
	return nil
}

// ReadState loads and validates the state file of a workspace directory.
func ReadState(dir string) (State, error) {
	path := filepath.Join(dir, StateFile)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, ErrNoState
		}
		return State{}, err
	}

	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := state.Validate(); err != nil {
		return State{}, fmt.Errorf("%s: %w", path, err)
	}
	return state, nil
}

// WriteState writes the state file atomically, so an interrupted write cannot
// leave a workspace with a half-written identity.
func WriteState(dir string, state State) error {
	if err := state.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".pantheon-state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, filepath.Join(dir, StateFile))
}

// DirName is the directory name a workspace for a challenge should use. The
// challenge id is already a safe slug, but this is the single place that decides,
// so a future naming rule has one call site.
func DirName(challengeID string) (string, error) {
	if !challengeIDPattern.MatchString(challengeID) {
		return "", fmt.Errorf("invalid challenge id %q", challengeID)
	}
	return challengeID, nil
}

// PathFor returns the workspace directory for a challenge inside a workspaces
// root, verifying the result is contained.
func PathFor(workspacesRoot, challengeID string) (string, error) {
	name, err := DirName(challengeID)
	if err != nil {
		return "", err
	}
	return security.JoinWithin(workspacesRoot, name)
}
