package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/ui"
)

func (m *Model) updateWorkspace(msg tea.KeyMsg) tea.Cmd {
	if m.workspace == nil {
		return nil
	}

	switch {
	case matches(msg, m.keys.Test):
		return m.startTests(m.workspace.Path)
	case matches(msg, m.keys.Edit):
		return editorCommand(m, m.workspace.Path)
	case matches(msg, m.keys.Down):
		m.scrollBrief(1)
	case matches(msg, m.keys.Up):
		m.scrollBrief(-1)
	}
	return nil
}

// viewWorkspace is the workbench: the statement on the left, the environment and the
// last run on the right. Below 100 columns the panes stack.
func (m *Model) viewWorkspace() string {
	if m.workspace == nil {
		return m.theme.Empty(m.glyphs,
			"No workspace selected.", "Press 2 and choose a challenge, or 1 to see today's.")
	}

	theme, g, width := m.theme, m.glyphs, m.contentWidth()

	body := m.bodyLines()
	if body < 8 {
		body = 8
	}

	if width < 84 {
		// Stacked: the environment first, and the brief gets what is left after the
		// separator, so the pair fits the window instead of being clipped.
		envHeight := ui.Clamp(m.environmentLines()+4, 8, body-8)
		briefHeight := body - envHeight - 1
		return ui.JoinVertical(
			theme.PanelSize(g, "environment", m.environmentContent(width), width,
				envHeight, ui.PanelFocused),
			theme.PanelSize(g, "brief", m.briefContent(width), width, briefHeight,
				ui.PanelDefault))
	}

	briefWidth := ui.Clamp(width*56/100, 50, 110)
	envWidth := width - briefWidth - 2

	return ui.JoinColumns(
		theme.PanelSize(g, "brief", m.briefContent(briefWidth), briefWidth, body,
			ui.PanelFocused),
		briefWidth, 2,
		theme.PanelSize(g, "environment", m.environmentContent(envWidth), envWidth, body,
			ui.PanelDefault))
}

// environmentContent is the right pane: where the code lives, what opens it, and what
// the last run found.
func (m *Model) environmentContent(width int) string {
	theme, g := m.theme, m.glyphs
	ws := m.workspace
	paneWidth := ui.Clamp(width-6, 12, width)

	head := theme.Title(ui.Truncate(ws.ChallengeID, paneWidth, g.Ellipsis)) + "\n" +
		theme.Muted(ws.ChallengeVersion) + theme.Faint("  "+g.Dot+"  ") +
		theme.Lavender(ws.Language) + theme.Faint("  "+g.Dot+"  ") + m.stateLabel(ws.State)

	editor := "not configured"
	if spec, ok := m.svc.EditorFor(ws.Path); ok {
		editor = theme.Lavender(spec.Command)
	}

	fields := theme.Field(g, "files", ui.Truncate(ws.Path, paneWidth-10, g.Ellipsis), 8) + "\n" +
		theme.Field(g, "editor", editor, 8)

	var blocks []string
	blocks = append(blocks, head, fields)
	blocks = append(blocks, m.lastRunBlock(paneWidth))
	blocks = append(blocks, theme.Action("t", "run tests")+"   "+theme.Action("e", "editor"))
	return ui.JoinVertical(blocks...)
}

// environmentLines is the natural height of the environment pane.
func (m *Model) environmentLines() int {
	return 9 + m.lastRunLines()
}

func (m *Model) lastRunLines() int {
	if m.results == nil || m.workspace == nil || m.results.Workspace != m.workspace.Path {
		return 1
	}
	lines := 2
	for range m.results.Result.Tests {
		if lines >= 6 {
			break
		}
		lines++
	}
	return lines
}

// lastRunSummary is the count without the per-test detail, for runs recorded in a
// previous session.
func lastRunSummary(attempt *Attempt) string {
	if attempt.Passed == nil || attempt.Failed == nil {
		return "checks ran without detail"
	}
	passed, total := *attempt.Passed, *attempt.Passed+*attempt.Failed
	if passed == total && total > 0 {
		return fmt.Sprintf("all %d checks green", total)
	}
	return fmt.Sprintf("%d of %d checks green", passed, total)
}

