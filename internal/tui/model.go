package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/ui"
)

// Options configures a TUI session.
type Options struct {
	Service       Service
	Theme         ui.Theme
	Glyphs        ui.Glyphs
	ReducedMotion bool
	// Now is the clock the daily suggestion reads. It defaults to time.Now and
	// exists so a screen whose content depends on the date is testable.
	Now func() time.Time
}

// Model is the whole application state. Screens are values of one model rather
// than independent programs, so global state (size, theme, catalog) has exactly
// one owner.
type Model struct {
	svc           Service
	theme         ui.Theme
	glyphs        ui.Glyphs
	keys          Keys
	reducedMotion bool
	now           func() time.Time

	width, height int
	screen        screen
	back          screen

	catalog    *catalog.Catalog
	catalogErr error
	workspaces []WorkspaceSummary
	attempts   []Attempt

	// today is the catalog's daily suggestion, recomputed whenever the catalog is
	// loaded. It is a value of the catalog, so it needs no service call and no
	// network: the rule is pure.
	today     *catalog.Entry
	todayDate string

	// reveal is how many columns of the masthead have been drawn. -1 means "all of
	// it": the reduced-motion state, and the final state of the entrance.
	reveal int

	// nextCursor is the selection in the home screen's challenge list; -1 means no
	// selection, which keeps Enter as "resume". gridShown records whether the list
	// was on screen at the last render, so Enter never acts on an invisible row.
	nextCursor int
	gridShown  bool

	// sized is false until the terminal has told us its real dimensions. Painting
	// a guessed 80x24 frame into a terminal of another size makes the renderer's
	// line accounting disagree with the screen, and the frame drifts: the header
	// overlaps the tabs and the status bar lands mid-screen. Nothing is painted
	// before the truth arrives; it takes one message.
	sized bool

	entries  []catalog.Entry
	filtered []catalog.Entry
	cursor   int
	offset   int

	filterField  int
	filterValues [3]string
	search       textinput.Model
	searching    bool

	detail        *Detail
	languageIndex int

	// consent is set when the application refused to run a suite until this
	// content version is accepted (ADR-014). testPath is the workspace that run
	// was for, so accepting resumes it instead of guessing.
	consent  *ConsentRequired
	testPath string

	workspace *WorkspaceSummary
	results   *TestResultView
	resultPos int
	showLog   bool

	// brief is the statement of the challenge the workspace is about, loaded when
	// the workspace screen opens. briefOffset scrolls it.
	brief       *Detail
	briefOffset int

	loading  bool
	spinner  spinner.Model
	status   string
	statusAt time.Time
	err      error
}

// New builds a model. It performs no I/O: the first screen paints immediately and
// data arrives through commands.
func New(opts Options) *Model {
	theme := opts.Theme
	if theme.Name == "" {
		theme = ui.NewTheme("default", false)
	}
	glyphs := opts.Glyphs
	if glyphs.Rule == "" {
		glyphs = ui.UnicodeGlyphs
	}

	search := textinput.New()
	search.Placeholder = "search title or description"
	search.Prompt = ""

	spin := spinner.New()
	spin.Spinner = spinner.Line

	now := opts.Now
	if now == nil {
		now = time.Now
	}

	reveal := 0
	if opts.ReducedMotion {
		reveal = -1
	}

	return &Model{
		svc:           opts.Service,
		theme:         theme,
		glyphs:        glyphs,
		keys:          DefaultKeys(),
		reducedMotion: opts.ReducedMotion,
		now:           now,
		screen:        screenHome,
		search:        search,
		spinner:       spin,
		reveal:        reveal,
		nextCursor:    -1,
		filterValues:  [3]string{"", "", ""},
		width:         80,
		height:        24,
	}
}

// Init starts the two loads the home screen needs, plus the masthead entrance
// unless motion was suppressed.
func (m *Model) Init() tea.Cmd {
	loads := []tea.Cmd{loadCatalog(m.svc), loadWorkspaces(m.svc), loadAttempts(m.svc, 50)}
	if m.reveal >= 0 {
		loads = append(loads, introTick())
	}
	return tea.Batch(loads...)
}

