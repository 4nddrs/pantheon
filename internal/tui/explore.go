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

func (m *Model) viewExplore() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()

	var blocks []string

	// Search: the input owns the line when active, and a quiet summary replaces it
	// when not, so the layout never shifts.
	if m.searching {
		blocks = append(blocks, theme.Accent("/")+" "+m.search.View())
	} else if query := m.search.Value(); query != "" {
		blocks = append(blocks, theme.Muted("search: ")+theme.Body(query))
	}

	blocks = append(blocks, m.filterLine(width))

	if len(m.filtered) == 0 {
		blocks = append(blocks, theme.Panel(g, "challenges",
			theme.Empty(g, "Nothing matches those filters.",
				ui.Wrap("Press tab to widen the filter, or / to clear the search.", width-4)),
			width, ui.PanelFocused))
		return ui.JoinVertical(blocks...)
	}

	// Two rows of border and one row of title come out of the body budget.
	visible := m.bodyHeight() - 7
	if visible < 3 {
		visible = 3
	}
	offset := m.scroll(m.cursor, len(m.filtered), visible)

	var list strings.Builder
	inner := width - 4 // the panel's border and padding
	idWidth := ui.Clamp(inner-26, 12, 40)
	for i := offset; i < offset+visible && i < len(m.filtered); i++ {
		entry := m.filtered[i]
		focused := i == m.cursor

		id := ui.PadRight(ui.Truncate(entry.ID, idWidth, g.Ellipsis), idWidth)
		tail := strings.ToUpper(entry.Difficulty) + "  " + strings.ToUpper(entry.DisplayTime()) +
			"  " + strings.ToUpper(strings.Join(entry.Languages, ","))

		line := theme.Lavender(id) + "  " + theme.Muted(tail)
		switch {
		case theme.CanFill():
			// A filled row is the selection; unfocused rows share the indent so the
			// columns line up.
			prefix := "  "
			if focused {
				list.WriteString(theme.FillRow(prefix+line, inner))
				break
			}
			list.WriteString(prefix + line + strings.Repeat(" ",
				ui.Clamp(inner-len([]rune(id))-len([]rune(tail))-2, 0, inner)))
		case focused:
			list.WriteString(theme.Cursor(true, g, line))
		default:
			list.WriteString(theme.Cursor(false, g, line))
		}
		list.WriteString("\n")
	}
	blocks = append(blocks, theme.Panel(g, "challenges",
		strings.TrimRight(list.String(), "\n"), width, ui.PanelFocused))

	if hidden := len(m.catalog.UnsupportedEntries()); hidden > 0 {
		blocks = append(blocks, theme.Warning(fmt.Sprintf(
			"%d version(s) need a newer Pantheon", hidden)))
	}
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