// lastRunBlock is the inline result: verdict, counts, and the first few checks. The
// full list stays on the results screen; this pane is the glance.
func (m *Model) lastRunBlock(width int) string {
	theme, g := m.theme, m.glyphs

	if m.results == nil || m.workspace == nil || m.results.Workspace != m.workspace.Path {
		if m.workspace != nil && m.workspace.Last != nil {
			return theme.Heading("last run") + "\n" +
				theme.Muted(lastRunSummary(m.workspace.Last)) + "\n" +
				theme.Faint(humanAgo(m.workspace.Last.StartedAt))
		}
		return theme.Heading("last run") + "\n" + theme.Faint("no runs yet")
	}

	result := m.results.Result
	passed, failed, known := result.Counts()

	headline := theme.Heading("last run") + "\n"
	switch {
	case result.Verdict == runner.VerdictPass && known:
		headline += theme.Success(fmt.Sprintf("all %d checks green", passed+failed))
	case known:
		headline += theme.Muted(fmt.Sprintf("%d of %d checks green", passed, passed+failed))
	case result.Verdict == runner.VerdictTimeout:
		headline += theme.Warning("timed out")
	case result.Verdict == runner.VerdictToolchainMissing:
		headline += theme.Warning("toolchain missing")
	default:
		headline += theme.Muted("could not run")
	}

	var b strings.Builder
	b.WriteString(headline)
	shown := 0
	for _, test := range result.Tests {
		if shown >= 4 {
			break
		}
		if test.Status == runner.TestPass {
			b.WriteString("\n" + theme.Success(g.Check) + " " +
				theme.Faint(ui.Truncate(test.Name, width-2, g.Ellipsis)))
		} else {
			b.WriteString("\n" + theme.Faint(g.Dot) + " " +
				theme.Muted(ui.Truncate(test.Name, width-2, g.Ellipsis)))
		}
		shown++
	}
	return b.String()
}

func (m *Model) stateLabel(state string) string {
	switch state {
	case "completed":
		return m.theme.Success(state)
	case "attempted":
		return m.theme.Warning(state)
	default:
		return m.theme.Muted(state)
	}
}

// verdictSummary is the one-line form used outside the results screen.
func verdictSummary(theme ui.Theme, g ui.Glyphs, result runner.Result) string {
	passed, failed, known := result.Counts()
	switch result.Verdict {
	case runner.VerdictPass:
		if known {
			return theme.Success(fmt.Sprintf("passed · %d in %s", passed+failed, result.Duration.Round(1_000_000)))
		}
		return theme.Success("passed")
	case runner.VerdictTimeout:
		return theme.Failure("timed out")
	case runner.VerdictToolchainMissing:
		return theme.Warning("toolchain missing")
	case runner.VerdictError:
		return theme.Failure("could not run")
	default:
		if known {
			return theme.Failure(fmt.Sprintf("failed · %d of %d", failed, passed+failed))
		}
		return theme.Failure("failed")
	}
}

func (m *Model) updateResults(msg tea.KeyMsg) tea.Cmd {
	if m.results == nil {
		return nil
	}

	switch {
	case matches(msg, m.keys.Up):
		if m.resultPos > 0 {
			m.resultPos--
		}
	case matches(msg, m.keys.Down):
		if m.resultPos < len(m.results.Result.Tests)-1 {
			m.resultPos++
		}
	case matches(msg, m.keys.Expand):
		m.showLog = !m.showLog
	case matches(msg, m.keys.Test):
		return m.startTests(m.results.Workspace)
	}
	return nil
}

