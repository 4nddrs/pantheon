// Package ui holds Pantheon's terminal design system.
//
// Styling is semantic: callers ask for Accent or Muted, never for a colour. That
// keeps views free of escape sequences and makes a theme change a single-file
// edit instead of a search across the codebase.
package ui

import (
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Palette is the colour vocabulary of a theme.
type Palette struct {
	Accent  string
	Strong  string
	Muted   string
	Success string
	Failure string
	Warning string
}

// palettes are the shipped themes. Values are ANSI-256 safe so they degrade on
// terminals without true colour.
var palettes = map[string]Palette{
	// Default: warm, quiet, editorial.
	"default": {
		Accent:  "173", // clay
		Strong:  "252",
		Muted:   "243",
		Success: "108",
		Failure: "167",
		Warning: "179",
	},
	"nord": {
		Accent:  "110",
		Strong:  "253",
		Muted:   "245",
		Success: "150",
		Failure: "174",
		Warning: "222",
	},
	"catppuccin": {
		Accent:  "183",
		Strong:  "254",
		Muted:   "245",
		Success: "157",
		Failure: "211",
		Warning: "223",
	},
	"gruvbox": {
		Accent:  "214",
		Strong:  "223",
		Muted:   "245",
		Success: "142",
		Failure: "167",
		Warning: "214",
	},
	"mono": {
		Accent:  "252",
		Strong:  "255",
		Muted:   "245",
		Success: "252",
		Failure: "252",
		Warning: "250",
	},
}

// ThemeNames lists the shipped theme names, for help output.
func ThemeNames() []string {
	return []string{"default", "nord", "catppuccin", "gruvbox", "mono"}
}

// Theme renders styled text. When Color is false every method returns its input
// unchanged, so output stays valid for pipes, dumb terminals, and NO_COLOR.
type Theme struct {
	Name  string
	Color bool
	// Fallback is set when the requested theme does not exist.
	Fallback bool

	palette Palette
	// renderer is per-theme rather than global so that two themes with different
	// colour decisions can exist in the same process, which is what makes the
	// styling testable without mutating package state.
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
	renderer := lipgloss.NewRenderer(io.Discard)
	if color {
		renderer.SetColorProfile(termenv.ANSI256)
	} else {
		renderer.SetColorProfile(termenv.Ascii)
	}

	return Theme{Name: name, Color: color, Fallback: fallback, palette: palette, renderer: renderer}
}

// ColorEnabled applies the conventions every well-behaved CLI follows.
func ColorEnabled(getenv func(string) string, isTerminal bool) bool {
	if getenv == nil {
		return isTerminal
	}
	if getenv("NO_COLOR") != "" {
		return false
	}
	if strings.EqualFold(getenv("TERM"), "dumb") {
		return false
	}
	if force := getenv("CLICOLOR_FORCE"); force != "" && force != "0" {
		return true
	}
	return isTerminal
}

// IsTerminal reports whether f is attached to a character device, which is the
// portable test we need before emitting styling.
func IsTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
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

// Accent is the theme's primary colour: identifiers, prompts.
func (t Theme) Accent(s string) string { return t.style(t.palette.Accent).Render(s) }

// Strong is for names and headings.
func (t Theme) Strong(s string) string { return t.style(t.palette.Strong).Render(s) }

// Muted is for secondary information.
func (t Theme) Muted(s string) string { return t.style(t.palette.Muted).Render(s) }

// Success marks a passing result.
func (t Theme) Success(s string) string { return t.style(t.palette.Success).Render(s) }

// Failure marks a failing result.
func (t Theme) Failure(s string) string { return t.style(t.palette.Failure).Render(s) }

// Warning marks something that needs attention but did not fail.
func (t Theme) Warning(s string) string { return t.style(t.palette.Warning).Render(s) }

// Heading renders a section header.
func (t Theme) Heading(s string) string { return t.style(t.palette.Strong).Bold(true).Render(s) }
