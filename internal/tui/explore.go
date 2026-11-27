package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/challenge"
	"github.com/4nddrs/pantheon/internal/ui"
)

// filterLabels are the three filterable fields, in cycle order.
var filterLabels = [3]string{"category", "difficulty", "language"}

// filterOptions returns the values a field cycles through, starting with "any".
func filterOptions(field int) []string {
	switch field {
	case 0:
		return append([]string{""}, challenge.Categories...)
	case 1:
		return append([]string{""}, challenge.Difficulties...)
	default:
		return append([]string{""}, challenge.Runners...)
	}
}

func (m *Model) rebuildEntries() {
	if m.catalog == nil {
		m.entries = nil
		m.filtered = nil
		return
	}
	m.entries = m.catalog.Latest()
	m.applyFilters()
}

// applyFilters recomputes the visible list. Filtering is local and instant: the
// catalog is already in memory, so it should not feel like a query.
func (m *Model) applyFilters() {
	query := strings.ToLower(strings.TrimSpace(m.search.Value()))

	m.filtered = m.filtered[:0]
	for _, entry := range m.entries {
		if !m.matchesFilters(entry) {
			continue
		}
		if query != "" &&
			!strings.Contains(strings.ToLower(entry.ID), query) &&
			!strings.Contains(strings.ToLower(entry.Title), query) &&
			!strings.Contains(strings.ToLower(entry.Description), query) {
			continue
		}
		m.filtered = append(m.filtered, entry)
	}

	if len(m.filtered) == 0 {
		m.cursor = 0
		return
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
}

func (m *Model) matchesFilters(entry catalog.Entry) bool {
	if want := m.filterValues[0]; want != "" && entry.Category != want {
		return false
	}
	if want := m.filterValues[1]; want != "" && entry.Difficulty != want {
		return false
	}
	if want := m.filterValues[2]; want != "" {
		found := false
		for _, lang := range entry.Languages {
			if lang == want {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (m *Model) updateExplore(msg tea.KeyMsg) tea.Cmd {
	switch {
	case matches(msg, m.keys.Search):
		m.searching = true
		m.search.Focus()
		return nil
	case matches(msg, m.keys.Filter):
		m.filterField = (m.filterField + 1) % len(filterLabels)
	case matches(msg, m.keys.NextField):
		m.cycleFilterValue()
	case matches(msg, m.keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}
	case matches(msg, m.keys.Down):
		if m.cursor < len(m.filtered)-1 {
			m.cursor++
		}
	case matches(msg, m.keys.Home):
		m.cursor = 0
	case matches(msg, m.keys.End):
		if len(m.filtered) > 0 {
			m.cursor = len(m.filtered) - 1
		}
	case matches(msg, m.keys.Open):
		if len(m.filtered) == 0 {
			return nil
		}
		m.loading = true
		m.err = nil
		return tea.Batch(loadDetail(m.svc, m.filtered[m.cursor].ID), m.spinner.Tick)
	}
	return nil
}

// cycleFilterValue advances the current filter field through its options.
func (m *Model) cycleFilterValue() {
	options := filterOptions(m.filterField)
	current := m.filterValues[m.filterField]

	index := 0
	for i, option := range options {
		if option == current {
			index = i
			break
		}
	}
	next := options[(index+1)%len(options)]
	m.filterValues[m.filterField] = next
	m.applyFilters()
}

// viewExplore is a master-detail layout: the list on the left, the selected
// challenge on the right, both filling the body. Below 100 columns the preview
// goes away and the list takes the screen — enter still opens the full challenge.
func (m *Model) viewExplore() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()

	var head []string
	if m.searching {
		head = append(head, theme.Accent("/")+" "+m.search.View())
	} else if query := m.search.Value(); query != "" {
		head = append(head, theme.Muted("search: ")+theme.Body(query))
	}
	head = append(head, m.filterLine(width))

	if len(m.filtered) == 0 {
		return ui.JoinVertical(strings.Join(head, "\n"), theme.PanelSize(g, "challenges",
			theme.Empty(g, "Nothing matches those filters.",
				ui.Wrap("Press tab to widen the filter, or / to clear the search.", width-6)),
			width, m.paneHeight(), ui.PanelFocused))
	}

	body := m.paneHeight()
	var panes string

	switch {
	case width < 84:
		rows, visible := m.challengeRows(width-6, body-2)
		m.keepCursorVisible(visible)
		panes = theme.PanelSize(g, "challenges", rows, width, body, ui.PanelFocused)
	default:
		listWidth := ui.Clamp(width*40/100, 46, 62)
		previewWidth := width - listWidth - 2

		rows, visible := m.challengeRows(listWidth-6, body-2)
		m.keepCursorVisible(visible)

		panes = ui.JoinColumns(
			theme.PanelSize(g, "challenges", rows, listWidth, body, ui.PanelFocused),
			listWidth, 2,
			theme.PanelSize(g, "challenge", m.challengePreview(previewWidth-6), previewWidth,
				body, ui.PanelDefault))
	}

	blocks := append([]string{}, head...)
	blocks = append(blocks, panes)

	if hidden := len(m.catalog.UnsupportedEntries()); hidden > 0 {
		blocks = append(blocks, theme.Warning(fmt.Sprintf(
			"%d version(s) need a newer Pantheon", hidden)))
	}
	return ui.JoinVertical(blocks...)
}

// paneHeight is the body minus the filter lines that sit above the panes.
func (m *Model) paneHeight() int {
	head := 2
	if m.searching || strings.TrimSpace(m.search.Value()) != "" {
		head += 2
	}
	height := m.bodyLines() - head
	if height < 5 {
		return 5
	}
	return height
}

// keepCursorVisible scrolls the list window so the selected row stays on screen.
func (m *Model) keepCursorVisible(visible int) {
	if visible < 3 {
		visible = 3
	}
	m.scroll(m.cursor, len(m.filtered), visible)
}

// challengeRows renders the list pane content and returns how many rows fit.
func (m *Model) challengeRows(inner, height int) (string, int) {
	theme, g := m.theme, m.glyphs

	visible := height - 2 // borders and the panel's title row are outside this
	if visible < 3 {
		visible = 3
	}

	offset := m.scroll(m.cursor, len(m.filtered), visible)
	idWidth := ui.Clamp(inner-16, 14, 40)

	var list strings.Builder
	for i := offset; i < offset+visible && i < len(m.filtered); i++ {
		entry := m.filtered[i]
		focused := i == m.cursor

		id := ui.PadRight(ui.Truncate(entry.ID, idWidth, g.Ellipsis), idWidth)
		// The list carries identity and one classifier; time and languages live in
		// the preview, where there is room for them.
		tail := strings.ToUpper(entry.Difficulty)

		line := theme.Lavender(id) + "  " + theme.Muted(tail)
		switch {
		case theme.CanFill():
			if focused {
				list.WriteString(theme.FillRow("  "+line, inner))
				break
			}
			list.WriteString("  " + line + strings.Repeat(" ",
				ui.Clamp(inner-ui.VisibleWidth(line)-2, 0, inner)))
		case focused:
			list.WriteString(theme.Cursor(true, g, line))
		default:
			list.WriteString(theme.Cursor(false, g, line))
		}
		list.WriteString("\n")
	}
	return strings.TrimRight(list.String(), "\n"), visible
}

// challengePreview is the right-hand pane: everything the catalog knows about the
// selected challenge, without leaving the list.
func (m *Model) challengePreview(width int) string {
	theme, g := m.theme, m.glyphs
	if len(m.filtered) == 0 {
		return ""
	}
	entry := m.filtered[m.cursor]

	head := theme.Title(ui.Truncate(entry.Title, width, g.Ellipsis))
	if entry.Subtitle != "" {
		head += "\n" + theme.Muted(ui.Wrap(entry.Subtitle, width))
	}

	meta := []string{
		theme.Badge(entry.Category),
		theme.Badge(entry.Difficulty),
		theme.Faint(strings.ToUpper(entry.DisplayTime())),
	}
	head += "\n" + strings.Join(meta, theme.Faint(" "))

	var blocks []string
	blocks = append(blocks, head)

	if entry.Description != "" {
		blocks = append(blocks, theme.Body(ui.Wrap(entry.Description, width)))
	}

	languages := "—"
	if len(entry.Languages) > 0 {
		langs := make([]string, 0, len(entry.Languages))
		for _, lang := range entry.Languages {
			langs = append(langs, theme.Lavender(strings.ToUpper(lang)))
		}
		languages = strings.Join(langs, "  ")
	}
	fields := theme.Field(g, "languages", languages, 11) + "\n" +
		theme.Field(g, "version", entry.Version, 11)
	blocks = append(blocks, fields)

	blocks = append(blocks, theme.Action("enter", "open the challenge"))
	return ui.JoinVertical(blocks...)
}

func (m *Model) filterLine(width int) string {
	theme := m.theme
	parts := make([]string, 0, len(filterLabels))

	for i, label := range filterLabels {
		value := m.filterValues[i]
		shown := value
		if shown == "" {
			shown = "any"
		}
		text := label + ": " + shown
		switch {
		case i == m.filterField:
			parts = append(parts, theme.Accent(text))
		case value != "":
			parts = append(parts, theme.Body(text))
		default:
			parts = append(parts, theme.Faint(text))
		}
	}

	line := strings.Join(parts, theme.Faint("   "))
	if width < 60 {
		return line
	}
	return line + theme.Faint(fmt.Sprintf("   %d shown", len(m.filtered)))
}
