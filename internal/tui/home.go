package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/today"
	"github.com/4nddrs/pantheon/internal/ui"
)

// updateHome handles the landing screen's five actions.
func (m *Model) updateHome(msg tea.KeyMsg) tea.Cmd {
	switch {
	case matches(msg, m.keys.Today):
		if m.today == nil {
			m.err = fmt.Errorf("no challenge for today — press r to refresh the catalog")
			return nil
		}
		m.loading = true
		m.err = nil
		return tea.Batch(loadDetail(m.svc, m.today.ID), m.spinner.Tick)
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

	// The daily challenge is the front door: it comes before resuming, because on
	// a quiet machine there is nothing to resume and "what should I do?" is the
	// only question. It is a suggestion, never a streak.
	if m.today != nil {
		blocks = append(blocks, m.todayBlock())
	}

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

// refreshToday recomputes the daily suggestion from the catalog already in memory.
// The rule is pure, so reading it costs a function call and touches no disk and no
// network; it is recomputed on load so a refreshed catalog is reflected at once.
func (m *Model) refreshToday() {
	m.today = nil
	m.todayDate = ""
	if m.catalog == nil {
		return
	}

	at := m.now()
	m.todayDate = today.Date(at)
	if entry, ok := today.Pick(m.catalog, at); ok {
		m.today = &entry
	}
}

// todayBlock is the primary suggestion on the landing screen. It stays one quiet
// card: a date, one challenge, one action. No counter, no streak, no history.
func (m *Model) todayBlock() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()
	entry := m.today

	meta := make([]string, 0, 3)
	for _, value := range []string{entry.Category, entry.Difficulty, entry.DisplayTime()} {
		if value != "" && value != "-" {
			meta = append(meta, value)
		}
	}
	tail := ""
	if len(meta) > 0 {
		tail = "  " + strings.Join(meta, "  ")
	}
	// The id gets what the metadata does not need, so the card cannot overflow.
	idWidth := ui.Clamp(width-len([]rune(tail)), 8, width)

	var b strings.Builder
	b.WriteString(theme.Heading("today") + "  " + theme.Muted(m.todayDate) + "\n")
	b.WriteString(theme.Accent(ui.Truncate(entry.ID, idWidth, g.Ellipsis)) + theme.Muted(tail) + "\n")
	if entry.Description != "" {
		b.WriteString(theme.Muted(ui.Truncate(entry.Description, width, g.Ellipsis)) + "\n")
	}
	b.WriteString(theme.Faint(strings.Repeat(g.Rule, ui.Clamp(width/2, 8, 40))) + "\n")
	b.WriteString(theme.Muted("press t to open it"))
	return b.String()
}

func (m *Model) homeShortcuts() string {
	theme, g := m.theme, m.glyphs
	rows := [][2]string{
		{"t", "today's challenge"},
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