func (m *Model) viewResults() string {
	if m.results == nil {
		return m.margin() + m.theme.Loading(m.spinner.View(), "running tests", m.reducedMotion)
	}

	theme, width := m.theme, m.contentWidth()
	result := m.results.Result

	var blocks []string

	blocks = append(blocks, theme.Title(m.results.Challenge)+
		"  "+theme.Muted(m.results.Version+"  "+m.results.Language))

	blocks = append(blocks, m.verdictHeadline())

	if result.Truncated {
		blocks = append(blocks, theme.Warning("output was truncated"))
	}

	if result.DetailAvailable && len(result.Tests) > 0 {
		blocks = append(blocks, m.testList(width))
	}

	if m.showLog || !result.DetailAvailable {
		if block := m.outputBlock(width); block != "" {
			blocks = append(blocks, block)
		}
	}

	if result.Verdict == runner.VerdictToolchainMissing && m.results.Toolchain.Hint != "" {
		blocks = append(blocks, theme.Muted(m.results.Toolchain.Hint))
	}
	return ui.JoinVertical(blocks...)
}

func (m *Model) verdictHeadline() string {
	theme, g := m.theme, m.glyphs
	result := m.results.Result
	passed, failed, known := result.Counts()
	duration := result.Duration.Round(1_000_000)

	switch result.Verdict {
	case runner.VerdictPass:
		if known {
			return theme.Success(g.Check+" passed") +
				theme.Muted(fmt.Sprintf("   %d test(s) in %s", passed+failed, duration))
		}
		return theme.Success(g.Check + " passed")
	case runner.VerdictTimeout:
		return theme.Failure(g.Cross+" timed out") + theme.Muted("   "+duration.String())
	case runner.VerdictToolchainMissing:
		return theme.Warning("! toolchain missing")
	case runner.VerdictError:
		return theme.Failure(g.Cross+" could not run") + theme.Muted("   "+duration.String())
	default:
		if known {
			return theme.Failure(g.Cross+fmt.Sprintf(" %d failed", failed)) +
				theme.Muted(fmt.Sprintf("   %d passed in %s", passed, duration))
		}
		return theme.Failure(g.Cross + " failed")
	}
}

