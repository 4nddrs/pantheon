// Package ui is Pantheon's terminal design system: semantic styles, a spacing
// scale, glyph sets, and the small components every screen composes.
//
// Two rules keep the identity coherent:
//
//   - Screens ask for meaning (Accent, Muted, Success), never for a colour.
//   - Nothing is emitted without a fallback path: no colour, no Unicode, and no
//     motion each have a supported rendering.
package ui

import (
	"io"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Palette is the colour vocabulary of a theme. Values are ANSI-256 indexes so a
// theme degrades on a terminal without true colour.
type Palette struct {
	Accent  string
	Strong  string
	Body    string
	Muted   string
	Faint   string
	Success string
	Failure string
	Warning string
}

// palettes are the shipped themes.
//
// "default" is warm and editorial: a clay accent, warm greys, and no saturated
// highlight that would compete with code. "terminal" deliberately uses the
// sixteen ANSI base colours so the terminal's own scheme wins — the honest way to
// respect a user's configured foreground and background.
var palettes = map[string]Palette{
	"default": {
		Accent:  "173", // clay
		Strong:  "252",
		Body:    "250",
		Muted:   "243",
		Faint:   "240",
		Success: "108",
		Failure: "167",
		Warning: "179",
	},
	"nord": {
		Accent:  "110",
		Strong:  "253",
		Body:    "252",
		Muted:   "245",
		Faint:   "240",
		Success: "150",
		Failure: "174",
		Warning: "222",
	},
	"catppuccin": {
		Accent:  "183",
		Strong:  "254",
		Body:    "253",
		Muted:   "245",
		Faint:   "240",
		Success: "157",
		Failure: "211",
		Warning: "223",
	},
	"gruvbox": {
		Accent:  "214",
		Strong:  "223",
		Body:    "223",
		Muted:   "245",
		Faint:   "241",
		Success: "142",
		Failure: "167",
		Warning: "214",
	},
	"mono": {
		Accent:  "252",
		Strong:  "255",
		Body:    "252",
		Muted:   "245",
		Faint:   "240",
		Success: "252",
		Failure: "252",
		Warning: "250",
	},
	// terminal-native: ANSI base colours, remapped by the user's terminal theme.
	"terminal": {
		Accent:  "6",
		Strong:  "15",
		Body:    "7",
		Muted:   "8",
		Faint:   "8",
		Success: "2",
		Failure: "1",
		Warning: "3",
	},
}

// ThemeNames lists the shipped themes for help output and validation.
func ThemeNames() []string {
	return []string{"default", "nord", "catppuccin", "gruvbox", "mono", "terminal"}
}

// Theme renders styled text. When Color is false every method returns its input
// unchanged, so output stays valid for pipes, dumb terminals, and NO_COLOR.
type Theme struct {
	Name     string
	Color    bool
	Fallback bool
	// Native is true for the terminal-native theme, where structure must come
	// from weight and spacing rather than hue.
	Native bool

	palette  Palette
	renderer *lipgloss.Renderer
}

// NewTheme resolves a theme by name. An unknown name falls back to the default
// palette and records the fact, rather than failing a command over cosmetics.
func NewTheme(name string, color bool) Theme {
	palette, ok := palettes[name]
	fallback := false
	if !ok {
		palette = palettes["default"]
		fallback = name != "" && name != "default"
		name = "default"
	}

	// A per-theme renderer keeps two themes with different colour decisions
	// usable in one process, which is what makes styling testable without
	// mutating package state.
	renderer := lipgloss.NewRenderer(io.Discard)
	if color {
		renderer.SetColorProfile(termenv.ANSI256)
	} else {
		renderer.SetColorProfile(termenv.Ascii)
	}

	return Theme{
		Name:     name,
		Color:    color,
		Fallback: fallback,
		Native:   name == "terminal",
		palette:  palette,
		renderer: renderer,
	}
}

func (t Theme) style(code string) lipgloss.Style {
	if t.renderer == nil {
		return lipgloss.NewStyle()
	}
	if !t.Color {
		return t.renderer.NewStyle()
	}
	return t.renderer.NewStyle().Foreground(lipgloss.Color(code))
}

// Accent is the theme's primary colour: identifiers, prompts, selection markers.
func (t Theme) Accent(s string) string { return t.style(t.palette.Accent).Render(s) }

// Strong is for names and the current focus.
func (t Theme) Strong(s string) string { return t.style(t.palette.Strong).Render(s) }

// Body is the default text colour.
func (t Theme) Body(s string) string { return t.style(t.palette.Body).Render(s) }

// Muted is secondary information.
func (t Theme) Muted(s string) string { return t.style(t.palette.Muted).Render(s) }

// Faint is structure that should almost disappear: rules, gutters, counts.
func (t Theme) Faint(s string) string { return t.style(t.palette.Faint).Render(s) }

// Success marks a passing result.
func (t Theme) Success(s string) string { return t.style(t.palette.Success).Render(s) }

// Failure marks a failing result.
func (t Theme) Failure(s string) string { return t.style(t.palette.Failure).Render(s) }

// Warning marks something that needs attention but did not fail.
func (t Theme) Warning(s string) string { return t.style(t.palette.Warning).Render(s) }

// Heading is a section header: strong and spaced, never boxed.
func (t Theme) Heading(s string) string {
	return t.style(t.palette.Strong).Bold(true).Render(s)
}

// Title is the largest text on a screen.
func (t Theme) Title(s string) string {
	return t.style(t.palette.Strong).Bold(true).Render(s)
}

// Selected marks the focused row. Weight carries it in terminal-native mode,
// where a background colour would fight the user's own selection colour.
func (t Theme) Selected(s string) string {
	if t.Native {
		return t.style(t.palette.Strong).Bold(true).Underline(true).Render(s)
	}
	return t.style(t.palette.Strong).Bold(true).Render(s)
}

// Dimmed renders a row that is present but out of focus.
func (t Theme) Dimmed(s string) string { return t.style(t.palette.Muted).Render(s) }
