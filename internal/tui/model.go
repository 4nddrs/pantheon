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

	// today is the catalog's daily suggestion, recomputed whenever the catalog is
	// loaded. It is a value of the catalog, so it needs no service call and no
	// network: the rule is pure.
	today     *catalog.Entry
	todayDate string

	// reveal is how many columns of the masthead have been drawn. -1 means "all of
	// it": the reduced-motion state, and the final state of the entrance.
	reveal int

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
		filterValues:  [3]string{"", "", ""},
		width:         80,
		height:        24,
	}
}

// Init starts the two loads the home screen needs, plus the masthead entrance
// unless motion was suppressed.
func (m *Model) Init() tea.Cmd {
	loads := []tea.Cmd{loadCatalog(m.svc), loadWorkspaces(m.svc)}
	if m.reveal >= 0 && m.glyphs.BannerWidth() > 0 {
		loads = append(loads, introTick())
	}
	return tea.Batch(loads...)
}

// Update is the single entry point for every message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = typed.Width, typed.Height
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
		width := m.glyphs.BannerWidth()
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
		return m, loadWorkspaces(m.svc)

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

// View composes the frame: header, content, footer. Every screen returns content
// only, which is what keeps the visual rhythm identical across six views.
func (m *Model) View() string {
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

	header := m.viewHeader()
	footer := m.viewFooter()

	// Header, two rules, and however many lines the footer needed at this width.
	available := m.height - 3 - (strings.Count(footer, "\n") + 1)
	if available < 1 {
		available = 1
	}
	body = indentBlock(body, 3)
	return header + "\n" +
		m.theme.Faint(strings.Repeat(m.glyphs.Rule, m.width)) + "\n" +
		fitLines(body, available) + "\n" +
		m.theme.Faint(strings.Repeat(m.glyphs.Rule, m.width)) + "\n" +
		footer
}

func (m *Model) viewHeader() string {
	left := m.theme.Accent(m.glyphs.Bar) + " " +
		m.theme.Title("pantheon") + "  " + m.theme.Faint(m.svc.BuildInfo())

	if m.screen == screenHome {
		return left
	}
	crumb := m.crumb()
	right := m.theme.Muted(crumb)
	if m.width > len([]rune(left))+len([]rune(crumb))+8 {
		gap := m.width - len([]rune(left)) - len([]rune(crumb)) - 2
		return left + strings.Repeat(" ", gap) + right
	}
	return left + "  " + right
}

func (m *Model) crumb() string {
	if m.consent != nil {
		return "consent"
	}
	switch m.screen {
	case screenExplore:
		return "explore"
	case screenDetail:
		if m.detail != nil {
			return m.detail.Entry.ID
		}
		return "challenge"
	case screenWorkspace:
		if m.workspace != nil {
			return m.workspace.ChallengeID
		}
		return "workspace"
	case screenResults:
		if m.results != nil {
			return m.results.Challenge + " · results"
		}
		return "results"
	case screenHistory:
		return "history"
	case screenHelp:
		return "help"
	}
	return ""
}

func (m *Model) viewFooter() string {
	if m.err != nil {
		return m.theme.Failure("pantheon: " + firstLine(m.err.Error()))
	}
	if m.loading {
		return m.theme.Loading(m.spinner.View(), "working", m.reducedMotion)
	}
	if m.status != "" && time.Since(m.statusAt) < 8*time.Second {
		return m.theme.Muted(m.status)
	}

	if m.consent != nil {
		return m.packHints([][2]string{{"y", "run it"}, {"n", "cancel"}})
	}

	switch m.screen {
	case screenHome:
		return m.packHints([][2]string{{"t", "today"}, {"e", "explore"},
			{"w", "continue"}, {"H", "history"}, {"?", "help"}, {"q", "quit"}})
	case screenExplore:
		return m.packHints([][2]string{{"/", "search"}, {"f", "filter"},
			{"enter", "details"}, {"q", "back"}})
	case screenDetail:
		return m.packHints([][2]string{{"l", "language"}, {"s", "start"},
			{"e", "editor"}, {"t", "test"}, {"q", "back"}})
	case screenWorkspace:
		return m.packHints([][2]string{{"t", "test"}, {"e", "editor"}, {"q", "home"}})
	case screenResults:
		return m.packHints([][2]string{{"j/k", "move"}, {"d", "detail"},
			{"t", "run again"}, {"q", "back"}})
	case screenHistory:
		return m.packHints([][2]string{{"j/k", "move"}, {"enter", "open"}, {"q", "back"}})
	case screenHelp:
		return m.theme.Muted("Pantheon never needs a mouse.") +
			m.theme.Faint("   "+m.glyphs.Dot+"   ") +
			m.theme.Hints(m.glyphs, [2]string{"q", "close"})
	}
	return ""
}

// packHints lays the footer out in at most two lines. A footer that clips "quit"
// off the screen at 56 columns is a footer that hides the way out.
func (m *Model) packHints(pairs [][2]string) string {
	const maxLines = 2

	theme, g := m.theme, m.glyphs
	separator := "  " + g.Dot + "  "
	separatorPlain := len([]rune(separator))

	var lines []string
	line, widthUsed := "", 0

	for _, pair := range pairs {
		plain := len([]rune(pair[0] + " " + pair[1]))
		if widthUsed > 0 && widthUsed+separatorPlain+plain > m.width {
			lines = append(lines, line)
			line, widthUsed = "", 0
			if len(lines) == maxLines {
				break
			}
		}
		if widthUsed > 0 {
			line += theme.Faint(separator)
			widthUsed += separatorPlain
		}
		line += theme.Hint(pair[0], pair[1])
		widthUsed += plain
	}
	if line != "" && len(lines) < maxLines {
		lines = append(lines, line)
	}

	// Whatever did not fit is still reachable through ?; say so rather than
	// silently dropping it.
	if len(lines) == maxLines && strings.Count(strings.Join(lines, "\n"), g.Dot) < len(pairs)-1 {
		lines[maxLines-1] = ui.Truncate(lines[maxLines-1], m.width, g.Ellipsis)
	}
	return strings.Join(lines, "\n")
}

// contentWidth is the column budget: capped at 92 so a wide terminal does not
// stretch a paragraph into an unreadable line.
func (m *Model) contentWidth() int { return ui.Clamp(m.width-6, 20, 92) }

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
