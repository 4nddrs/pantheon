package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/today"
	"github.com/4nddrs/pantheon/internal/ui"
)

// updateHome handles the landing screen: the focus card, the next challenges, and
// the views. Enter resumes the workspace; once the next list has a selection, Enter
// opens that challenge instead.
func (m *Model) updateHome(msg tea.KeyMsg) tea.Cmd {
	switch {
	case matches(msg, []string{"j", "down"}):
		m.moveNext(1)
		return nil
	case matches(msg, []string{"k", "up"}):
		m.moveNext(-1)
		return nil
	case matches(msg, m.keys.Open):
		if m.nextCursor >= 0 && m.gridVisible() {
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

// moveNext moves the selection through the next-challenges list. -1 means "no
// selection": resume is the default action until the user starts browsing.
func (m *Model) moveNext(delta int) {
	if !m.gridVisible() {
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

// nextUp is the catalogue minus what the card is already about.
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

// viewHome is the front door: the mark and the state of the workshop at the top,
// the focus card, and two panes of context underneath. It fills the screen instead
// of leaving a black desert below the fold.
func (m *Model) viewHome() string {
	theme, width := m.theme, m.contentWidth()

	if m.catalogErr != nil || m.catalog == nil {
		return m.homeWithoutCatalog()
	}

	// Header: the mark on the left, the state of the workshop on the right. Below
	// 100 columns they stack rather than squeeze.
	left := m.banner(width)
	right := theme.Muted(m.greeting()) + "\n" +
		theme.Title("What are we building today?") + "\n" +
		theme.Faint(m.rhythmLine()) + "\n" +
		m.activityLine()

	leftWidth := m.bannerWidth(width) + 2
	header := left + "\n\n" + right
	if width >= 100 && leftWidth+34+4 <= width {
		// The side column is whatever the mark leaves, so it must be clipped to it
		// rather than allowed to run into the page margin.
		header = ui.JoinColumns(left, leftWidth, 4,
			truncateLines(right, width-leftWidth-4, m.glyphs.Ellipsis))
	}

	// The focus follows the keyboard: browsing the list dims the card and lights the
	// list, so the eye always knows where the next key will land.
	cardTone := ui.PanelFocused
	listTone := ui.PanelDefault
	if m.nextCursor >= 0 {
		cardTone, listTone = ui.PanelSubtle, ui.PanelFocused
	}

	card := m.focusCard(width, cardTone)

	// Two separators between the three blocks, and one clean row before the status
	// bar: the panes take everything that is left.
	gridHeight := m.bodyLines() - lineCount(header) - lineCount(card) - 3
	grid := m.homeGrid(width, gridHeight, listTone)
	m.gridShown = grid != ""

	if grid == "" {
		return ui.JoinVertical(header, card)
	}
	return ui.JoinVertical(header, card, grid)
}

// truncateLines clips a block to a width, line by line.
func truncateLines(s string, width int, ellipsis string) string {
	if width <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = ui.Truncate(line, width, ellipsis)
	}
	return strings.Join(lines, "\n")
}

// banner is the landing mark: the largest wordmark the width can hold, revealed
// column by column unless motion was suppressed.
func (m *Model) banner(width int) string {
	columns := -1
	if m.reveal >= 0 {
		columns = m.reveal
	}

	if art := ui.BannerArt(width, m.glyphs.Unicode); art != nil {
		return m.theme.Banner(art, columns) + "\n" +
			m.theme.Secondary(m.glyphs.Logo) + "  " +
			m.theme.Faint("CODE FOR THE LOVE OF IT.")
	}

	return m.theme.Welcome(m.glyphs, "pantheon", "code for the love of it.", "", columns)
}

// bannerWidth is the visible width of the landing mark at this width.
func (m *Model) bannerWidth(width int) int {
	if art := ui.BannerArt(width, m.glyphs.Unicode); art != nil {
		return ui.ArtWidth(art)
	}
	return ui.WordmarkWidth("pantheon")
}

// revealWidth is how many columns the entrance has to draw.
func (m *Model) revealWidth() int {
	return m.bannerWidth(m.contentWidth())
}

// rhythmLine is the workshop's pulse: what is open, what is finished, and how much
// time was spent this week. No streak, and no completion ratio to chase.
func (m *Model) rhythmLine() string {
	open, finished := 0, 0
	for _, ws := range m.workspaces {
		if ws.Completed() {
			finished++
			continue
		}
		open++
	}

	// Short on purpose: the sparkline already carries the week's rhythm, and the
	// side column is whatever the mark leaves.
	return fmt.Sprintf("%d open  %s  %d done", open, m.glyphs.Dot, finished)
}

// plural renders "1 open" / "2 open"; label is invariant here, kept explicit.
func plural(count int, singular, many string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}
	return fmt.Sprintf("%d %s", count, many)
}

func pluralS(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

// activityLine is a seven-day histogram of real attempts. It is information, not a
// streak: missing a day costs nothing and nothing is stored to notice it.
func (m *Model) activityLine() string {
	theme, g := m.theme, m.glyphs
	if len(g.Spark) < 2 {
		return ""
	}

	days := m.attemptsThisWeek()
	counts := make([]int, 7)
	peak := 0
	for _, attempt := range days {
		index := 6 - int(time.Since(attempt.StartedAt).Hours()/24)
		if index < 0 {
			index = 0
		}
		if index > 6 {
			continue
		}
		counts[index]++
		if counts[index] > peak {
			peak = counts[index]
		}
	}

	var b strings.Builder
	for _, count := range counts {
		level := 0
		if peak > 0 {
			level = (count * (len(g.Spark) - 1)) / peak
		}
		bar := g.Spark[level]
		if count == 0 {
			b.WriteString(theme.Faint(bar))
			continue
		}
		b.WriteString(theme.Lavender(bar))
	}

	label := fmt.Sprintf("%d run%s this week", len(days), pluralS(len(days)))
	if peak == 0 {
		label = "no runs yet"
	}
	return b.String() + theme.Faint("  "+label)
}

// attemptsThisWeek returns the attempts from the last seven days.
func (m *Model) attemptsThisWeek() []Attempt {
	cutoff := m.now().Add(-7 * 24 * time.Hour)
	out := make([]Attempt, 0, len(m.attempts))
	for _, attempt := range m.attempts {
		if attempt.StartedAt.After(cutoff) {
			out = append(out, attempt)
		}
	}
	return out
}

// focusCard is the one thing the screen is about: today's challenge when there is
// no workspace, the workspace to resume when there is. It breathes: the title, the
// metadata, the description, the progress and the actions each get their own air.
func (m *Model) focusCard(width int, tone ui.PanelTone) string {
	theme, g := m.theme, m.glyphs

	latest, resuming := m.resumeCandidate()
	target := m.today
	if resuming {
		target = nil
	}

	title := "ready to build"
	if resuming {
		title = "active challenge"
	}

	var lines []string
	name := ""
	meta := ""
	description := ""
	progress := ""
	actions := ""

	switch {
	case resuming:
		name = latest.ChallengeID
		meta = m.metaLine(firstLanguage([]string{latest.Language}),
			m.difficultyOf(latest.ChallengeID), m.timeOf(latest.ChallengeID))
		description = m.descriptionOf(latest.ChallengeID)
		progress = m.attemptLine(latest)
		actions = m.actionRow(width-4, theme.Action("enter", "open workspace"),
			[][2]string{{"e", "editor"}, {"t", "tests"}, {"s", "switch"}})
	case target != nil:
		name = target.ID
		meta = m.metaLine(firstLanguage(target.Languages), target.Difficulty, target.DisplayTime())
		description = target.Description
		progress = theme.Faint("not started")
		actions = m.actionRow(width-4, theme.Action("enter", "start building"),
			[][2]string{{"t", "spec"}, {"s", "switch"}})
	}

	if g.Unicode {
		name = g.Logo + " " + name
	}
	lines = append(lines, theme.Lavender(name))
	lines = append(lines, meta)
	lines = append(lines, "")
	// Panels use the width; prose keeps a readable measure inside them.
	lines = append(lines, theme.Muted(twoLines(description, ui.Clamp(width-4, 20, 110), g.Ellipsis)))
	lines = append(lines, ui.Truncate(progress, width-4, g.Ellipsis))
	lines = append(lines, "")
	lines = append(lines, actions)

	return theme.Panel(g, title, strings.Join(lines, "\n"), width, tone)
}

// actionRow keeps one primary action and puts the secondary keys on their own line
// when the card is too narrow to hold both without crowding.
func (m *Model) actionRow(width int, primary string, secondary [][2]string) string {
	theme := m.theme

	parts := make([]string, 0, len(secondary))
	for _, pair := range secondary {
		parts = append(parts, theme.Secondary(pair[0])+" "+theme.Muted(pair[1]))
	}
	rest := strings.Join(parts, "   ")

	if width >= 58 {
		return primary + "      " + rest
	}
	return primary + "\n" + rest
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

// attemptLine is the real progress of the workspace: the bar shows passed against
// run, and the state colour carries the count, the verdict and the bar's filled run.
func (m *Model) attemptLine(ws WorkspaceSummary) string {
	theme, g := m.theme, m.glyphs
	if ws.Last == nil {
		return theme.Faint("no attempts yet")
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

// titleAndBadges puts the accent title on the left and the badges on the right
// edge. When they cannot share the line, the badges move below instead of being
// dropped: the classification is information, not decoration.
func (m *Model) titleAndBadges(title string, badges []string, width int) []string {
	theme := m.theme
	name := title
	if m.glyphs.Unicode {
		name = m.glyphs.Logo + " " + title
	}

	right := strings.Join(badges, " ")
	gap := width - ui.VisibleWidth(name) - ui.VisibleWidth(right)
	if gap < 1 {
		return []string{theme.Lavender(ui.Truncate(name, width, m.glyphs.Ellipsis)), right}
	}
	return []string{theme.Lavender(name) + strings.Repeat(" ", gap) + right}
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

// timeOf is the catalogue's estimated time for a challenge, or a dash.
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

func (m *Model) descriptionOf(challengeID string) string {
	if m.catalog != nil {
		for _, entry := range m.catalog.Latest() {
			if entry.ID == challengeID {
				return entry.Description
			}
		}
	}
	return ""
}

// twoLines wraps prose to at most two lines, closing the second with an ellipsis
// when there was more. A card is a summary, not a reading surface.
func twoLines(text string, width int, ellipsis string) string {
	if text == "" || width <= 0 {
		return ""
	}
	lines := strings.Split(ui.Wrap(text, width), "\n")
	if len(lines) <= 2 {
		return strings.Join(lines, "\n")
	}
	lines[1] = ui.Truncate(lines[1]+" "+lines[2], width, ellipsis)
	return strings.Join(lines[:2], "\n")
}

// verdictLabel is the human word for a stored verdict.
func verdictLabel(verdict string) string {
	switch verdict {
	case "pass":
		return "passed"
	case "fail":
		return "failed"
	case "timeout":
		return "timed out"
	case "toolchain_missing":
		return "toolchain missing"
	default:
		return "error"
	}
}

func firstLanguage(languages []string) string {
	if len(languages) == 0 {
		return "unknown"
	}
	return languages[0]
}

// gridVisible reports whether the lower panes are on screen. A selection that
// cannot be seen must not capture Enter.
func (m *Model) gridVisible() bool { return m.gridShown }

// homeGrid is the lower half: the challenge list and a pane that follows it —
// the preview while browsing, the session log when nothing is selected. It fills
// the body down to a clean row above the status bar.
func (m *Model) homeGrid(width, height int, listTone ui.PanelTone) string {
	theme, g := m.theme, m.glyphs

	if height < 4 {
		return ""
	}

	// At a narrow or short terminal the list stands alone; a preview squeezed into
	// three rows is worse than no preview.
	if width < 100 || height < 8 {
		return theme.PanelSize(g, "more challenges", m.nextUpContent(width-4), width, height,
			listTone)
	}

	leftWidth := (width - 2) / 2
	rightWidth := width - leftWidth - 2

	left := theme.PanelSize(g, "more challenges", m.nextUpContent(leftWidth-4), leftWidth,
		height, listTone)

	title, content := "session log", m.sessionContent(rightWidth-4)
	if m.nextCursor >= 0 {
		title, content = "preview", m.previewContent(rightWidth-4)
	}
	right := theme.PanelSize(g, title, content, rightWidth, height, ui.PanelSubtle)

	return ui.JoinColumns(left, leftWidth, 2, right)
}

// previewContent describes the challenge under the cursor: what it is, what it
// costs, and how to open it.
func (m *Model) previewContent(width int) string {
	theme, g := m.theme, m.glyphs
	entries := m.nextUp()
	if m.nextCursor < 0 || m.nextCursor >= len(entries) {
		return theme.Faint("move with j/k to preview a challenge")
	}
	entry := entries[m.nextCursor]

	head := theme.Lavender(ui.Truncate(entry.Title, width, g.Ellipsis)) + "\n" +
		m.metaLine(firstLanguage(entry.Languages), entry.Difficulty, entry.DisplayTime())

	body := theme.Muted(twoLines(entry.Description, ui.Clamp(width, 20, 110), g.Ellipsis))

	return ui.JoinVertical(head, body, theme.Action("enter", "open"))
}

func lineCount(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// nextUpContent is the list of challenges that are not already on the card. Each row
// carries what the catalogue actually knows: language, difficulty and estimate.
func (m *Model) nextUpContent(width int) string {
	theme, g := m.theme, m.glyphs
	entries := m.nextUp()
	if len(entries) == 0 {
		return theme.Faint("nothing else in the catalog yet")
	}

	const limit = 8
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

		// One datum next to the name: language and estimate. Difficulty belongs on
		// the challenge screen, where it is the point.
		right := strings.Join([]string{
			theme.Muted(strings.ToUpper(firstLanguage(entry.Languages))),
			theme.Faint("~" + strings.ToUpper(entry.DisplayTime())),
		}, theme.Faint(" "+g.Dot+" "))

		room := width - 2 - ui.VisibleWidth(right)
		if room < 12 {
			right = theme.Muted(strings.ToUpper(firstLanguage(entry.Languages)))
			room = width - 2 - ui.VisibleWidth(right)
		}
		if room < 12 {
			right = ""
			room = width - 2
		}

		id := ui.Truncate(entry.ID, room, g.Ellipsis)
		gap := ui.Clamp(width-2-len([]rune(id))-ui.VisibleWidth(right), 1, width)
		line := marker + theme.Lavender(id) + strings.Repeat(" ", gap) + right
		if focused {
			b.WriteString(theme.FillRow(line, width))
		} else {
			b.WriteString(line)
		}
		b.WriteString("\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// sessionContent is the workshop log: short, natural lines with their time on the
// right edge. Counts and verdicts only: the store does not keep per-test names.
func (m *Model) sessionContent(width int) string {
	theme, g := m.theme, m.glyphs

	type entry struct {
		at   time.Time
		text string
	}
	var entries []entry

	if latest, ok := m.resumeCandidate(); ok {
		switch {
		case latest.LastOpenedAt != nil:
			entries = append(entries, entry{*latest.LastOpenedAt,
				"opened " + latest.ChallengeID})
		default:
			entries = append(entries, entry{latest.CreatedAt,
				"started " + latest.ChallengeID})
		}
	}

	for _, attempt := range m.attempts {
		text := "tests ran"
		if attempt.Passed != nil && attempt.Failed != nil {
			text = fmt.Sprintf("tests ran %s%d/%d", g.Dot+" ", *attempt.Passed,
				*attempt.Passed+*attempt.Failed)
		}
		entries = append(entries, entry{attempt.StartedAt, text})
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].at.After(entries[j].at) })
	if len(entries) == 0 {
		return theme.Faint("nothing yet — open a challenge and run its tests")
	}

	var b strings.Builder
	for i, item := range entries {
		if i >= 7 {
			break
		}
		when := humanAgo(item.at)
		room := ui.Clamp(width-len([]rune(when))-2, 8, width)
		text := ui.Truncate(item.text, room, g.Ellipsis)
		gap := ui.Clamp(width-len([]rune(text))-len([]rune(when)), 1, width)
		b.WriteString(theme.Muted(text) + strings.Repeat(" ", gap) +
			theme.Faint(when) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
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
