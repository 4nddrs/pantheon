package tui

import (
	"fmt"
	"strings"

	"github.com/4nddrs/pantheon/internal/ui"
)

// screen identifies which view is active.
type screen int

const (
	screenHome screen = iota
	screenExplore
	screenDetail
	screenWorkspace
	screenResults
	screenHistory
	screenHelp
)

// Keys are the whole keyboard vocabulary. They are declared once so the help
// overlay, the footer and the handlers cannot drift apart.
type Keys struct {
	Quit      []string
	Back      []string
	Help      []string
	Up        []string
	Down      []string
	Home      []string
	End       []string
	Top       []string
	Open      []string
	Search    []string
	Filter    []string
	NextField []string
	Start     []string
	Test      []string
	Edit      []string
	Sync      []string
	Expand    []string
	Language  []string
	Today     []string
	Accept    []string
	Decline   []string
}

// DefaultKeys is the keymap. Single letters are used everywhere because the whole
// interface is reached without modifiers, except for the two that must never be
// ambiguous: ctrl+c always quits.
func DefaultKeys() Keys {
	return Keys{
		Quit:      []string{"ctrl+c"},
		Back:      []string{"esc", "q"},
		Help:      []string{"?"},
		Up:        []string{"up", "k"},
		Down:      []string{"down", "j"},
		Home:      []string{"g"},
		End:       []string{"G"},
		Top:       []string{"h"},
		Open:      []string{"enter"},
		Search:    []string{"/"},
		Filter:    []string{"f"},
		NextField: []string{"tab"},
		Start:     []string{"s"},
		Test:      []string{"t"},
		Edit:      []string{"e"},
		Sync:      []string{"r"},
		Expand:    []string{"d"},
		Language:  []string{"l"},
		Today:     []string{"t"},
		Accept:    []string{"y", "enter"},
		Decline:   []string{"n", "esc"},
	}
}

func matches(msg fmt.Stringer, keys []string) bool {
	pressed := msg.String()
	for _, key := range keys {
		if pressed == key {
			return true
		}
	}
	return false
}

// helpSection is one group of shortcuts in the help overlay.
type helpSection struct {
	Title string
	Items [][2]string
}

func (m *Model) helpSections() []helpSection {
	keys := m.keys
	join := strings.Join

	return []helpSection{
		{"global", [][2]string{
			{join(keys.Back, "/"), "back"},
			{join(keys.Help, "/"), "this help"},
			{join(keys.Quit, "/"), "quit"},
		}},
		{"home", [][2]string{
			{join(keys.Today, "/"), "today's challenge"},
			{"e", "explore challenges"},
			{"w", "continue where you left off"},
			{"H", "history"},
			{join(keys.Sync, "/"), "refresh the catalog"},
		}},
		{"explore", [][2]string{
			{join(keys.Search, "/"), "search"},
			{join(keys.Filter, "/"), "cycle filter field"},
			{join(keys.NextField, "/"), "change filter value"},
			{join(keys.Open, "/"), "challenge details"},
		}},
		{"challenge", [][2]string{
			{join(keys.Language, "/"), "cycle language"},
			{join(keys.Start, "/"), "create workspace"},
			{join(keys.Edit, "/"), "open your editor"},
			{join(keys.Test, "/"), "run the tests"},
		}},
		{"consent", [][2]string{
			{join(keys.Accept, "/"), "run the challenge version"},
			{join(keys.Decline, "/"), "cancel; nothing runs"},
		}},
		{"results", [][2]string{
			{join(keys.Up, "/"), "move"},
			{join(keys.Expand, "/"), "show output detail"},
			{join(keys.Test, "/"), "run again"},
		}},
	}
}

// helpView is the keyboard map, laid out like the rest of the interface: panels of
// keycaps with their descriptions, one row per binding, split into two panes when
// the width allows. On a small terminal it falls back to a compact grid, because
// help that scrolls off the screen is not help. It is generated from the same keymap
// the handlers use, so it cannot go stale.
func (m *Model) helpView() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()
	body := m.bodyLines()
	if body < 8 {
		body = 8
	}

	sections := m.helpSections()
	rows := 0
	for _, section := range sections {
		rows += len(section.Items) + 2
	}

	switch {
	case width >= 90 && rows > body-2:
		split := (len(sections) + 1) / 2
		leftWidth := (width - 2) / 2
		rightWidth := width - leftWidth - 2

		left := theme.PanelSize(g, "keyboard",
			m.helpContent(sections[:split], leftWidth-4, ""), leftWidth, body, ui.PanelFocused)
		right := theme.PanelSize(g, "more",
			m.helpContent(sections[split:], rightWidth-4, "Pantheon never needs a mouse."),
			rightWidth, body, ui.PanelDefault)
		return ui.JoinColumns(left, leftWidth, 2, right)

	case rows <= body-2:
		return theme.PanelSize(g, "keyboard",
			m.helpContent(sections, width-4, "Pantheon never needs a mouse."), width, body,
			ui.PanelFocused)
	}

	return theme.PanelSize(g, "keyboard", m.helpCompact(sections, width-4), width, body,
		ui.PanelFocused)
}

// helpCompact is the fallback for small terminals: sections on one line each, in
// the old inline form, so every binding still fits on screen.
func (m *Model) helpCompact(sections []helpSection, width int) string {
	theme, g := m.theme, m.glyphs

	var b strings.Builder
	for _, section := range sections {
		parts := make([]string, 0, len(section.Items))
		for _, item := range section.Items {
			parts = append(parts, theme.Key(keyLabel(item[0]))+" "+theme.Muted(item[1]))
		}
		joined := strings.Join(parts, theme.Faint("  "+g.Dot+"  "))

		wrapped := ui.WrapPlain(joined, width-12)
		lines := strings.Split(wrapped, "\n")
		for i, line := range lines {
			if i == 0 {
				b.WriteString(theme.Heading(ui2Pad(strings.ToUpper(section.Title), 12)) + line + "\n")
				continue
			}
			b.WriteString(ui2Pad("", 12) + line + "\n")
		}
	}
	return b.String()
}

// helpContent aligns one keycap column across every row of a panel, so the
// descriptions start at the same place no matter how long the key is.
func (m *Model) helpContent(sections []helpSection, width int, footer string) string {
	theme := m.theme

	keyWidth := 0
	for _, section := range sections {
		for _, item := range section.Items {
			if n := ui.VisibleWidth(theme.Key(keyLabel(item[0]))); n > keyWidth {
				keyWidth = n
			}
		}
	}

	var b strings.Builder
	for i, section := range sections {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(theme.Heading(strings.ToUpper(section.Title)) + "\n")
		for _, item := range section.Items {
			key := theme.Key(keyLabel(item[0]))
			description := theme.Muted(ui.Truncate(item[1], ui.Clamp(width-keyWidth-2, 8, width), m.glyphs.Ellipsis))
			b.WriteString(key +
				strings.Repeat(" ", ui.Clamp(keyWidth-ui.VisibleWidth(key)+2, 1, keyWidth)) +
				description + "\n")
		}
	}

	if footer != "" {
		b.WriteString("\n" + theme.Muted(footer))
	}
	return b.String()
}

// keyLabel prefers the plain letter for arrows: "up/k" helps nobody.
func keyLabel(keys string) string {
	switch {
	case strings.Contains(keys, "up"):
		return "k"
	case strings.Contains(keys, "down"):
		return "j"
	}
	return keys
}

// ui2Pad pads a key label so the descriptions align.
func ui2Pad(s string, width int) string {
	if len(s) >= width {
		return s + " "
	}
	return s + strings.Repeat(" ", width-len(s))
}
