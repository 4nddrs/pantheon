package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/4nddrs/pantheon/internal/app"
	"github.com/4nddrs/pantheon/internal/buildinfo"
	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/challenge"
	"github.com/4nddrs/pantheon/internal/editor"
	"github.com/4nddrs/pantheon/internal/store"
	"github.com/4nddrs/pantheon/internal/tui"
)

// tuiAdapter is the only bridge between the interface and the application. All
// I/O lives here or below, which is what keeps rendering a pure function of state.
type tuiAdapter struct {
	runtime *app.App
}

func (a tuiAdapter) BuildInfo() string { return buildinfo.Short() }

func (a tuiAdapter) WorkspaceDirFor(challengeID string) string {
	return filepath.Join(a.runtime.Paths.WorkspacesDir(), challengeID)
}

func (a tuiAdapter) Catalog(ctx context.Context) (*catalog.Catalog, error) {
	return a.runtime.LoadCachedCatalog()
}

func (a tuiAdapter) Sync(ctx context.Context) (tui.SyncResult, error) {
	report, err := a.runtime.Sync(ctx, false)
	if err != nil {
		return tui.SyncResult{}, err
	}
	return tui.SyncResult{
		CatalogVersion: report.CatalogVersion,
		Changed:        report.Changed,
		Offline:        report.Offline,
		Warning:        report.Warning,
		Challenges:     report.Challenges,
		Added:          report.Added,
		Removed:        report.Removed,
	}, nil
}

func (a tuiAdapter) Workspaces(ctx context.Context) ([]tui.WorkspaceSummary, error) {
	list, err := a.runtime.Store.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]tui.WorkspaceSummary, 0, len(list))
	for _, entry := range list {
		state := store.StateCreated
		if progress, err := a.runtime.Store.GetProgress(ctx, entry.ID); err == nil {
			state = progress.State
		}

		summary := tui.WorkspaceSummary{
			ID:               entry.ID,
			ChallengeID:      entry.ChallengeID,
			ChallengeVersion: entry.ChallengeVersion,
			Language:         entry.Language,
			Path:             entry.Path,
			State:            state,
			CreatedAt:        entry.CreatedAt,
			LastOpenedAt:     entry.LastOpenedAt,
		}
		if last, err := a.runtime.Store.LastAttempt(ctx, entry.ID); err == nil {
			summary.Last = &tui.Attempt{
				Challenge: last.Challenge,
				Version:   last.Version,
				Verdict:   last.Verdict,
				StartedAt: last.StartedAt,
				Passed:    last.Passed,
				Failed:    last.Failed,
			}
		}
		out = append(out, summary)
	}
	return out, nil
}

func (a tuiAdapter) RecentAttempts(ctx context.Context, limit int) ([]tui.Attempt, error) {
	events, err := a.runtime.Store.RecentAttempts(ctx, limit)
	if err != nil {
		return nil, err
	}

	out := make([]tui.Attempt, 0, len(events))
	for _, event := range events {
		out = append(out, tui.Attempt{
			Challenge: event.Challenge,
			Version:   event.Version,
			Verdict:   event.Verdict,
			StartedAt: event.StartedAt,
			Passed:    event.Passed,
			Failed:    event.Failed,
		})
	}
	return out, nil
}

func (a tuiAdapter) Detail(ctx context.Context, id string) (tui.Detail, error) {
	cat, err := a.runtime.LoadCachedCatalog()
	if err != nil {
		return tui.Detail{}, err
	}

	var found catalog.Entry
	ok := false
	for _, entry := range cat.Latest() {
		if entry.ID == id {
			found, ok = entry, true
			break
		}
	}
	if !ok {
		return tui.Detail{}, fmt.Errorf("challenge %q is not in the catalog", id)
	}

	detail := tui.Detail{Entry: found}

	// The package is optional here: a challenge can be inspected before it is
	// installed, and saying so is more useful than refusing to render.
	if dir, cached := a.runtime.Pkg.Cached(found.ID, found.Version); cached {
		if manifest, err := challenge.LoadFromDir(dir); err == nil {
			detail.Installed = true
			detail.Authors = manifest.Authors
			detail.License = manifest.License
			detail.Tags = manifest.Tags
			detail.Instructions = readMarkdown(dir, manifest.Instructions)
			detail.Hints = readMarkdown(dir, manifest.Hints)
		}
	}

	if workspacePath, err := a.workspacePathFor(ctx, id); err == nil {
		detail.WorkspacePath = workspacePath
	}
	return detail, nil
}

func (a tuiAdapter) Start(ctx context.Context, id, language string) (tui.StartResult, error) {
	report, err := a.runtime.Start(ctx, id, language)
	if err != nil {
		return tui.StartResult{}, err
	}

	result := tui.StartResult{
		Workspace:  report.Workspace,
		Challenge:  report.Challenge,
		Version:    report.Version,
		Language:   report.Language,
		Downloaded: report.Downloaded,
	}
	if report.Toolchain != nil && !report.Toolchain.Available {
		result.ToolchainHint = report.Toolchain.Hint
	}
	return result, nil
}

func (a tuiAdapter) Test(ctx context.Context, workspacePath string) (tui.TestResultView, error) {
	report, err := a.runtime.Test(ctx, workspacePath)
	if err != nil {
		var required *app.ConsentRequiredError
		if errors.As(err, &required) {
			return tui.TestResultView{}, &tui.ConsentRequired{
				Challenge: required.Challenge,
				Version:   required.Version,
				Language:  required.Language,
				Authors:   required.Authors,
			}
		}
		return tui.TestResultView{}, err
	}
	return tui.TestResultView{
		Challenge: report.Challenge,
		Version:   report.Version,
		Language:  report.Language,
		Workspace: report.Workspace,
		Result:    report.Result,
		Toolchain: report.Toolchain,
	}, nil
}

func (a tuiAdapter) AcceptConsent(ctx context.Context, challengeID, version string) error {
	return a.runtime.AcceptConsent(ctx, challengeID, version)
}

func (a tuiAdapter) EditorFor(dir string) (editor.Spec, bool) {
	choice := a.runtime.EditorChoice()
	if strings.TrimSpace(choice.Command) == "" {
		return editor.Spec{}, false
	}
	return editor.Spec{Command: choice.Command, Dir: dir}, true
}

// workspacePathFor returns the recorded workspace path for a challenge.
func (a tuiAdapter) workspacePathFor(ctx context.Context, challengeID string) (string, error) {
	list, err := a.runtime.Store.ListWorkspaces(ctx)
	if err != nil {
		return "", err
	}
	for _, entry := range list {
		if entry.ChallengeID == challengeID {
			return entry.Path, nil
		}
	}
	return "", errors.New("no workspace")
}

// readMarkdown loads a package-relative Markdown file, tolerating absence: the
// detail screen degrades to a shorter view rather than an error.
func readMarkdown(root, rel string) string {
	if rel == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	return string(data)
}