// Update is the single entry point for every message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		first := !m.sized
		m.width, m.height = typed.Width, typed.Height
		m.sized = true
		if first {
			// Start from a clean canvas. The terminal may still hold the shell's
			// prompt or a frame drawn before the size was known, and a stale cell
			// under an opaque background is exactly how a full-screen program looks
			// broken.
			return m, tea.ClearScreen
		}
		return m, nil

	case spinner.TickMsg:
		if !m.loading {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(typed)
		return m, cmd

	case introTickMsg:
		if m.reveal < 0 {
			return m, nil
		}
		width := m.revealWidth()
		m.reveal += introStep
		if m.reveal >= width {
			m.reveal = -1
			return m, nil
		}
		return m, introTick()

	case catalogLoadedMsg:
		m.loading = false
		m.catalog, m.catalogErr = typed.catalog, typed.err
		m.refreshToday()
		m.rebuildEntries()
		return m, nil

	case workspacesLoadedMsg:
		m.workspaces = typed.workspaces
		if typed.err != nil {
			m.err = typed.err
		}
		return m, m.ensureBrief()

	case briefLoadedMsg:
		if typed.err == nil {
			m.brief = typed.detail
			m.briefOffset = 0
		}
		return m, nil

	case attemptsLoadedMsg:
		if typed.err == nil {
			m.attempts = typed.attempts
		}
		return m, nil

	case detailLoadedMsg:
		m.loading = false
		if typed.err != nil {
			m.err = typed.err
			return m, nil
		}
		m.detail = typed.detail
		m.languageIndex = 0
		m.back = m.screen
		m.screen = screenDetail
		return m, nil

	case startedMsg:
		m.loading = false
		if typed.err != nil {
			m.err = typed.err
			return m, nil
		}
		m.status = fmt.Sprintf("workspace created at %s", typed.result.Workspace)
		m.statusAt = time.Now()
		ws := WorkspaceSummary{
			ChallengeID:      typed.result.Challenge,
			ChallengeVersion: typed.result.Version,
			Language:         typed.result.Language,
			Path:             typed.result.Workspace,
			State:            "created",
		}
		m.workspace = &ws
		m.back = m.screen
		m.screen = screenWorkspace
		return m, tea.Batch(loadWorkspaces(m.svc), loadBrief(m.svc, ws.ChallengeID))

	case testedMsg:
		m.loading = false
		if typed.err != nil {
			var required *ConsentRequired
			if errors.As(typed.err, &required) {
				m.consent = required
				m.err = nil
				return m, nil
			}
			m.err = typed.err
			return m, nil
		}
		m.results = &typed.view
		m.resultPos = 0
		m.showLog = false
		m.back = m.screen
		m.screen = screenResults
		return m, loadWorkspaces(m.svc)

	case consentedMsg:
		if typed.err != nil {
			m.loading = false
			m.err = typed.err
			return m, nil
		}
		if m.testPath == "" {
			m.loading = false
			return m, nil
		}
		return m, tea.Batch(runTests(m.svc, m.testPath), m.spinner.Tick)

	case syncedMsg:
		m.loading = false
		if typed.err != nil {
			m.err = typed.err
			return m, nil
		}
		m.status = syncStatus(typed.result)
		m.statusAt = time.Now()
		return m, loadCatalog(m.svc)

	case editorReturnedMsg:
		if typed.err != nil {
			m.err = typed.err
			return m, nil
		}
		m.status = "editor closed"
		m.statusAt = time.Now()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(typed)
	}

	return m, nil
}

func syncStatus(result SyncResult) string {
	switch {
	case result.Offline:
		return "offline: using the cached catalog"
	case result.Changed:
		return "catalog updated to " + result.CatalogVersion
	default:
		return "catalog is current (" + result.CatalogVersion + ")"
	}
}

// handleKey applies global keys first, then delegates to the active screen.
func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if matches(msg, m.keys.Quit) {
		return m, tea.Quit
	}

	// The consent prompt owns the keyboard while it is open: a stray key must not
	// navigate away from a decision about running someone else's code.
	if m.consent != nil {
		return m, m.updateConsent(msg)
	}

	// Number keys are the navigation: the tabs carry their index, so [1] means
	// what it says. Search keeps the digits while it is open.
	if cmd, handled := m.numberKey(msg); handled {
		return m, cmd
	}

	// Search input owns the keyboard while it is open, except for escape.
	if m.searching && m.screen == screenExplore {
		if matches(msg, []string{"esc"}) {
			m.searching = false
			m.search.Blur()
			return m, nil
		}
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		m.applyFilters()
		return m, cmd
	}

	// H jumps to history from anywhere, so progress is one keystroke away no
	// matter how deep the user is.
	if matches(msg, []string{"H"}) && m.screen != screenHistory && m.screen != screenHelp {
		m.screen = screenHistory
		return m, nil
	}

	if matches(msg, m.keys.Help) && m.screen != screenHelp {
		m.back = m.screen
		m.screen = screenHelp
		return m, nil
	}
	if matches(msg, m.keys.Back) {
		if m.screen == screenHome && m.nextCursor >= 0 {
			m.nextCursor = -1
			return m, nil
		}
		return m, m.goBack()
	}

	switch m.screen {
	case screenHome:
		return m, m.updateHome(msg)
	case screenExplore:
		return m, m.updateExplore(msg)
	case screenDetail:
		return m, m.updateDetail(msg)
	case screenWorkspace:
		return m, m.updateWorkspace(msg)
	case screenResults:
		return m, m.updateResults(msg)
	case screenHistory:
		return m, m.updateHistory(msg)
	}
	return m, nil
}

