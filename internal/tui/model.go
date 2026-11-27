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

// View composes the page: a centred, framed window with the brand and version in
// its top edge, navigation inside it, the screen's body, and the controls written
// into the bottom edge. Whatever the terminal has left over is margin around the
// window, not emptiness inside it.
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

	bodyLines := strings.Split(indentBlock(body, 2), "\n")
	if limit := m.bodyLines(); len(bodyLines) > limit {
		bodyLines = bodyLines[:limit]
	}

	lines := make([]string, 0, len(bodyLines)+4)
	lines = append(lines, "  "+m.navLine(), "")
	lines = append(lines, bodyLines...)
	lines = append(lines, "")

	frame := m.theme.Frame(m.glyphs, "PANTHEON  "+m.svc.BuildInfo(), m.footerLine(),
		lines, m.frameWidth(), ui.PanelFocused)

	// Centre the window vertically: the rest of the terminal is its margin.
	frameLines := strings.Count(frame, "\n") + 1
	top := (m.height - frameLines) / 2
	if top < 0 {
		top = 0
	}

	page := strings.Repeat("\n", top) + indentBlock(frame, m.marginX())
	return m.theme.Backdrop(m.width, m.height, page)
}

// navLine is the primary navigation, inside the window's top edge. On a narrow
// page the five labels do not fit, so the current section stands in for them and
// the footer still says how to move.
func (m *Model) navLine() string {
	if m.contentWidth() < 64 {
		return m.theme.Heading(strings.ToUpper(m.sectionLabel()))
	}
	return m.theme.TabBar(navTabs(), m.activeTab())
}

// footerLine is the bottom edge of the window: the controls, or whatever the
// screen needs to say right now.
func (m *Model) footerLine() string {
	switch {
	case m.err != nil:
		return firstLine(m.err.Error())
	case m.loading:
		return "working"
	case m.status != "" && time.Since(m.statusAt) < 8*time.Second:
		return m.status
	case m.consent != nil:
		return "[y] run   [n] cancel"
	}
	if m.frameWidth() < 72 {
		return "[1-5] views   [?] help   [q] quit"
	}
	return "[1-5] views   [j/k] select   [?] help   [q] quit"
}

// navTabs is the primary navigation. Settings is present but disabled until the
// screen exists: a tab that lies is worse than a tab that says "not yet".
func navTabs() []ui.Tab {
	return []ui.Tab{
		{Label: "[1] home", Enabled: true},
		{Label: "[2] explore", Enabled: true},
		{Label: "[3] workspace", Enabled: true},
		{Label: "[4] history", Enabled: true},
		{Label: "[5] settings", Enabled: false},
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

// pageMargin is the margin around the window at the terminal's edges: two columns,
// and no width cap. A fixed 100-column window on a 184-column terminal reads as a
// small tile in the middle of the screen; the window should use the screen.
const pageMargin = 2

// frameWidth is the window: the terminal less its two-column gutter.
func (m *Model) frameWidth() int {
	return ui.Clamp(m.width-2*pageMargin, 40, m.width)
}

// contentWidth is the usable width inside the window: borders, padding and the
// screen's own margin are all outside it.
func (m *Model) contentWidth() int { return ui.Clamp(m.frameWidth()-6, 20, m.frameWidth()) }

// marginX is the left gutter that centres the window.
func (m *Model) marginX() int {
	margin := (m.width - m.frameWidth()) / 2
	if margin < 1 {
		margin = 1
	}
	return margin
}

// bodyLines is the row budget inside the window: the terminal less one row of
// margin, the two borders, the navigation, and the padding above and below.
func (m *Model) bodyLines() int {
	available := m.height - 7
	if available < 1 {
		available = 1
	}
	return available
}

// sectionLabel names the current view for the header and the help overlay.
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
