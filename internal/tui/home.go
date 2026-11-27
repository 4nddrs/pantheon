package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/today"
	"github.com/4nddrs/pantheon/internal/ui"
)

// updateHome handles the landing screen: the active challenge, the list of other
// challenges, and the views. Enter opens the workspace, or the selected challenge
// once the list has a selection; escape clears it.
func (m *Model) updateHome(msg tea.KeyMsg) tea.Cmd {
	switch {
	case matches(msg, []string{"j", "down"}):
		m.moveNext(1)
		return nil
	case matches(msg, []string{"k", "up"}):
		m.moveNext(-1)
		return nil
	case matches(msg, m.keys.Open):
		if m.nextCursor >= 0 && m.hasChallenges() {
			entries := m.nextUp()
			if m.nextCursor < len(entries) {
				m.loading = true
				m.err = nil
				return tea.Batch(loadDetail(m.svc, entries[m.nextCursor].ID), m.spinner.Tick)
			}
			return nil
		}
		return m.resume()
	case matches(msg, m.keys.Today):
		// t is "work on it": run the checks when there is a workspace, and open the
		// statement when there is not.
		if latest, ok := m.resumeCandidate(); ok {
			m.workspace = &latest
			return m.startTests(latest.Path)
		}
		if m.today == nil {
			m.err = fmt.Errorf("no challenge for today — press r to refresh the catalog")
			return nil
		}
		m.loading = true
		m.err = nil
		return tea.Batch(loadDetail(m.svc, m.today.ID), m.spinner.Tick)
	case matches(msg, m.keys.Edit):
		if latest, ok := m.resumeCandidate(); ok {
			m.workspace = &latest
			return editorCommand(m, latest.Path)
		}
		m.screen = screenExplore
		if len(m.filtered) == 0 {
			m.applyFilters()
		}
	case matches(msg, []string{"s"}):
		m.screen = screenExplore
		if len(m.filtered) == 0 {
			m.applyFilters()
		}
	case matches(msg, []string{"H"}):
		m.screen = screenHistory
	case matches(msg, []string{"w"}):
		return m.resume()
	case matches(msg, m.keys.Sync):
		m.loading = true
		m.err = nil
		return tea.Batch(runSync(m.svc), m.spinner.Tick)
	}
	return nil
}

// resume opens the newest workspace, or today's challenge when there is none.
func (m *Model) resume() tea.Cmd {
	if latest, ok := m.resumeCandidate(); ok {
		m.workspace = &latest
		m.screen = screenWorkspace
		return m.ensureBrief()
	}
	if m.today != nil {
		m.loading = true
		m.err = nil
		return tea.Batch(loadDetail(m.svc, m.today.ID), m.spinner.Tick)
	}
	m.screen = screenExplore
	return nil
}

// moveNext moves the selection through the challenge list. -1 means "no
// selection": Enter keeps resuming the active challenge until the user browses.
func (m *Model) moveNext(delta int) {
	if !m.hasChallenges() {
		return
	}
	entries := m.nextUp()
	if len(entries) == 0 {
		return
	}
	if m.nextCursor < 0 {
		m.nextCursor = 0
		if delta < 0 {
			m.nextCursor = len(entries) - 1
		}
		return
	}
	m.nextCursor = (m.nextCursor + delta + len(entries)) % len(entries)
}

// hasChallenges reports whether there is another challenge to offer. The list is
// compact and always rendered when there is one, so Enter can trust the selection.
func (m *Model) hasChallenges() bool {
	return m.catalog != nil && len(m.nextUp()) > 0
}

// nextUp is the catalogue minus the active challenge.
func (m *Model) nextUp() []catalog.Entry {
	entries := m.catalog.Latest()

	skip := map[string]bool{}
	if m.today != nil {
		skip[m.today.ID] = true
	}
	if latest, ok := m.resumeCandidate(); ok {
		skip[latest.ChallengeID] = true
	}

	out := make([]catalog.Entry, 0, len(entries))
	for _, entry := range entries {
		if skip[entry.ID] {
			continue
		}
		out = append(out, entry)
	}
	if len(out) == 0 {
		return entries
	}
	return out
}

