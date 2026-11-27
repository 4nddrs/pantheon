package ui

import (
	"os"
	"strings"
)

// Spacing scale. A screen picks a step, never a number: consistent rhythm is what
// makes six independently written screens look like one product.
const (
	SpaceXS = 0
	SpaceS  = 1
	SpaceM  = 2
	SpaceL  = 3
	SpaceXL = 4
)

// Indent returns a left margin of n columns.
func Indent(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}

// Glyphs is the character set a screen draws with. Every field has an ASCII
// equivalent, because assuming UTF-8 or a Nerd Font is how a tool looks broken on
// someone else's terminal.
type Glyphs struct {
	Check    string
	Cross    string
	Dot      string
	Arrow    string
	Chevron  string
	Ellipsis string
	Rule     string
	Star     string
	Bullet   string
	// Bar is the card gutter: one column that runs down the left of a block.
	Bar string
	// Logo is the compact brand symbol.
	Logo string
	// Unicode reports whether the set can draw box-drawing art. A terminal
	// without UTF-8 gets the plain wordmark instead of replacement characters.
	Unicode bool
	// Border draws panels: one set for Unicode, one for ASCII.
	Border BorderSet
	// ProgressFilled and ProgressEmpty draw a bar.
	ProgressFilled string
	ProgressEmpty  string
	// Focus marks the row that has the keyboard.
	Focus string
	// Spark is the eight-level activity ramp, low to high.
	Spark []string
}

// BorderSet is the character set for panels. The ASCII set is deliberately the
// classic +-| box: a terminal without UTF-8 gets clean structure, not approximations.
type BorderSet struct {
	TopLeft     string
	TopRight    string
	BottomLeft  string
	BottomRight string
	Horizontal  string
	Vertical    string
}

// UnicodeGlyphs is the default set. The masthead is block art: it exists only in
// this set, because half-blocks rendered as '?' look worse than no banner.
var UnicodeGlyphs = Glyphs{
	Check:          "✓",
	Cross:          "✗",
	Dot:            "·",
	Arrow:          "→",
	Chevron:        "›",
	Ellipsis:       "…",
	Rule:           "─",
	Star:           "★",
	Bullet:         "•",
	Bar:            "▎",
	Logo:           "◇",
	Unicode:        true,
	Border:         BorderSet{"╭", "╮", "╰", "╯", "─", "│"},
	ProgressFilled: "█",
	ProgressEmpty:  "░",
	Focus:          "▸",
	Spark:          []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"},
}

// ASCIIGlyphs is the fallback for terminals without UTF-8.
var ASCIIGlyphs = Glyphs{
	Check:          "ok",
	Cross:          "X",
	Dot:            ".",
	Arrow:          "->",
	Chevron:        ">",
	Ellipsis:       "...",
	Rule:           "-",
	Star:           "*",
	Bullet:         "*",
	Bar:            "|",
	Logo:           "*",
	Border:         BorderSet{"+", "+", "+", "+", "-", "|"},
	ProgressFilled: "#",
	ProgressEmpty:  "-",
	Focus:          ">",
	Spark:          []string{".", ":", "-", "=", "+", "*", "#", "@"},
}

// Wordmark is the product name set for the banner: spaced capitals, because the
// mark is type, not art. It is plain text so every terminal can draw it.
func Wordmark(title string) string {
	return strings.Join(strings.Split(strings.ToUpper(title), ""), " ")
}

// WordmarkWidth is the visible width of Wordmark(title).
func WordmarkWidth(title string) int { return len([]rune(Wordmark(title))) }

// ResolveGlyphs picks a set from the environment.
//
// PANTHEON_ASCII forces the fallback for a terminal that claims UTF-8 but renders
// it badly, which is common over serial connections and some Windows setups.
func ResolveGlyphs(getenv func(string) string) Glyphs {
	if SupportsUnicode(getenv) {
		return UnicodeGlyphs
	}
	return ASCIIGlyphs
}

// SupportsUnicode reports whether the locale looks like it can render UTF-8.
// An unset locale is treated as capable: the overwhelming majority of terminals
// in use are, and refusing them would be the worse default.
func SupportsUnicode(getenv func(string) string) bool {
	if getenv == nil {
		return true
	}
	if getenv("PANTHEON_ASCII") != "" {
		return false
	}
	locale := strings.ToLower(getenv("LC_ALL") + " " + getenv("LC_CTYPE") + " " + getenv("LANG"))
	if strings.TrimSpace(locale) == "" {
		return true
	}
	if strings.Contains(locale, "utf-8") || strings.Contains(locale, "utf8") {
		return true
	}
	// A locale that is explicitly set to something else (C, POSIX) means ASCII.
	return false
}

// ReduceMotion reports whether decorative motion should be suppressed.
// PANTHEON_NO_ANIMATION is deliberately an environment switch rather than a
// config key: it is almost always set per-session or per-host.
func ReduceMotion(getenv func(string) string) bool {
	if getenv == nil {
		return false
	}
	return getenv("PANTHEON_NO_ANIMATION") != ""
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

// IsTerminal reports whether f is attached to a character device.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
