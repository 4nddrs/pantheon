// Package ui is Pantheon's terminal design system: semantic colour tokens, a
// spacing scale, glyph sets, and the components every screen composes.
//
// Two rules keep the identity coherent:
//
//   - Screens ask for meaning (Primary, Secondary, Muted), never for a colour.
//   - Nothing is emitted without a fallback path: no colour, no Unicode, and no
//     motion each have a supported rendering.
package ui

import (
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Profile is what the terminal can render. It is detected once, from the real
// output stream, and carried by the theme so every component degrades the same way.
type Profile int

const (
	// ProfileAscii renders structure and weight only: no colour at all.
	ProfileAscii Profile = iota
	// ProfileANSI16 is the sixteen-colour palette.
	ProfileANSI16
	// ProfileANSI256 is the 256-colour cube.
	ProfileANSI256
	// ProfileTrueColor is 24-bit colour.
	ProfileTrueColor
)

func (p Profile) termenv() termenv.Profile {
	switch p {
	case ProfileTrueColor:
		return termenv.TrueColor
	case ProfileANSI256:
		return termenv.ANSI256
	case ProfileANSI16:
		return termenv.ANSI
	default:
		return termenv.Ascii
	}
}

// DetectProfile resolves what the terminal can render, honouring the usual
// conventions: NO_COLOR and pipes remove colour, COLORTERM announces true colour,
// and TERM decides the rest.
func DetectProfile(getenv func(string) string, isTerminal bool) Profile {
	if !ColorEnabled(getenv, isTerminal) {
		return ProfileAscii
	}

	if getenv != nil {
		if force := getenv("CLICOLOR_FORCE"); force != "" && force != "0" && !isTerminal {
			// Forced colour in a pipe: assume 256 rather than guessing 24-bit.
			return ProfileANSI256
		}
		term := strings.ToLower(getenv("TERM"))
		colorterm := strings.ToLower(getenv("COLORTERM"))
		switch {
		case strings.Contains(colorterm, "truecolor"), strings.Contains(colorterm, "24bit"):
			return ProfileTrueColor
		case strings.Contains(term, "256color"):
			return ProfileANSI256
		case strings.Contains(term, "color"), strings.Contains(term, "ansi"):
			return ProfileANSI16
		case term == "" || term == "dumb":
			return ProfileAscii
		}
	}

	switch termenv.EnvColorProfile() {
	case termenv.TrueColor:
		return ProfileTrueColor
	case termenv.ANSI256:
		return ProfileANSI256
	case termenv.ANSI:
		return ProfileANSI16
	default:
		return ProfileAscii
	}
}

// Palette is the colour vocabulary of a theme. Values are hex strings when the
// theme owns its colours, and ANSI indexes for the terminal-native one, which
// defers to the user's scheme.
type Palette struct {
	Background      string
	Surface         string
	SurfaceElevated string
	SurfaceSubtle   string

	Primary        string
	PrimaryMuted   string
	Secondary      string
	SecondaryMuted string
	Lavender       string

	TextPrimary   string
	TextSecondary string
	TextMuted     string
	TextDisabled  string

	Border        string
	BorderSubtle  string
	BorderFocused string
	BorderActive  string

	Success string
	Warning string
	Error   string
	Info    string
}

// palettes are the shipped themes. Nocturne is the identity: a dark violet
// environment where violet carries structure and pink carries interaction.
var palettes = map[string]Palette{
	"catppuccin": {
		Background:      "#1E1E2E",
		Surface:         "#181825",
		SurfaceElevated: "#313244",
		SurfaceSubtle:   "#29293D",

		Primary:        "#CBA6F7",
		PrimaryMuted:   "#7A5FA8",
		Secondary:      "#F5C2E7",
		SecondaryMuted: "#A87A9A",
		Lavender:       "#B4BEFE",

		TextPrimary:   "#CDD6F4",
		TextSecondary: "#BAC2DE",
		TextMuted:     "#A6ADC8",
		TextDisabled:  "#6C7086",

		Border:        "#45475A",
		BorderSubtle:  "#313244",
		BorderFocused: "#CBA6F7",
		BorderActive:  "#B4BEFE",

		Success: "#A6E3A1",
		Warning: "#F9E2AF",
		Error:   "#F38BA8",
		Info:    "#89B4FA",
	},
	"nocturne": {
		Background:      "#191827",
		Surface:         "#211F32",
		SurfaceElevated: "#29263D",
		SurfaceSubtle:   "#242236",

		Primary:        "#8060C8",
		PrimaryMuted:   "#62508B",
		Secondary:      "#F05C91",
		SecondaryMuted: "#A94470",
		Lavender:       "#B18AFF",

		TextPrimary:   "#D7D3E5",
		TextSecondary: "#A8A3BC",
		TextMuted:     "#817D98",
		TextDisabled:  "#575469",

		Border:        "#39344E",
		BorderSubtle:  "#302C42",
		BorderFocused: "#8060C8",
		BorderActive:  "#B18AFF",

		Success: "#43C995",
		Warning: "#E8B65C",
		Error:   "#E66B78",
		Info:    "#76A9E8",
	},
	"frost": {
		Background:      "#141A26",
		Surface:         "#1A2231",
		SurfaceElevated: "#212B3D",
		SurfaceSubtle:   "#1D2536",

		Primary:        "#6E8EF0",
		PrimaryMuted:   "#4B5F9E",
		Secondary:      "#8FD0FF",
		SecondaryMuted: "#5A87A8",
		Lavender:       "#B9C7FF",

		TextPrimary:   "#D6E1F5",
		TextSecondary: "#A3B1C9",
		TextMuted:     "#7C8AA3",
		TextDisabled:  "#556074",

		Border:        "#2B3648",
		BorderSubtle:  "#232D3D",
		BorderFocused: "#6E8EF0",
		BorderActive:  "#B9C7FF",

		Success: "#4FD1A5",
		Warning: "#E5C07B",
		Error:   "#E06C75",
		Info:    "#7FB4F0",
	},
	"earth": {
		Background:      "#1C1712",
		Surface:         "#241E18",
		SurfaceElevated: "#2E2620",
		SurfaceSubtle:   "#28211B",

		Primary:        "#D08B5B",
		PrimaryMuted:   "#8A5C3D",
		Secondary:      "#E8B65C",
		SecondaryMuted: "#A07A3F",
		Lavender:       "#F0C9A0",

		TextPrimary:   "#EDE3D8",
		TextSecondary: "#C0B3A3",
		TextMuted:     "#8E8172",
		TextDisabled:  "#5F554A",

		Border:        "#3A3128",
		BorderSubtle:  "#302820",
		BorderFocused: "#D08B5B",
		BorderActive:  "#F0C9A0",

		Success: "#8FBF6A",
		Warning: "#E8B65C",
		Error:   "#D9705F",
		Info:    "#8FB3C9",
	},
	"mono": {
		Background:      "#141414",
		Surface:         "#1C1C1C",
		SurfaceElevated: "#242424",
		SurfaceSubtle:   "#202020",

		Primary:        "#C8C8C8",
		PrimaryMuted:   "#7A7A7A",
		Secondary:      "#FFFFFF",
		SecondaryMuted: "#9A9A9A",
		Lavender:       "#E0E0E0",

		TextPrimary:   "#E6E6E6",
		TextSecondary: "#B8B8B8",
		TextMuted:     "#8A8A8A",
		TextDisabled:  "#5A5A5A",

		Border:        "#333333",
		BorderSubtle:  "#2A2A2A",
		BorderFocused: "#C8C8C8",
		BorderActive:  "#FFFFFF",

		Success: "#C8C8C8",
		Warning: "#D0D0D0",
		Error:   "#FFFFFF",
		Info:    "#B0B0B0",
	},
	// terminal-native: the sixteen ANSI colours, remapped by the user's scheme.
	"terminal": {
		Background:      "",
		Surface:         "8",
		SurfaceElevated: "8",
		SurfaceSubtle:   "8",

		Primary:        "6",
		PrimaryMuted:   "4",
		Secondary:      "5",
		SecondaryMuted: "5",
		Lavender:       "4",

		TextPrimary:   "7",
		TextSecondary: "7",
		TextMuted:     "8",
		TextDisabled:  "8",

		Border:        "8",
		BorderSubtle:  "8",
		BorderFocused: "6",
		BorderActive:  "4",

		Success: "2",
		Warning: "3",
		Error:   "1",
		Info:    "4",
	},
}

// themeAliases keep configuration written against earlier theme names working.
// They are compatibility, not identity: the canonical set is ThemeNames.
var themeAliases = map[string]string{
	"default": "catppuccin",
	"nord":    "frost",
	"gruvbox": "earth",
}

// ThemeNames lists the shipped themes, in menu order.
func ThemeNames() []string {
	return []string{"catppuccin", "nocturne", "frost", "earth", "mono", "terminal"}
}

// Theme renders styled text. When Profile is Ascii every method returns its input
// unchanged, so output stays valid for pipes, dumb terminals, and NO_COLOR.
type Theme struct {
	Name     string
	Profile  Profile
	Color    bool
	Fallback bool
	// Native is true for the terminal-native theme, where structure must come
	// from weight and spacing rather than hue.
	Native bool

	palette  Palette
	renderer *lipgloss.Renderer
}

// NewTheme resolves a theme by name from a colour decision. It is the compatibility
// constructor; new call sites should use NewThemeProfile so a 256-colour terminal
// does not receive 24-bit escapes.
func NewTheme(name string, color bool) Theme {
	profile := ProfileAscii
	if color {
		profile = ProfileTrueColor
	}
	return NewThemeProfile(name, profile)
}

// NewThemeProfile resolves a theme by name from what the terminal can render. An
// unknown name falls back to Nocturne and records the fact, rather than failing a
// command over cosmetics.
func NewThemeProfile(name string, profile Profile) Theme {
	resolved := name
	if target, ok := themeAliases[name]; ok {
		resolved = target
	}

	palette, ok := palettes[resolved]
	fallback := !ok
	if fallback {
		palette = palettes["catppuccin"]
		resolved = "catppuccin"
	}

	// A per-theme renderer keeps two themes with different decisions usable in one
	// process, which is what makes styling testable without mutating package state.
	renderer := lipgloss.NewRenderer(io.Discard)
	renderer.SetColorProfile(profile.termenv())

	return Theme{
		Name:     resolved,
		Profile:  profile,
		Color:    profile != ProfileAscii,
		Fallback: fallback && name != "" && name != "default" && name != "catppuccin",
		Native:   resolved == "terminal",
		palette:  palette,
		renderer: renderer,
	}
}

func (t Theme) style(color string) lipgloss.Style {
	if t.renderer == nil || !t.Color || color == "" {
		return lipgloss.NewStyle()
	}
	return t.renderer.NewStyle().Foreground(lipgloss.Color(color))
}

// styled renders s with a foreground colour, treating an empty colour as "leave it
// to the terminal".
func (t Theme) styled(s, color string) string { return t.style(color).Render(s) }

// Primary is the theme's structural colour: identifiers, labels, chrome.
func (t Theme) Primary(s string) string { return t.styled(s, t.palette.Primary) }

// Secondary is the interaction colour: the active tab, the focused value, the key
// that does something.
func (t Theme) Secondary(s string) string { return t.styled(s, t.palette.Secondary) }

// Lavender is the emphasis colour: titles, links, highlighted information.
func (t Theme) Lavender(s string) string { return t.styled(s, t.palette.Lavender) }

// Info marks informational messages.
func (t Theme) Info(s string) string { return t.styled(s, t.palette.Info) }

// Accent is the historical name for Primary, kept so screens migrate without a
// flag day.
func (t Theme) Accent(s string) string { return t.Primary(s) }

// AccentSoft is the historical name for Lavender.
func (t Theme) AccentSoft(s string) string { return t.Lavender(s) }

// Strong is for names and the current focus.
func (t Theme) Strong(s string) string { return t.style(t.palette.TextPrimary).Bold(true).Render(s) }

// Body is the default text colour.
func (t Theme) Body(s string) string { return t.styled(s, t.palette.TextPrimary) }

// Muted is secondary information.
func (t Theme) Muted(s string) string { return t.styled(s, t.palette.TextSecondary) }

// Faint is structure that should almost disappear: rules, gutters, counts.
func (t Theme) Faint(s string) string { return t.styled(s, t.palette.TextMuted) }

// Disabled marks something that exists but cannot be chosen.
func (t Theme) Disabled(s string) string { return t.styled(s, t.palette.TextDisabled) }

// Success marks a passing result.
func (t Theme) Success(s string) string { return t.styled(s, t.palette.Success) }

// Failure marks a failing result.
func (t Theme) Failure(s string) string { return t.styled(s, t.palette.Error) }

// Warning marks something that needs attention but did not fail.
func (t Theme) Warning(s string) string { return t.styled(s, t.palette.Warning) }

// Heading is a section header: strong and spaced, never boxed.
func (t Theme) Heading(s string) string {
	return t.style(t.palette.TextPrimary).Bold(true).Render(s)
}

// Title is the largest text on a screen.
func (t Theme) Title(s string) string {
	return t.style(t.palette.TextPrimary).Bold(true).Render(s)
}

// Selected marks the focused row. Weight carries it in terminal-native mode,
// where a background colour would fight the user's own selection colour.
func (t Theme) Selected(s string) string {
	if t.Native {
		return t.style(t.palette.TextPrimary).Bold(true).Underline(true).Render(s)
	}
	return t.style(t.palette.Lavender).Bold(true).Render(s)
}

// Dimmed renders a row that is present but out of focus.
func (t Theme) Dimmed(s string) string { return t.styled(s, t.palette.TextSecondary) }
