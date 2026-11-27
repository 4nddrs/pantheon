package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/editor"
)

// Async results. Each carries its error rather than swallowing it, so the footer
// can explain what failed instead of showing a blank screen.
type (
	catalogLoadedMsg struct {
		catalog *catalog.Catalog
		err     error
	}
	workspacesLoadedMsg struct {
		workspaces []WorkspaceSummary
		err        error
	}
	attemptsLoadedMsg struct {
		attempts []Attempt
		err      error
	}
	detailLoadedMsg struct {
		detail *Detail
		err    error
	}
	briefLoadedMsg struct {
		detail *Detail
		err    error
	}
	startedMsg struct {
		result StartResult
		err    error
	}
	testedMsg struct {
		view TestResultView
		err  error
	}
	consentedMsg struct {
		err error
	}
	syncedMsg struct {
		result SyncResult
		err    error
	}
	editorReturnedMsg struct {
		err error
	}
)

// introTickMsg advances the masthead entrance. It is decorative and nothing waits
// on it: if the tick never arrives, the mark is simply drawn by the -1 state.
type introTickMsg struct{}

// introStep is how many columns appear per frame. A sixth of the mark every 18ms
// gives a ~430ms wipe whatever the width: visible, and over before it becomes a
// wait. Nothing waits on it.
const introStep = 3

func introTick() tea.Cmd {
	return tea.Tick(18*time.Millisecond, func(time.Time) tea.Msg { return introTickMsg{} })
}

// Every command runs in its own goroutine, managed by Bubble Tea. No handler
// blocks the render loop.

func loadCatalog(svc Service) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		cat, err := svc.Catalog(ctx)
		return catalogLoadedMsg{catalog: cat, err: err}
	}
}

func loadWorkspaces(svc Service) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		list, err := svc.Workspaces(ctx)
		return workspacesLoadedMsg{workspaces: list, err: err}
	}
}

func loadAttempts(svc Service, limit int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		attempts, err := svc.RecentAttempts(ctx, limit)
		return attemptsLoadedMsg{attempts: attempts, err: err}
	}
}

func loadDetail(svc Service, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		detail, err := svc.Detail(ctx, id)
		return detailLoadedMsg{detail: &detail, err: err}
	}
}

// loadBrief loads the challenge statement for the workspace screen without
// navigating anywhere: the workspace is where you read and run, not where you browse.
func loadBrief(svc Service, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		detail, err := svc.Detail(ctx, id)
		return briefLoadedMsg{detail: &detail, err: err}
	}
}

func startChallenge(svc Service, id, language string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		result, err := svc.Start(ctx, id, language)
		return startedMsg{result: result, err: err}
	}
}

func runTests(svc Service, workspacePath string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		view, err := svc.Test(ctx, workspacePath)
		return testedMsg{view: view, err: err}
	}
}

// startTests asks for a run and remembers which workspace it was for, so a
// consent prompt can resume exactly the run it interrupted.
func (m *Model) startTests(workspacePath string) tea.Cmd {
	m.testPath = workspacePath
	m.loading = true
	m.err = nil
	return tea.Batch(runTests(m.svc, workspacePath), m.spinner.Tick)
}

func grantConsent(svc Service, challengeID, version string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		return consentedMsg{err: svc.AcceptConsent(ctx, challengeID, version)}
	}
}

func runSync(svc Service) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		result, err := svc.Sync(ctx)
		return syncedMsg{result: result, err: err}
	}
}

// editorCommand suspends the TUI and hands the terminal to the editor. Bubble Tea
// restores the screen when it returns, which is why an external editor and a full
// screen program can coexist.
func editorCommand(m *Model, dir string) tea.Cmd {
	spec, ok := m.svc.EditorFor(dir)
	if !ok {
		m.err = errNoEditor
		return nil
	}
	cmd, err := editor.Command(spec)
	if err != nil {
		m.err = err
		return nil
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return editorReturnedMsg{err: err}
	})
}
