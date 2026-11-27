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
		if m.today == nil {
			m.err = fmt.Errorf("no challenge for today — press r to refresh the catalog")
			return nil
		}
		m.loading = true
		m.err = nil
		return tea.Batch(loadDetail(m.svc, m.today.ID), m.spinner.Tick)
	case matches(msg, []string{"s"}), matches(msg, []string{"e"}):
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
		return nil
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

	var blocks []string

	// Header: the mark on the left, the state of the workshop on the right. Below
	// 100 columns they stack rather than squeeze.
	left := m.banner(width)
	right := theme.Muted(m.greeting()) + "\n" +
		theme.Title("What are we building today?") + "\n" +
		theme.Faint(m.progressLine()) + "\n" +
		m.activityLine()

	leftWidth := m.bannerWidth(width) + 2
	if width >= 100 && leftWidth+34+4 <= width {
		blocks = append(blocks, ui.JoinColumns(left, leftWidth, 4, right))
	} else {
		blocks = append(blocks, left, right)
	}

	blocks = append(blocks, m.focusCard(width))

	if grid := m.homeGrid(width); grid != "" {
		blocks = append(blocks, grid)
	}

	return ui.JoinVertical(blocks...)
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

// progressLine is the only summary the header carries: how much is complete, and
// how much work happened this week. No streak: Pantheon does not keep one.
func (m *Model) progressLine() string {
	completed := 0
	for _, ws := range m.workspaces {
		if ws.Completed() {
			completed++
		}
	}
	total := 0
	if m.catalog != nil {
		total = len(m.catalog.Latest())
	}

	line := fmt.Sprintf("%d/%d completed", completed, total)
	if week := len(m.attemptsThisWeek()); week > 0 {
		noun := "attempts"
		if week == 1 {
			noun = "attempt"
		}
		line += fmt.Sprintf("  %s  %d %s this week", m.glyphs.Dot, week, noun)
	}
	return line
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

	label := "last 7 days"
	if peak == 0 {
		label = "no attempts yet"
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
// no workspace, the workspace to resume when there is. Progress comes from the last
// recorded attempt, which is the only progress that exists.
func (m *Model) focusCard(width int) string {
	theme, g := m.theme, m.glyphs

	latest, resuming := m.resumeCandidate()
	target := m.today
	if resuming {
		target = nil
	}

	title := "today's focus"
	if resuming {
		title = "continue building"
	}

	var lines []string
	switch {
	case resuming:
		badges := []string{
			theme.BadgeInfo(latest.Language),
			theme.BadgeWarn(m.difficultyOf(latest.ChallengeID)),
			theme.BadgeMuted("~" + m.timeOf(latest.ChallengeID)),
		}
		lines = append(lines, m.titleAndBadges(latest.ChallengeID, badges, width-4)...)
		lines = append(lines, theme.Muted(twoLines(m.descriptionOf(latest.ChallengeID), width-4, g.Ellipsis)))
		lines = append(lines, ui.Truncate(m.attemptLine(latest), width-4, g.Ellipsis))
		lines = append(lines, theme.Action("enter", "resume")+"   "+theme.Action("t", "spec")+
			"   "+theme.Action("s", "switch"))
	case target != nil:
		badges := []string{
			theme.BadgeInfo(firstLanguage(target.Languages)),
			theme.BadgeWarn(target.Difficulty),
			theme.BadgeMuted("~" + target.DisplayTime()),
		}
		lines = append(lines, m.titleAndBadges(target.ID, badges, width-4)...)
		lines = append(lines, theme.Muted(twoLines(target.Description, width-4, g.Ellipsis)))
		lines = append(lines, theme.Faint("not started"))
		lines = append(lines, theme.Action("enter", "start")+"   "+theme.Action("t", "spec")+
			"   "+theme.Action("s", "switch"))
	}

	return theme.Panel(g, title, strings.Join(lines, "\n"), width, ui.PanelFocused)
}

// attemptLine is the real progress of the workspace: the bar shows passed against
// run, and the state colour carries the count, the verdict and the bar's filled run.
func (m *Model) attemptLine(ws WorkspaceSummary) string {
	theme, g := m.theme, m.glyphs
	if ws.Last == nil {
		return theme.Faint("no attempts yet")
	}

	attempt := ws.Last
	failed := attempt.Verdict != "pass"

	state := theme.Success
	if failed {
		state = theme.Failure
	}

	var parts []string
	if attempt.Passed != nil && attempt.Failed != nil {
		passed, total := *attempt.Passed, *attempt.Passed+*attempt.Failed
		if total > 0 {
			parts = append(parts, theme.Progress(g, passed, total, 14)+" "+
				state(fmt.Sprintf("%d/%d tests", passed, total)))
		}
	}
	parts = append(parts, state(verdictLabel(attempt.Verdict)))
	parts = append(parts, theme.Faint(humanAgo(attempt.StartedAt)))

	return strings.Join(parts, theme.Faint("  "+g.Dot+"  "))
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
func (m *Model) gridVisible() bool {
	return m.catalog != nil && m.bodyLines()-16 >= 7
}

// homeGrid gives the lower half of the screen its content: what to build next and
// what happened lately. The panes hug their rows — one line of air above and below —
// instead of stretching to an arbitrary height and filling the pane with nothing.
func (m *Model) homeGrid(width int) string {
	theme, g := m.theme, m.glyphs

	available := m.bodyLines() - 16 // header, card and their separators
	if available < 7 {
		return ""
	}

	if width < 90 {
		left := m.nextUpContent(width - 4)
		leftHeight := ui.Clamp(lineCount(left)+4, 6, available)
		blocks := []string{theme.PanelSize(g, "up next", padPane(left), width, leftHeight,
			ui.PanelDefault)}

		if remaining := available - leftHeight - 1; remaining >= 7 {
			right := m.activityContent(width - 4)
			blocks = append(blocks, theme.PanelSize(g, "recent activity", padPane(right),
				width, ui.Clamp(lineCount(right)+4, 6, remaining), ui.PanelDefault))
		}
		return ui.JoinVertical(blocks...)
	}

	leftWidth := (width - 2) / 2
	rightWidth := width - leftWidth - 2

	leftContent := m.nextUpContent(leftWidth - 4)
	rightContent := m.activityContent(rightWidth - 4)

	height := ui.Clamp(maxInt(lineCount(leftContent), lineCount(rightContent))+4, 7, available)

	left := theme.PanelSize(g, "up next", padPane(leftContent), leftWidth, height,
		ui.PanelDefault)
	right := theme.PanelSize(g, "recent activity", padPane(rightContent), rightWidth, height,
		ui.PanelDefault)

	return ui.JoinColumns(left, leftWidth, 2, right)
}

// padPane gives a pane one blank line above and below its rows.
func padPane(content string) string {
	if content == "" {
		return ""
	}
	return "\n" + content + "\n"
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

		right := strings.Join([]string{
			theme.Muted(strings.ToUpper(firstLanguage(entry.Languages))),
			theme.Faint(strings.ToUpper(entry.Difficulty)),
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
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// activityContent is the recent-attempts list. Verdicts and counts only: the store
// does not keep per-test names, and inventing them would be a lie.
func (m *Model) activityContent(width int) string {
	theme, g := m.theme, m.glyphs
	if len(m.attempts) == 0 {
		return theme.Faint("no attempts yet — run a test to start the record")
	}

	var b strings.Builder
	for i, attempt := range m.attempts {
		if i >= 6 {
			break
		}

		marker := theme.Success(g.Check)
		summary := verdictLabel(attempt.Verdict)
		if attempt.Verdict != "pass" {
			marker = theme.Failure(g.Cross)
			summary = theme.Failure(summary)
		} else {
			summary = theme.Success(summary)
		}
		if attempt.Passed != nil && attempt.Failed != nil {
			summary += theme.Faint(fmt.Sprintf(" · %d/%d", *attempt.Passed,
				*attempt.Passed+*attempt.Failed))
		}

		challenge := ui.Truncate(attempt.Challenge, width-26, g.Ellipsis)
		b.WriteString(marker + " " + theme.Muted(challenge) + "  " +
			summary + "  " + theme.Faint(humanAgo(attempt.StartedAt)) + "\n")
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
