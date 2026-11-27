package app

import (
	"context"
	"fmt"
	"time"

	"github.com/4nddrs/pantheon/internal/challenge"
	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/store"
	"github.com/4nddrs/pantheon/internal/workspace"
)

// TestReport is the outcome of one test run, including what was persisted.
type TestReport struct {
	Workspace string
	Challenge string
	Version   string
	Language  string
	Result    runner.Result
	Toolchain runner.Toolchain
	AttemptID int64
}

// Test runs the pinned challenge's suite against a workspace.
//
// The suite comes from the immutable package cache, never from the workspace, so
// editing test files cannot weaken the result.
func (a *App) Test(ctx context.Context, dir string) (*TestReport, error) {
	wsDir, state, err := workspace.Find(dir)
	if err != nil {
		return nil, err
	}

	pkgDir, cached := a.Pkg.Cached(state.ChallengeID, state.ChallengeVersion)
	if !cached {
		return nil, fmt.Errorf(
			"the package for %s@%s is not in the cache\nRun `pantheon start %s` again to re-download it; your code is untouched",
			state.ChallengeID, state.ChallengeVersion, state.ChallengeID)
	}

	manifest, err := challenge.LoadFromDir(pkgDir)
	if err != nil {
		return nil, fmt.Errorf("cached package is unusable: %w", err)
	}
	lang, ok := manifest.LanguageByID(state.Language)
	if !ok {
		return nil, fmt.Errorf("%s@%s no longer declares the %s language",
			state.ChallengeID, state.ChallengeVersion, state.Language)
	}

	// The gate (ADR-014): this exact content has to be accepted before anything is
	// built, run, or recorded. The author list comes from the cached manifest, the
	// same bytes that will execute.
	accepted, err := a.Store.HasConsent(ctx, state.ChallengeID, state.ChallengeVersion)
	if err != nil {
		return nil, err
	}
	if !accepted {
		return nil, &ConsentRequiredError{
			Challenge: state.ChallengeID,
			Version:   state.ChallengeVersion,
			Language:  state.Language,
			Authors:   manifest.Authors,
		}
	}

	r, ok := a.Runner.Lookup(lang.Runner)
	if !ok {
		return nil, fmt.Errorf("no runner is available for %q in this build (available: %v)",
			lang.Runner, a.Runner.IDs())
	}

	testsDir, err := containedJoin(pkgDir, lang.Tests)
	if err != nil {
		return nil, err
	}

	report := &TestReport{
		Workspace: wsDir,
		Challenge: state.ChallengeID,
		Version:   state.ChallengeVersion,
		Language:  state.Language,
		Toolchain: r.Probe(ctx, a.Exec),
	}

	if !report.Toolchain.Available {
		// A missing toolchain is not a failing test and must not be recorded as
		// one. It is still an attempt: the user did try.
		report.Result = runner.Result{
			Verdict: runner.VerdictToolchainMissing,
			Stderr:  report.Toolchain.Hint,
		}
		report.AttemptID = a.record(ctx, wsDir, report.Result)
		return report, nil
	}

	timeout := time.Duration(manifest.Validation.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	maxBytes := int64(0)
	if manifest.Validation.MaxOutputBytes != nil {
		maxBytes = int64(*manifest.Validation.MaxOutputBytes)
	}

	result, err := r.Run(ctx, a.Exec, runner.Input{
		WorkspaceDir:  wsDir,
		TestsDir:      testsDir,
		Language:      state.Language,
		Timeout:       timeout,
		MaxBytes:      maxBytes,
		BuildCacheDir: a.BuildCacheDir(),
		SandboxDir:    a.Paths.Cache + "/sandbox",
	})
	if err != nil {
		return nil, err
	}

	report.Result = result
	report.AttemptID = a.record(ctx, wsDir, result)
	return report, nil
}

// record persists the attempt and moves progress forward. Failures are recorded
// too: a history that only remembers successes is a leaderboard, not a record.
func (a *App) record(ctx context.Context, wsDir string, result runner.Result) int64 {
	now := a.nowOr()

	ws, err := a.Store.GetWorkspaceByPath(ctx, wsDir)
	if err != nil {
		return 0
	}

	var passed, failed *int
	if p, f, known := result.Counts(); known {
		passed, failed = &p, &f
	}

	id, err := a.Store.RecordAttempt(ctx, store.Attempt{
		WorkspaceID: ws.ID,
		StartedAt:   now,
		DurationMS:  result.Duration.Milliseconds(),
		Verdict:     string(result.Verdict),
		ExitCode:    result.ExitCode,
		TestsPassed: passed,
		TestsFailed: failed,
	})
	if err != nil {
		return 0
	}

	state := store.StateAttempted
	if result.Verdict == runner.VerdictPass {
		state = store.StateCompleted
	}
	_ = a.Store.SetProgress(ctx, ws.ID, state, now)
	return id
}
