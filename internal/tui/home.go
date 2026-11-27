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

// viewHome is the front door: the masthead, one line of orientation, and at most
// two cards. Everything else lives one keystroke away in the footer, which is why
// this screen no longer repeats the shortcut list.
func (m *Model) viewHome() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()

	if m.catalogErr != nil || m.catalog == nil {
		return m.margin() + m.homeWithoutCatalog()
	}

	var blocks []string

	if banner := m.banner(width); banner != "" {
		blocks = append(blocks, banner)
	}

	blocks = append(blocks, theme.Title(m.greeting()))
	blocks = append(blocks, theme.Faint(ui.Truncate(m.summary(), width, g.Ellipsis)))

	latest, resuming := m.resumeCandidate()
	sameAsToday := resuming && m.today != nil && latest.ChallengeID == m.today.ID

	if m.today != nil {
		blocks = append(blocks,
			theme.Section("today  "+m.todayDate, width, g)+"\n"+
				theme.Card(g, m.todayCard(width, sameAsToday)))
	}

	// Showing the same challenge twice is noise. When the workspace to resume is
	// today's challenge, one card carries both actions.
	if resuming && !sameAsToday {
		blocks = append(blocks,
			theme.Section("continue", width, g)+"\n"+
				theme.Card(g, m.resumeCard(latest, width)))
	}

	return ui.JoinVertical(blocks...)
}

// banner draws the masthead, respecting the reveal animation and the width. A
// clipped block-letter mark is worse than none, so it simply does not appear on a
// terminal that cannot hold it.
func (m *Model) banner(width int) string {
	masthead := m.glyphs.BannerWidth()
	if masthead == 0 || width < masthead {
		return ""
	}
	return m.theme.Banner(m.glyphs, m.reveal)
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

// todayCard is one line of identity, one of description, and the key that opens
// it. Metadata sits on the right edge so the card scans as a column.
func (m *Model) todayCard(width int, resuming bool) []string {
	theme, g := m.theme, m.glyphs
	entry := m.today

	meta := make([]string, 0, 3)
	for _, value := range []string{entry.Difficulty, entry.DisplayTime()} {
		if value != "" && value != "-" {
			meta = append(meta, value)
		}
	}
	if len(entry.Languages) > 0 {
		meta = append(meta, entry.Languages[0])
	}

	lines := []string{
		twoTone(theme, entry.ID, strings.Join(meta, " "+g.Dot+" "), width),
	}
	if entry.Description != "" {
		lines = append(lines, theme.Muted(
			ui.Truncate(entry.Description, width, g.Ellipsis)))
	}
	actions := theme.Accent("t") + " " + theme.Muted("open it")
	if resuming {
		actions += theme.Faint("   "+g.Dot+"   ") +
			theme.Accent("w") + " " + theme.Muted("resume")
	}
	lines = append(lines, actions)
	return lines
}

func (m *Model) resumeCard(latest WorkspaceSummary, width int) []string {
	theme := m.theme

	lines := []string{
		twoTone(theme, latest.ChallengeID, latest.ChallengeVersion+"  "+latest.Language, width),
	}

	state := theme.Muted("not run yet")
	switch {
	case latest.Completed():
		state = theme.Success("completed")
	case latest.State == "attempted":
		state = theme.Muted("in progress")
	}
	if latest.LastOpenedAt != nil {
		state += theme.Faint("   "+m.glyphs.Dot+"   ") +
			theme.Faint("opened "+humanAgo(*latest.LastOpenedAt))
	}
	lines = append(lines, state)

	lines = append(lines, theme.Accent("w")+"  "+theme.Muted("resume"))
	return lines
}

// twoTone renders a left/right pair aligned to width. The arithmetic runs on the
// plain strings and styling happens afterwards, because a styled string cannot be
// measured by its length.
func twoTone(theme ui.Theme, left, right string, width int) string {
	gap := width - len([]rune(left)) - len([]rune(right))
	if gap < 1 {
		gap = 1
	}
	return theme.Accent(left) + strings.Repeat(" ", gap) + theme.Muted(right)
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
