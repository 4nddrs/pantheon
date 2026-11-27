package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/ui"
)

// updateHome handles the landing screen's four actions.
func (m *Model) updateHome(msg tea.KeyMsg) tea.Cmd {
	switch {
	case matches(msg, []string{"e"}):
		m.screen = screenExplore
		if len(m.filtered) == 0 {
			m.applyFilters()
		}
	case matches(msg, []string{"H"}):
		m.screen = screenHistory
	case matches(msg, []string{"w"}):
		if len(m.workspaces) == 0 {
			m.screen = screenExplore
			return nil
		}
		latest := m.workspaces[0]
		m.workspace = &latest
		m.screen = screenWorkspace
	case matches(msg, m.keys.Sync):
		m.loading = true
		m.err = nil
		return tea.Batch(runSync(m.svc), m.spinner.Tick)
	}
	return nil
}

// viewHome is deliberately quiet: a greeting, the one thing worth resuming, a
// count, and a handful of shortcuts. A dashboard would be the opposite of the
// product.
func (m *Model) viewHome() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()

	if m.catalogErr != nil || m.catalog == nil {
		return m.margin() + m.homeWithoutCatalog()
	}

	var blocks []string

	blocks = append(blocks, theme.Title(m.greeting()))

	available := len(m.catalog.SupportedEntries())
	blocked := len(m.workspaces)
	done := 0
	for _, ws := range m.workspaces {
		if ws.Completed() {
			done++
		}
	}

	summary := fmt.Sprintf("%d challenge(s) available", available)
	if blocked > 0 {
		summary += fmt.Sprintf("  %s  %d in progress, %d completed", g.Dot, blocked-done, done)
	}
	blocks = append(blocks, theme.Muted(ui.Truncate(summary, width, g.Ellipsis)))

	if latest, ok := m.resumeCandidate(); ok {
		// Resuming is the most useful action on this screen, so it gets the
		// accent and the only card-like treatment: a rule and one action.
		var b strings.Builder
		b.WriteString(theme.Heading("continue") + "\n")
		b.WriteString(theme.Accent(ui.Truncate(latest.ChallengeID, width, g.Ellipsis)) + "  " +
			theme.Muted(latest.ChallengeVersion+"  "+latest.Language) + "\n")
		b.WriteString(theme.Faint(strings.Repeat(g.Rule, ui.Clamp(width/2, 8, 40))) + "\n")
		if latest.Completed() {
			b.WriteString(theme.Muted(ui.Truncate("completed — revisit it, or start something new", width, g.Ellipsis)))
		} else {
			b.WriteString(theme.Muted("pick up where you left off: press w"))
		}
		blocks = append(blocks, b.String())
	}

	blocks = append(blocks, m.homeShortcuts())

	if m.catalogErr != nil {
		blocks = append(blocks, theme.Warning(firstLine(m.catalogErr.Error())))
	}
	return ui.JoinVertical(blocks...)
}

func (m *Model) homeWithoutCatalog() string {
	theme := m.theme

	if m.catalogErr == nil {
		return theme.Loading(m.spinner.View(), "reading the catalog", m.reducedMotion)
	}

	return theme.Danger(m.glyphs, "No catalog available.",
		"Press r to synchronise, or set challenge.source in config.yaml.")
}

// greeting is intentionally not personalised: Pantheon does not know your name and
// should not pretend to.
func (m *Model) greeting() string {
	switch {
	case len(m.workspaces) == 0:
		return "Code for the love of it."
	default:
		return "Welcome back."
	}
}

func (m *Model) resumeCandidate() (WorkspaceSummary, bool) {
	if len(m.workspaces) == 0 {
		return WorkspaceSummary{}, false
	}
	return m.workspaces[0], true
}

func (m *Model) homeShortcuts() string {
	theme, g := m.theme, m.glyphs
	rows := [][2]string{
		{"e", "explore challenges"},
		{"w", "continue the last workspace"},
		{"H", "history and progress"},
		{"r", "refresh the catalog"},
	}

	var b strings.Builder
	b.WriteString(theme.Heading("shortcuts") + "\n")
	for _, row := range rows {
		b.WriteString(theme.Accent(row[0]) + "  " + theme.Muted(row[1]) + "\n")
	}
	b.WriteString(theme.Accent("?") + "  " + theme.Muted("every shortcut") + "\n")
	b.WriteString("\n" + theme.Faint(strings.Repeat(g.Rule, ui.Clamp(m.contentWidth()/2, 8, 40))))
	return b.String()
}