// ensureBrief loads the statement when the workspace screen would otherwise have
// nothing to read.
func (m *Model) ensureBrief() tea.Cmd {
	if m.workspace == nil {
		if latest, ok := m.resumeCandidate(); ok {
			m.workspace = &latest
		} else {
			return nil
		}
	}
	if m.brief != nil && m.brief.Entry.ID == m.workspace.ChallengeID {
		return nil
	}
	return loadBrief(m.svc, m.workspace.ChallengeID)
}

// numberKey maps the digits the tabs advertise to their views. A view that cannot
// be reached says why instead of doing nothing.
func (m *Model) numberKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "1":
		m.screen, m.err = screenHome, nil
		return nil, true
	case "2":
		m.screen, m.err = screenExplore, nil
		if len(m.filtered) == 0 {
			m.applyFilters()
		}
		return nil, true
	case "3":
		if latest, ok := m.resumeCandidate(); ok {
			m.screen, m.err = screenWorkspace, nil
			m.workspace = &latest
			return m.ensureBrief(), true
		}
		m.status, m.statusAt = "no workspace yet — press 2 to pick a challenge", time.Now()
		return nil, true
	case "4":
		m.screen, m.err = screenHistory, nil
		return nil, true
	case "5":
		m.status, m.statusAt = "settings is not implemented yet", time.Now()
		return nil, true
	}
	return nil, false
}

// goBack pops to the previous screen, or stays put at a root.
func (m *Model) goBack() tea.Cmd {
	switch m.screen {
	case screenHome:
		return tea.Quit
	case screenHelp:
		m.screen = m.back
	case screenDetail:
		m.screen = screenExplore
	case screenResults:
		if m.workspace != nil {
			m.screen = screenWorkspace
			return nil
		}
		m.screen = screenDetail
	case screenWorkspace:
		m.screen = screenHome
	case screenExplore, screenHistory:
		m.screen = screenHome
	}
	m.err = nil
	return nil
}

// View composes the shell: header, navigation, content, status bar. Every screen
// returns content only, which is what keeps the rhythm identical across views.
func (m *Model) View() string {
	if !m.sized {
		return ""
	}
	if m.width < 24 || m.height < 8 {
		return m.theme.Warning("terminal too small") + "\n" +
			m.theme.Muted(fmt.Sprintf("%dx%d — need at least 24x8", m.width, m.height))
	}

	var body string
	if m.consent != nil {
		body = m.viewConsent()
	} else {
		switch m.screen {
		case screenHome:
			body = m.viewHome()
		case screenExplore:
			body = m.viewExplore()
		case screenDetail:
			body = m.viewDetail()
		case screenWorkspace:
			body = m.viewWorkspace()
		case screenResults:
			body = m.viewResults()
		case screenHistory:
			body = m.viewHistory()
		case screenHelp:
			body = m.helpView()
		}
	}

	header := indentBlock(m.viewHeader(), m.marginX())
	tabs := m.viewTabs()
	status := m.viewStatus()

	// Header, the optional navigation, a rule and the status bar always take a
	// line; the body gets the rest, and is padded so the status bar sits on the
	// last row of the terminal rather than floating after the content.
	available := m.bodyLines()

	chrome := header + "\n"
	if tabs != "" {
		chrome += tabs + "\n"
	}
	chrome += indentBlock(m.theme.Faint(strings.Repeat(m.glyphs.Rule, m.contentWidth())),
		m.marginX()) + "\n"

	bodyLines := strings.Split(indentBlock(fitLines(body, available), m.marginX()), "\n")
	for len(bodyLines) < available {
		bodyLines = append(bodyLines, "")
	}
	if len(bodyLines) > available {
		bodyLines = bodyLines[:available]
	}

	page := chrome + strings.Join(bodyLines, "\n") + "\n" +
		indentBlock(status, m.marginX())

	// One row of air above and below: the page sits inside the terminal instead of
	// being pinned to its edges.
	return m.theme.Backdrop(m.width, m.height, "\n"+page+"\n")
}

