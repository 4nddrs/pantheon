// Package tui is Pantheon's interactive terminal frontend.
//
// It renders and routes. Every database read, network call and process launch
// happens behind the Service interface, so the interface stays responsive, the
// screens stay testable, and no rendering function can block on I/O.
package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/editor"
	"github.com/4nddrs/pantheon/internal/runner"
)

// WorkspaceSummary is one workspace as the UI needs it.
type WorkspaceSummary struct {
	ID               int64
	ChallengeID      string
	ChallengeVersion string
	Language         string
	Path             string
	State            string
	CreatedAt        time.Time
	LastOpenedAt     *time.Time
	// Last is the newest attempt, when one exists. It carries real counts, which
	// is the only progress the interface may show.
	Last *Attempt
}

// Attempt is one recorded run, as much of it as the interface shows.
type Attempt struct {
	Challenge string
	Version   string
	Verdict   string
	StartedAt time.Time
	Passed    *int
	Failed    *int
}

// Completed reports whether the workspace has a recorded completion.
func (w WorkspaceSummary) Completed() bool { return w.State == "completed" }

// Detail is everything the challenge screen shows.
type Detail struct {
	Entry catalog.Entry
	// Authors, License and Tags come from the manifest when the package is
	// installed; the catalog carries only what listings need.
	Authors []string
	License string
	Tags    []string
	// Instructions is the rendered-free Markdown body, empty when the package is
	// not installed yet.
	Instructions string
	Hints        string
	Installed    bool
	// WorkspacePath is set when the user already has a workspace for this
	// challenge.
	WorkspacePath string
}

// StartResult is the outcome of creating a workspace.
type StartResult struct {
	Workspace     string
	Challenge     string
	Version       string
	Language      string
	Downloaded    bool
	ToolchainHint string
}

// TestResultView is the outcome of a test run.
type TestResultView struct {
	Challenge string
	Version   string
	Language  string
	Workspace string
	Result    runner.Result
	Toolchain runner.Toolchain
}

// SyncResult is the outcome of a catalog refresh.
type SyncResult struct {
	CatalogVersion string
	Changed        bool
	Offline        bool
	Warning        string
	Challenges     int
	Added          []string
	Removed        []string
}

// ConsentRequired says the interface must ask before this content may run
// (ADR-014). It carries everything the prompt needs, so showing it costs no
// further lookup.
type ConsentRequired struct {
	Challenge string
	Version   string
	Language  string
	Authors   []string
}

func (c *ConsentRequired) Error() string {
	return fmt.Sprintf("%s@%s needs consent before it can run", c.Challenge, c.Version)
}

// Service is everything the TUI may ask the application to do.
//
// Every method takes a context and returns errors rather than panicking: a
// missing catalog is a screen with an explanation, not a crash.
type Service interface {
	// Catalog returns the last known good catalog. It never touches the network.
	Catalog(ctx context.Context) (*catalog.Catalog, error)
	// Sync refreshes the catalog.
	Sync(ctx context.Context) (SyncResult, error)
	// Workspaces lists recorded workspaces, newest first.
	Workspaces(ctx context.Context) ([]WorkspaceSummary, error)
	// RecentAttempts lists the newest runs across every workspace.
	RecentAttempts(ctx context.Context, limit int) ([]Attempt, error)
	// Detail loads the challenge screen for one challenge id.
	Detail(ctx context.Context, id string) (Detail, error)
	// Start creates a workspace for a challenge in a language.
	Start(ctx context.Context, id, language string) (StartResult, error)
	// Test runs the pinned suite against a workspace.
	Test(ctx context.Context, workspacePath string) (TestResultView, error)
	// AcceptConsent records that the user agreed to run one challenge version.
	// Test refuses with *ConsentRequired until this has been called (ADR-014).
	AcceptConsent(ctx context.Context, challengeID, version string) error
	// EditorFor resolves the editor for a workspace. The second result is false
	// when no editor is configured, which the UI reports instead of guessing.
	EditorFor(dir string) (editor.Spec, bool)
	// WorkspaceDirFor returns the directory a challenge would use.
	WorkspaceDirFor(challengeID string) string
	// BuildInfo is the one-line version shown in the header.
	BuildInfo() string
}
