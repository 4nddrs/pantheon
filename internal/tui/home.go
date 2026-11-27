package tui

import (
	"fmt"
	"strings"
	"time"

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

// viewHome is the front door: the mark, one question, and at most two panels.
// Everything else lives one keystroke away, which is why the body no longer
// repeats the shortcut list.
func (m *Model) viewHome() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()

	if m.catalogErr != nil || m.catalog == nil {
		return m.homeWithoutCatalog()
	}

	var blocks []string

	blocks = append(blocks, m.welcome(width))
	blocks = append(blocks, theme.Title("What are we building today?"))
	if summary := m.summary(); summary != "" {
		blocks = append(blocks, theme.Faint(summary))
	}

	latest, resuming := m.resumeCandidate()
	sameAsToday := resuming && m.today != nil && latest.ChallengeID == m.today.ID

	if m.today != nil {
		blocks = append(blocks, theme.Panel(g, "today  "+m.todayDate,
			m.todayContent(width-4, sameAsToday), width, ui.PanelFocused))
	}

	// Showing the same challenge twice is noise. When the workspace to resume is
	// today's challenge, one panel carries both actions.
	if resuming && !sameAsToday {
		blocks = append(blocks, theme.Panel(g, "continue",
			m.resumeContent(latest, width-4), width, ui.PanelDefault))
	}

	return ui.JoinVertical(blocks...)
}

// welcome is the landing banner. The wordmark reveals letter by letter unless
// motion was suppressed; the symbol, the promise and the greeting are never
// withheld, because an entrance must not delay information.
func (m *Model) welcome(width int) string {
	columns := -1
	if m.reveal >= 0 {
		columns = m.reveal
	}
	return m.theme.Welcome(m.glyphs, "pantheon",
		"code for the love of it.", m.greeting(), columns)
}

func (m *Model) summary() string {
	available := len(m.catalog.SupportedEntries())
	summary := fmt.Sprintf("%d challenges", available)
	if available == 1 {
		summary = "1 challenge"
	}

	if len(m.workspaces) > 0 {
		done := 0
		for _, ws := range m.workspaces {
			if ws.Completed() {
				done++
			}
		}
		summary += fmt.Sprintf("  %s  %d in progress", m.glyphs.Dot, len(m.workspaces)-done)
		if done > 0 {
			summary += fmt.Sprintf("  %s  %d completed", m.glyphs.Dot, done)
		}
	}
	return summary
}

// row aligns a left label and a right metadata column inside a panel.
func (m *Model) row(left, right string, width int) string {
	right = strings.ToUpper(right)
	gap := width - len([]rune(left)) - len([]rune(right))
	if gap < 1 {
		gap = 1
	}
	return m.theme.Lavender(left) + strings.Repeat(" ", gap) + m.theme.Faint(right)
}

// todayContent is one line of identity, one of description, and the keys that act
// on it. Metadata sits on the right edge so the panel scans as a column.
func (m *Model) todayContent(width int, resuming bool) string {
	theme, g := m.theme, m.glyphs
	entry := m.today

	meta := make([]string, 0, 3)
	if entry.Difficulty != "" {
		meta = append(meta, entry.Difficulty)
	}
	if entry.DisplayTime() != "-" {
		meta = append(meta, entry.DisplayTime())
	}
	if len(entry.Languages) > 0 {
		meta = append(meta, entry.Languages[0])
	}

	lines := []string{m.row(entry.ID, strings.Join(meta, " "+g.Dot+" "), width)}
	if entry.Description != "" {
		lines = append(lines, theme.Muted(ui.Truncate(entry.Description, width, g.Ellipsis)))
	}

	actions := theme.Secondary("t") + " " + theme.Muted("open")
	if resuming {
		actions += theme.Faint("   "+g.Dot+"   ") +
			theme.Secondary("w") + " " + theme.Muted("resume")
	}
	lines = append(lines, actions)
	return strings.Join(lines, "\n")
}

func (m *Model) resumeContent(latest WorkspaceSummary, width int) string {
	theme, g := m.theme, m.glyphs

	lines := []string{
		m.row(latest.ChallengeID, latest.ChallengeVersion+"  "+latest.Language, width),
	}

	state := theme.Muted("not run yet")
	switch {
	case latest.Completed():
		state = theme.Success("completed")
	case latest.State == "attempted":
		state = theme.Muted("in progress")
	}
	if latest.LastOpenedAt != nil {
		state += theme.Faint("   "+g.Dot+"   ") +
			theme.Faint("opened "+humanAgo(*latest.LastOpenedAt))
	}
	lines = append(lines, state)

	lines = append(lines, theme.Secondary("w")+" "+theme.Muted("resume"))
	return strings.Join(lines, "\n")
}

// humanAgo is the only relative time the interface shows. Anything older than a
// week gets a date, because "43 days ago" is arithmetic, not information.
func humanAgo(t time.Time) string {
	elapsed := time.Since(t)
	switch {
	case elapsed < time.Minute:
		return "just now"
	case elapsed < time.Hour:
		return fmt.Sprintf("%dm ago", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(elapsed.Hours()))
	case elapsed < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(elapsed.Hours()/24))
	default:
		return t.Format("2006-01-02")
	}
}

func (m *Model) homeWithoutCatalog() string {
	theme := m.theme

	if m.catalogErr == nil {
		return theme.Loading(m.spinner.View(), "reading the catalog", m.reducedMotion)
	}

	return theme.Danger(m.glyphs, "No catalog available.",
		"Press r to synchronise, or set challenge.source in config.yaml.")
}

// greeting reads the clock the model was given, so it is testable and never
// pretends to know more than the time of day.
func (m *Model) greeting() string {
	switch hour := m.now().Hour(); {
	case hour < 5:
		return "Still up. Respect."
	case hour < 12:
		return "Good morning."
	case hour < 18:
		return "Good afternoon."
	default:
		return "Good evening."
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