// navTabs is the primary navigation. Settings is present but disabled until the
// screen exists: a tab that lies is worse than a tab that says "not yet".
func navTabs() []ui.Tab {
	return []ui.Tab{
		{Label: "1 home", Enabled: true},
		{Label: "2 explore", Enabled: true},
		{Label: "3 workspace", Enabled: true},
		{Label: "4 history", Enabled: true},
		{Label: "5 settings", Enabled: false},
	}
}

func (m *Model) activeTab() int {
	switch m.screen {
	case screenExplore, screenDetail:
		return 1
	case screenWorkspace, screenResults:
		return 2
	case screenHistory:
		return 3
	}
	return 0
}

// viewTabs hides the bar below 72 columns: at that width the section name in the
// status bar is the navigation, and five labels would crowd the frame.
func (m *Model) viewTabs() string {
	if m.width < 72 {
		return ""
	}
	return indentBlock(m.theme.TabBar(navTabs(), m.activeTab()), m.marginX())
}

func (m *Model) viewHeader() string {
	brand := m.glyphs.Logo + " PANTHEON"
	version := m.svc.BuildInfo()

	leftPlain := brand + "  " + version
	right := m.crumb()
	if right == "" {
		return m.theme.Secondary(m.glyphs.Logo) + " " +
			m.theme.Strong("PANTHEON") + "  " + m.theme.Faint(version)
	}

	gap := m.contentWidth() - len([]rune(leftPlain)) - len([]rune(right)) - 1
	if gap < 1 {
		return m.theme.Secondary(m.glyphs.Logo) + " " +
			m.theme.Strong("PANTHEON") + "  " + m.theme.Faint(version)
	}

	return m.theme.Secondary(m.glyphs.Logo) + " " +
		m.theme.Strong("PANTHEON") + "  " + m.theme.Faint(version) +
		strings.Repeat(" ", gap) + m.theme.Muted(right)
}

func (m *Model) crumb() string {
	if m.consent != nil {
		return "consent"
	}
	switch m.screen {
	case screenDetail:
		if m.detail != nil {
			return m.detail.Entry.ID
		}
	case screenWorkspace:
		if m.workspace != nil {
			return m.workspace.ChallengeID
		}
	case screenResults:
		if m.results != nil {
			return m.results.Challenge
		}
	case screenHelp:
		return "all shortcuts"
	}
	return ""
}

// mode is the vocabulary a keyboard-first interface uses: you are always in one.
func (m *Model) mode() string {
	if m.searching {
		return "insert"
	}
	return "normal"
}

func (m *Model) sectionLabel() string {
	if m.consent != nil {
		return "consent"
	}
	switch m.screen {
	case screenExplore:
		return "explore"
	case screenDetail:
		return "challenge"
	case screenWorkspace:
		return "workspace"
	case screenResults:
		return "results"
	case screenHistory:
		return "history"
	case screenHelp:
		return "help"
	}
	return "home"
}

// context is the one fact worth carrying in the bar beyond the section name.
func (m *Model) context() string {
	switch m.screen {
	case screenHome:
		if m.catalog == nil {
			return ""
		}
		return fmt.Sprintf("%d challenges", len(m.catalog.SupportedEntries()))
	case screenExplore:
		if len(m.filtered) == 1 {
			return "1 result"
		}
		return fmt.Sprintf("%d results", len(m.filtered))
	case screenDetail:
		if m.detail != nil {
			return m.detail.Entry.Version
		}
	case screenWorkspace:
		if m.workspace != nil {
			return m.workspace.Language + "  " + m.workspace.State
		}
	case screenResults:
		if m.results != nil {
			return m.results.Version
		}
	case screenHistory:
		if len(m.workspaces) == 1 {
			return "1 workspace"
		}
		return fmt.Sprintf("%d workspaces", len(m.workspaces))
	}
	return ""
}

// hintPairs is what the bar offers on the right. Two hints plus help fit 56
// columns; the rest live behind ?.
func (m *Model) hintPairs() [][2]string {
	if m.consent != nil {
		return [][2]string{{"y", "run"}, {"n", "cancel"}}
	}
	switch m.screen {
	case screenHome:
		return [][2]string{{"1-5", "views"}, {"j/k", "browse"}, {"?", "help"}, {"q", "quit"}}
	case screenExplore:
		return [][2]string{{"/", "search"}, {"f", "filter"}, {"?", "help"}}
	case screenDetail:
		return [][2]string{{"s", "start"}, {"t", "test"}, {"?", "help"}}
	case screenWorkspace:
		return [][2]string{{"t", "test"}, {"e", "editor"}, {"?", "help"}}
	case screenResults:
		return [][2]string{{"d", "detail"}, {"t", "rerun"}, {"?", "help"}}
	case screenHistory:
		return [][2]string{{"enter", "open"}, {"?", "help"}}
	case screenHelp:
		return [][2]string{{"q", "close"}}
	}
	return nil
}