func (m *Model) testList(width int) string {
	theme, g := m.theme, m.glyphs
	tests := m.results.Result.Tests

	visible := ui.Clamp(m.bodyHeight()-6, 3, len(tests))
	offset := m.scroll(m.resultPos, len(tests), visible)

	var b strings.Builder
	for i := offset; i < offset+visible && i < len(tests); i++ {
		test := tests[i]
		focused := i == m.resultPos

		var marker string
		switch test.Status {
		case runner.TestPass:
			marker = theme.Success(g.Check)
		case runner.TestSkip:
			marker = theme.Muted(g.Dot)
		default:
			marker = theme.Failure(g.Cross)
		}

		name := ui.Truncate(test.Name, width-8, g.Ellipsis)
		if focused {
			b.WriteString("  " + theme.Accent(g.Chevron) + " " + marker + " " + theme.Selected(name) + "\n")
		} else {
			b.WriteString("    " + marker + " " + theme.Body(name) + "\n")
		}

		if test.Message != "" && (focused || test.Status == runner.TestFail) {
			b.WriteString("        " + theme.Muted(ui.Truncate(test.Message, width-10, g.Ellipsis)) + "\n")
		}
	}

	if len(tests) > visible {
		b.WriteString(theme.Faint(fmt.Sprintf("    %d of %d", m.resultPos+1, len(tests))) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m *Model) outputBlock(width int) string {
	theme := m.theme
	result := m.results.Result

	body := result.Stdout
	label := "output"
	if strings.TrimSpace(result.Stderr) != "" {
		body = result.Stderr
		label = "error output"
	}
	if strings.TrimSpace(body) == "" {
		return ""
	}

	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if len(lines) > 12 {
		lines = append(lines[:12], "…")
	}
	for i, line := range lines {
		lines[i] = "  " + ui.Truncate(line, width-2, "…")
	}

	return theme.Heading(label) + "\n" + theme.Muted(strings.Join(lines, "\n"))
}

func (m *Model) updateHistory(msg tea.KeyMsg) tea.Cmd {
	switch {
	case matches(msg, m.keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}
	case matches(msg, m.keys.Down):
		if m.cursor < len(m.workspaces)-1 {
			m.cursor++
		}
	case matches(msg, m.keys.Open):
		if len(m.workspaces) == 0 {
			return nil
		}
		ws := m.workspaces[m.cursor]
		m.workspace = &ws
		m.screen = screenWorkspace
		return m.ensureBrief()
	}
	return nil
}

func (m *Model) viewHistory() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()

	if len(m.workspaces) == 0 {
		return theme.Empty(g,
			"Nothing recorded yet.",
			ui.Wrap("Start a challenge from explore (press e) and it will appear here.", width))
	}

	completed, active := 0, 0
	for _, ws := range m.workspaces {
		if ws.Completed() {
			completed++
		} else {
			active++
		}
	}
	summary := theme.Muted(
		fmt.Sprintf("%d completed  %s  %d in progress", completed, g.Dot, active))

	// The list and the selected workspace share the body, exactly like explore:
	// the screen is for reading, and a pane that stops at its last row leaves the
	// rest of the terminal empty.
	body := m.bodyLines() - 2
	if body < 6 {
		body = 6
	}

	if width < 84 {
		return ui.JoinVertical(summary, theme.PanelSize(g, "workspaces",
			m.workspaceRows(width-6, body-2), width, body, ui.PanelFocused))
	}

	listWidth := ui.Clamp(width*42/100, 44, 64)
	detailWidth := width - listWidth - 2

	list := theme.PanelSize(g, "workspaces", m.workspaceRows(listWidth-6, body-2),
		listWidth, body, ui.PanelFocused)
	detail := theme.PanelSize(g, "workspace", m.workspacePreview(detailWidth-6),
		detailWidth, body, ui.PanelDefault)

	return ui.JoinVertical(summary, ui.JoinColumns(list, listWidth, 2, detail))
}

// workspaceRows renders the history list and scrolls it to the cursor.
func (m *Model) workspaceRows(inner, height int) string {
	theme, g := m.theme, m.glyphs

	visible := height - 2
	if visible < 3 {
		visible = 3
	}
	offset := m.scroll(m.cursor, len(m.workspaces), visible)

	var list strings.Builder
	for i := offset; i < offset+visible && i < len(m.workspaces); i++ {
		ws := m.workspaces[i]
		focused := i == m.cursor

		title := ui.Truncate(ws.ChallengeID, inner-22, g.Ellipsis)
		line := ui.PadRight(title, ui.Clamp(inner-22, 8, 44)) + "  " +
			theme.Muted(ws.ChallengeVersion+"  "+ws.Language)

		switch {
		case theme.CanFill():
			if focused {
				list.WriteString(theme.FillRow("  "+line, inner))
				break
			}
			list.WriteString("  " + line + strings.Repeat(" ",
				ui.Clamp(inner-ui.VisibleWidth(line)-2, 0, inner)))
		case focused:
			list.WriteString(theme.Cursor(true, g, line))
		default:
			list.WriteString(theme.Cursor(false, g, line))
		}
		list.WriteString("\n")
	}
	return strings.TrimRight(list.String(), "\n")
}

// workspacePreview is the right-hand pane of history: the selected workspace.
func (m *Model) workspacePreview(width int) string {
	theme, g := m.theme, m.glyphs
	if len(m.workspaces) == 0 || m.cursor >= len(m.workspaces) {
		return ""
	}
	ws := m.workspaces[m.cursor]

	head := theme.Title(ui.Truncate(ws.ChallengeID, width, g.Ellipsis)) + "\n" +
		theme.Muted(ws.ChallengeVersion) + theme.Faint("  "+g.Dot+"  ") +
		theme.Lavender(ws.Language) + theme.Faint("  "+g.Dot+"  ") + m.stateLabel(ws.State)

	var blocks []string
	blocks = append(blocks, head)
	blocks = append(blocks, theme.Field(g, "location",
		ui.Truncate(ws.Path, width-14, g.Ellipsis), 10))

	if ws.LastOpenedAt != nil {
		blocks = append(blocks, theme.Field(g, "opened", humanAgo(*ws.LastOpenedAt), 10))
	} else {
		blocks = append(blocks, theme.Field(g, "created", ws.CreatedAt.Format("2006-01-02"), 10))
	}

	blocks = append(blocks, theme.Action("enter", "open the workspace"))
	return ui.JoinVertical(blocks...)
}
