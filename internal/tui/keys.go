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

// helpView renders the overlay as a wrapped grid: a heading and its shortcuts on
// one line each, so five sections fit a 24-row terminal without a scroller. It is
// generated from the same keymap the handlers use, so a shortcut cannot exist in
// the interface and be missing here.
func (m *Model) helpView() string {
	theme, g := m.theme, m.glyphs
	width := m.contentWidth()
	headingWidth := 12

	var b strings.Builder
	b.WriteString(theme.Title("keyboard") + "\n")

	for _, section := range m.helpSections() {
		parts := make([]string, 0, len(section.Items))
		for _, item := range section.Items {
			parts = append(parts, theme.Accent(keyLabel(item[0]))+" "+theme.Muted(item[1]))
		}
		joined := strings.Join(parts, theme.Faint("  "+g.Dot+"  "))

		wrapped := ui.WrapPlain(joined, width-headingWidth)
		lines := strings.Split(wrapped, "\n")
		for i, line := range lines {
			if i == 0 {
				b.WriteString(theme.Heading(ui2Pad(section.Title, headingWidth)) + line + "\n")
				continue
			}
			b.WriteString(ui2Pad("", headingWidth) + line + "\n")
		}
	}

	b.WriteString("\n" + theme.Muted("Pantheon never needs a mouse."))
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