// viewStatus is the bottom bar: mode and section always, the transient message or
// the contextual fact when there is one, and the shortcuts that fit.
func (m *Model) viewStatus() string {
	left := []ui.StatusSegment{
		{Text: m.mode(), Tone: ui.StatusMode},
		{Text: m.sectionLabel(), Tone: ui.StatusSection},
	}
	if context := m.context(); context != "" && m.width >= 96 {
		left = append(left, ui.StatusSegment{Text: context, Tone: ui.StatusInfo})
	}

	switch {
	case m.err != nil:
		return m.theme.StatusBar(m.contentWidth(), left,
			[]ui.StatusSegment{{Text: firstLine(m.err.Error()), Tone: ui.StatusError}})
	case m.loading:
		return m.theme.StatusBar(m.contentWidth(), left,
			[]ui.StatusSegment{{Text: m.spinner.View() + " working", Tone: ui.StatusInfo}})
	case m.status != "" && time.Since(m.statusAt) < 8*time.Second:
		return m.theme.StatusBar(m.contentWidth(), left,
			[]ui.StatusSegment{{Text: m.status, Tone: ui.StatusInfo}})
	}

	right := make([]ui.StatusSegment, 0, 5)
	for _, hint := range m.hintPairs() {
		right = append(right, ui.StatusSegment{Text: hint[0] + " " + hint[1], Tone: ui.StatusInfo})
	}
	// On a wide terminal the way out is worth a slot of its own, unless the screen
	// already offers it: two quit hints in one bar is one too many.
	hasQuit := false
	for _, hint := range m.hintPairs() {
		if hint[0] == "q" {
			hasQuit = true
			break
		}
	}
	if m.width >= 110 && !hasQuit {
		right = append(right, ui.StatusSegment{Text: "q quit", Tone: ui.StatusInfo})
	}
	return m.theme.StatusBar(m.contentWidth(), left, right)
}

// pageMargin is the breath between the page and the terminal's edges. Content that
// touches the frame reads as cramped even when it is correct.
const pageMargin = 4

// contentWidth is the page: the terminal less its margins, capped at 120 columns.
// Beyond that the page is centred, because a paragraph stretched across 200
// columns is unreadable and a card pinned to the left edge looks abandoned.
func (m *Model) contentWidth() int {
	return ui.Clamp(m.width-2*pageMargin, 20, 120)
}

// marginX is the left gutter that centres the page on a wide terminal.
func (m *Model) marginX() int {
	margin := (m.width - m.contentWidth()) / 2
	if margin < pageMargin {
		margin = pageMargin
	}
	return margin
}

// bodyLines is the row budget between the rule and the status bar, after the one-row
// breath above and below the page. Screens that draw panes size them from this, so
// the layout fills the terminal at any height.
func (m *Model) bodyLines() int {
	tabs := 0
	if m.width >= 72 {
		tabs = 1
	}
	available := m.height - 3 - tabs - 2
	if available < 1 {
		available = 1
	}
	return available
}

func (m *Model) margin() string { return "" }

// indentBlock applies the left margin to every non-empty line. Indenting in the
// frame rather than at each call site is what keeps six screens on one rhythm;
// prefixing a multi-line string with a margin only indents its first line.
func indentBlock(s string, margin int) string {
	if s == "" {
		return ""
	}
	prefix := ui.Indent(margin)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

// bodyHeight is how many lines a screen may use.
func (m *Model) bodyHeight() int { return ui.Clamp(m.height-6, 4, 60) }

// fitLines keeps content inside the frame so a long list never pushes the footer
// off screen.
func fitLines(s string, max int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= max {
		return s
	}
	if max <= 1 {
		return lines[0]
	}
	return strings.Join(lines[:max-1], "\n") + "\n" + "…"
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// scroll keeps the cursor visible inside a window of visible rows.
func (m *Model) scroll(cursor, total, visible int) int {
	if cursor < m.offset {
		m.offset = cursor
	}
	if cursor >= m.offset+visible {
		m.offset = cursor - visible + 1
	}
	maxOffset := total - visible
	if maxOffset < 0 {
		maxOffset = 0
	}
	m.offset = ui.Clamp(m.offset, 0, maxOffset)
	return m.offset
}

// withTimeout bounds every service call so a hung filesystem cannot freeze the UI.
func withTimeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 90*time.Second)
}