// lineCount is how many rows a block occupies.
func lineCount(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

// viewHome is the landing page: the mark, the challenge in focus as the one
// accented box, and two quiet boxes underneath. Everything else lives in the other
// views; this page is for starting to build.
func (m *Model) viewHome() string {
	width := m.contentWidth()

	if m.catalogErr != nil || m.catalog == nil {
		return m.homeWithoutCatalog()
	}

	var blocks []string
	blocks = append(blocks, m.banner(width))
	blocks = append(blocks, m.theme.Muted(m.greeting()))
	blocks = append(blocks, m.focusBox(width))

	// The lower row needs room; on a short terminal the focus box is the page.
	if m.bodyLines() >= 22 {
		blocks = append(blocks, m.lowerRow(width))
	}

	return ui.JoinVertical(blocks...)
}

// focusBox is the challenge in progress, or today's suggestion when there is no
// workspace yet. Accent border, title in the border, one line of description, and
// the progress with its single action.
func (m *Model) focusBox(width int) string {
	theme, g := m.theme, m.glyphs
	inner := width - 6 // the panel's borders and its two-column padding

	latest, resuming := m.resumeCandidate()
	target := m.today
	if resuming {
		target = nil
	}

	title := "ready to build"
	name := ""
	meta := ""
	description := ""
	progress := ""
	action := theme.Action("enter", "start building")

	switch {
	case resuming:
		title = "continue building"
		name = latest.ChallengeID
		meta = m.metaLine(latest.Language, m.difficultyOf(latest.ChallengeID),
			m.timeOf(latest.ChallengeID))
		description = ""
		if entry := m.entryOf(latest.ChallengeID); entry != nil {
			description = entry.Description
		}
		progress = m.attemptLine(latest)
		action = theme.Action("enter", "resume")
	case target != nil:
		name = target.ID
		meta = m.metaLine(firstLanguage(target.Languages), target.Difficulty,
			target.DisplayTime())
		description = target.Description
		progress = theme.Faint("not started")
	default:
		return ""
	}

	if g.Unicode {
		name = g.Logo + " " + name
	}

	lines := []string{
		"",
		m.twoColumn(theme.Lavender(name), meta, inner),
		theme.Muted(ui.Truncate(description, inner, g.Ellipsis)),
	}

	// The action sits on the progress line when it fits; otherwise it gets its own,
	// because the primary action must never be the thing that disappears.
	if ui.VisibleWidth(progress)+1+ui.VisibleWidth(action) <= inner {
		lines = append(lines, m.twoColumn(progress, action, inner))
	} else {
		lines = append(lines, progress, "", action)
	}
	lines = append(lines, "", "")
	return theme.Panel(g, title, strings.Join(lines, "\n"), width, ui.PanelFocused)
}

// lowerRow is the two compact boxes: what else to build, and what happened lately.
func (m *Model) lowerRow(width int) string {
	theme, g := m.theme, m.glyphs

	if width < 56 {
		return ui.JoinVertical(
			m.challengesBox(width),
			m.recentBox(width))
	}

	leftWidth := (width - 2) / 2
	rightWidth := width - leftWidth - 2

	leftRows := m.homeChallengeRows(leftWidth - 6)
	rightRows := m.recentRows(rightWidth - 6)
	height := maxInt(lineCount(leftRows), lineCount(rightRows)) + 4

	return ui.JoinColumns(
		theme.PanelSize(g, "more challenges", "\n"+leftRows+"\n", leftWidth, height,
			ui.PanelSubtle),
		leftWidth, 2,
		theme.PanelSize(g, "recent", "\n"+rightRows+"\n", rightWidth, height,
			ui.PanelSubtle))
}

func (m *Model) challengesBox(width int) string {
	theme, g := m.theme, m.glyphs
	rows := m.homeChallengeRows(width - 6)
	return theme.PanelSize(g, "more challenges", "\n"+rows+"\n", width,
		lineCount(rows)+4, ui.PanelSubtle)
}

func (m *Model) recentBox(width int) string {
	theme, g := m.theme, m.glyphs
	rows := m.recentRows(width - 6)
	return theme.PanelSize(g, "recent", "\n"+rows+"\n", width, lineCount(rows)+4,
		ui.PanelSubtle)
}

// challengeRows is the compact list of other challenges.
func (m *Model) homeChallengeRows(width int) string {
	theme, g := m.theme, m.glyphs
	entries := m.nextUp()
	if len(entries) == 0 {
		return theme.Faint("nothing else in the catalog yet")
	}

	const limit = 4
	var b strings.Builder
	for i, entry := range entries {
		if i >= limit {
			break
		}
		focused := i == m.nextCursor

		marker := "  "
		if focused {
			marker = theme.Secondary(g.Focus) + " "
		}

		right := strings.Join([]string{
			theme.Muted(strings.ToUpper(firstLanguage(entry.Languages))),
			theme.Faint("~" + strings.ToUpper(entry.DisplayTime())),
		}, theme.Faint(" "+g.Dot+" "))

		// Marker (2) + name + one space + metadata must fit exactly, or the row
		// wraps and takes the box border with it.
		room := ui.Clamp(width-3-ui.VisibleWidth(right), 8, width)
		name := ui.Truncate(entry.ID, room, g.Ellipsis)
		gap := ui.Clamp(width-2-len([]rune(name))-ui.VisibleWidth(right), 1, width)

		line := marker + theme.Lavender(name) + strings.Repeat(" ", gap) + right
		if focused {
			b.WriteString(theme.FillRow(line, width))
		} else {
			b.WriteString(line)
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// recentRows is two or three lines of what happened lately.
func (m *Model) recentRows(width int) string {
	theme := m.theme
	if len(m.attempts) == 0 {
		return theme.Faint("nothing yet")
	}

	var b strings.Builder
	for i, attempt := range m.attempts {
		if i >= 3 {
			break
		}
		text := "tests ran"
		if attempt.Passed != nil && attempt.Failed != nil {
			text = fmt.Sprintf("tests ran %d/%d", *attempt.Passed,
				*attempt.Passed+*attempt.Failed)
		}
		b.WriteString(m.twoColumn(theme.Muted(text), theme.Faint(humanAgo(attempt.StartedAt)),
			width) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// twoColumn aligns a right edge inside a width, on plain text.
func (m *Model) twoColumn(left, right string, width int) string {
	gap := width - ui.VisibleWidth(left) - ui.VisibleWidth(right)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

// banner is the landing mark: the largest wordmark the width can hold, revealed
// column by column unless motion was suppressed.
func (m *Model) banner(width int) string {
	columns := -1
	if m.reveal >= 0 {
		columns = m.reveal
	}

	if art := m.bannerRows(width); art != nil {
		return m.theme.Banner(art, columns) + "\n" +
			m.theme.Secondary(m.glyphs.Logo) + "  " +
			m.theme.Faint("CODE FOR THE LOVE OF IT.")
	}

	return m.theme.Welcome(m.glyphs, "pantheon", "code for the love of it.", "", columns)
}

// bannerRows picks the mark by height as well as width: a short window gets the
// compact form, so the boxes underneath still close.
func (m *Model) bannerRows(width int) []string {
	if m.bodyLines() < 25 {
		if art := ui.CompactArt(m.glyphs.Unicode); art != nil && ui.ArtWidth(art) <= width {
			return art
		}
	}
	return ui.BannerArt(width, m.glyphs.Unicode)
}

// bannerWidth is the visible width of the landing mark at this width.
func (m *Model) bannerWidth(width int) int {
	if art := m.bannerRows(width); art != nil {
		return ui.ArtWidth(art)
	}
	return ui.WordmarkWidth("pantheon")
}

// revealWidth is how many columns the entrance has to draw.
func (m *Model) revealWidth() int { return m.bannerWidth(m.contentWidth()) }

// activeChallenge is the one thing the screen is about, marked with a single
// accent gutter. Nothing else on the page competes with it.
func (m *Model) activeChallenge(width int) string {
	theme, g := m.theme, m.glyphs

	latest, resuming := m.resumeCandidate()
	target := m.today
	if resuming {
		target = nil
	}

	var (
		label string
		lines []string
	)

	switch {
	case resuming:
		label = "active challenge"
		name := latest.ChallengeID
		if g.Unicode {
			name = g.Logo + " " + name
		}
		lines = []string{
			theme.Lavender(name),
			m.metaLine(latest.Language, m.difficultyOf(latest.ChallengeID),
				m.timeOf(latest.ChallengeID)),
			ui.Truncate(m.attemptLine(latest), width-2, g.Ellipsis),
			"",
			theme.Action("enter", "open workspace"),
		}
	case target != nil:
		label = "ready to build"
		name := target.ID
		if g.Unicode {
			name = g.Logo + " " + name
		}
		lines = []string{
			theme.Lavender(name),
			m.metaLine(firstLanguage(target.Languages), target.Difficulty,
				target.DisplayTime()),
			theme.Faint("not started"),
			"",
			theme.Action("enter", "start building"),
		}
	default:
		return ""
	}

	return theme.Heading(strings.ToUpper(label)) + "\n" + m.gutter(lines)
}

// gutter marks a block with one accent column on the left: structure without
// a border.
func (m *Model) gutter(lines []string) string {
	bar := m.theme.Primary(m.glyphs.Bar)
	out := make([]string, len(lines))
	for i, line := range lines {
		if line == "" {
			out[i] = bar
			continue
		}
		out[i] = bar + " " + line
	}
	return strings.Join(out, "\n")
}

// metaLine is one quiet line of classification: language, difficulty, estimate.
func (m *Model) metaLine(language, difficulty, estimate string) string {
	theme, g := m.theme, m.glyphs
	parts := []string{
		theme.Lavender(strings.ToUpper(language)),
		theme.Muted(strings.ToUpper(difficulty)),
		theme.Faint("~" + strings.ToUpper(estimate)),
	}
	return strings.Join(parts, theme.Faint("  "+g.Dot+"  "))
}

// attemptLine is the run at a glance: the bar, the count and how long ago.
func (m *Model) attemptLine(ws WorkspaceSummary) string {
	theme, g := m.theme, m.glyphs
	if ws.Last == nil {
		return theme.Faint("no runs yet")
	}

	attempt := ws.Last
	if attempt.Passed == nil || attempt.Failed == nil {
		return theme.Faint("checks ran without detail")
	}

	passed, total := *attempt.Passed, *attempt.Passed+*attempt.Failed
	if total == 0 {
		return theme.Faint("no checks recorded")
	}

	count := theme.Muted(fmt.Sprintf("%d/%d", passed, total))
	if passed == total {
		count = theme.Success(fmt.Sprintf("%d/%d", passed, total))
	}

	return theme.Progress(g, passed, total, 18) + "  " + count +
		theme.Faint("  "+g.Dot+"  "+humanAgo(attempt.StartedAt))
}

// challengeList is the other challenges, one compact row each. The selected row
// carries a marker and a filled band, and only exists once the user browses.
func (m *Model) challengeList(width int) string {
	theme, g := m.theme, m.glyphs
	entries := m.nextUp()
	if len(entries) == 0 {
		return ""
	}

	const limit = 6
	var b strings.Builder
	for i, entry := range entries {
		if i >= limit {
			break
		}
		focused := i == m.nextCursor

		marker := "  "
		if focused {
			marker = theme.Secondary(g.Focus) + " "
		}

		right := strings.Join([]string{
			theme.Muted(strings.ToUpper(firstLanguage(entry.Languages))),
			theme.Faint("~" + strings.ToUpper(entry.DisplayTime())),
		}, theme.Faint(" "+g.Dot+" "))

		// Names share one column and the metadata follows at a fixed gap: a table
		// stretched across the page is not the same thing as a clean list.
		nameWidth := ui.Clamp(width-2-ui.VisibleWidth(right), 20, 40)
		name := ui.PadRight(ui.Truncate(entry.ID, nameWidth, g.Ellipsis), nameWidth)

		line := marker + theme.Lavender(name) + "  " + right
		if focused {
			b.WriteString(theme.FillRow(line, width))
		} else {
			b.WriteString(line)
		}
		b.WriteString("\n")
	}

	return theme.Heading("MORE CHALLENGES") + "\n" + strings.TrimRight(b.String(), "\n")
}

// recentLine is the whole session history home shows: the last run and when.
func (m *Model) recentLine() string {
	if len(m.attempts) == 0 {
		return m.theme.Faint("recent  nothing yet")
	}

	attempt := m.attempts[0]
	text := "tests ran"
	if attempt.Passed != nil && attempt.Failed != nil {
		text = fmt.Sprintf("tests ran  %d/%d", *attempt.Passed,
			*attempt.Passed+*attempt.Failed)
	}
	return m.theme.Faint("recent  ") + m.theme.Muted(text) +
		m.theme.Faint("  "+m.glyphs.Dot+"  "+humanAgo(attempt.StartedAt))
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

// entryOf returns the catalogue entry for a challenge, or nil.
func (m *Model) entryOf(challengeID string) *catalog.Entry {
	if m.catalog == nil {
		return nil
	}
	for _, entry := range m.catalog.Latest() {
		if entry.ID == challengeID {
			found := entry
			return &found
		}
	}
	return nil
}

func (m *Model) difficultyOf(challengeID string) string {
	if m.catalog != nil {
		for _, entry := range m.catalog.Latest() {
			if entry.ID == challengeID {
				return entry.Difficulty
			}
		}
	}
	return "unknown"
}

func (m *Model) timeOf(challengeID string) string {
	if m.catalog != nil {
		for _, entry := range m.catalog.Latest() {
			if entry.ID == challengeID {
				return entry.DisplayTime()
			}
		}
	}
	return "-"
}

func firstLanguage(languages []string) string {
	if len(languages) == 0 {
		return "unknown"
	}
	return languages[0]
}

func (m *Model) resumeCandidate() (WorkspaceSummary, bool) {
	if len(m.workspaces) == 0 {
		return WorkspaceSummary{}, false
	}
	return m.workspaces[0], true
}

// refreshToday recomputes the daily suggestion from the catalog already in memory.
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
