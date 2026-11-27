package ui

import (
	"strings"
	"testing"
)

// styled builds text with real escape sequences so width arithmetic is exercised
// against what the renderer actually produces, not a hand-written stub.
func styled(t *testing.T, parts ...string) string {
	t.Helper()
	theme := NewTheme("default", true)
	var b strings.Builder
	for i, part := range parts {
		if i%2 == 0 {
			b.WriteString(theme.Accent(part))
		} else {
			b.WriteString(theme.Muted(part))
		}
	}
	out := b.String()
	if !strings.ContainsRune(out, 0x1b) {
		t.Fatal("the fixture is not styled; the test would prove nothing")
	}
	return out
}

func TestTruncateCountsVisibleColumnsNotEscapeSequences(t *testing.T) {
	line := styled(t, "e", " explore challenges ", "t", " today")

	// It fits, so it must come back byte for byte: truncating styled text that is
	// already short would be a regression of its own.
	if got := Truncate(line, 80, "…"); got != line {
		t.Errorf("a line that fits was modified:\n got %q\nwant %q", got, line)
	}

	cut := Truncate(line, 12, "…")
	visible := visibleRunes(cut)
	if visible > 12 {
		t.Errorf("visible width = %d, want at most 12 (%q)", visible, stripANSI(cut))
	}
	if !strings.HasPrefix(stripANSI(cut), "e explore") {
		t.Errorf("the cut lost the beginning of the line: %q", stripANSI(cut))
	}
	if !strings.HasSuffix(cut, ansiReset) {
		t.Error("a cut inside styled text must close the style")
	}
}

// TestTruncateKeepsAWholeColouredFooter is the regression for the bug the missing
// interface hid: with colour enabled the footer showed two shortcuts out of six,
// because escapes were counted as columns.
func TestTruncateKeepsAWholeColouredFooter(t *testing.T) {
	theme := NewTheme("default", true)
	footer := theme.Hints(UnicodeGlyphs,
		[2]string{"t", "today"}, [2]string{"e", "explore"}, [2]string{"w", "continue"},
		[2]string{"H", "history"}, [2]string{"?", "help"}, [2]string{"q", "quit"})

	plain := stripANSI(footer)
	if got := Truncate(footer, 100, "…"); stripANSI(got) != plain {
		t.Errorf("a footer that fits in 100 columns was cut:\n got %q\nwant %q",
			stripANSI(got), plain)
	}

	narrow := stripANSI(Truncate(footer, 20, "…"))
	if visibleRunes(narrow) > 20 {
		t.Errorf("truncated footer is %d columns wide: %q", visibleRunes(narrow), narrow)
	}
	if !strings.HasSuffix(narrow, "…") {
		t.Errorf("a cut footer should end with the ellipsis: %q", narrow)
	}
}

func TestTruncatePlainTextIsUnchanged(t *testing.T) {
	if got := Truncate("build-your-own-grep", 100, "…"); got != "build-your-own-grep" {
		t.Errorf("plain text that fits was modified: %q", got)
	}
	if got := Truncate("build-your-own-grep", 9, "…"); got != "build-yo…" {
		t.Errorf("plain truncation = %q, want %q", got, "build-yo…")
	}
	if got := Truncate("anything", 0, "…"); got != "" {
		t.Errorf("width 0 should render nothing, got %q", got)
	}
	if got := Truncate("anything", 2, "…"); visibleRunes(got) > 2 {
		t.Errorf("width smaller than the ellipsis produced %q", got)
	}
}

func TestStripANSIHandlesCSNAndOSC(t *testing.T) {
	cases := map[string]string{
		"\x1b[38;5;203mred\x1b[0m":            "red",
		"\x1b[1;4mbold underline\x1b[0m":      "bold underline",
		"plain":                               "plain",
		"\x1b]8;;https://example.org\x07link": "link",
	}
	for input, want := range cases {
		if got := stripANSI(input); got != want {
			t.Errorf("stripANSI(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestWordmarkRevealsLetterByLetter(t *testing.T) {
	theme := NewTheme("default", false)

	full := theme.Welcome(UnicodeGlyphs, "pantheon", "code for the love of it.", "", -1)
	if !strings.Contains(full, "P A N T H E O N") {
		t.Fatalf("the wordmark is missing:\n%s", full)
	}
	if !strings.Contains(full, "CODE FOR THE LOVE OF IT.") {
		t.Errorf("the tagline should be set in capitals:\n%s", full)
	}

	// A partial reveal keeps the mark's shape: no collapsed spacing.
	partial := theme.Welcome(UnicodeGlyphs, "pantheon", "", "", 5)
	if !strings.Contains(partial, "P A N") {
		t.Errorf("partial reveal = %q", partial)
	}

	if WordmarkWidth("pantheon") != 15 {
		t.Errorf("wordmark width = %d, want 15", WordmarkWidth("pantheon"))
	}
}

func TestSectionAndCardFitTheirWidth(t *testing.T) {
	theme := NewTheme("default", false)

	section := theme.Section("today  2026-11-27", 50, UnicodeGlyphs)
	if got := len([]rune(section)); got != 50 {
		t.Errorf("section is %d columns, want 50", got)
	}

	card := theme.Card(UnicodeGlyphs, []string{"one", "two"})
	for _, line := range strings.Split(card, "\n") {
		if !strings.HasPrefix(line, UnicodeGlyphs.Bar+" ") {
			t.Errorf("card line lost its gutter: %q", line)
		}
	}
}

func TestTwoColumnAlignsTheRightEdge(t *testing.T) {
	theme := NewTheme("default", false)
	line := theme.TwoColumn("id", "2h", 20, UnicodeGlyphs)
	if got := len([]rune(line)); got != 20 {
		t.Errorf("two-column line is %d columns, want 20: %q", got, line)
	}
	if !strings.HasSuffix(line, "2h") {
		t.Errorf("the right column should end the line: %q", line)
	}
}

// TestBackdropFillsTheScreen is the full-screen guarantee: every line carries the
// page colour, every line is exactly the terminal width, and the frame is padded
// to the terminal height so the environment has no transparent gaps.
func TestBackdropFillsTheScreen(t *testing.T) {
	theme := NewThemeProfile("catppuccin", ProfileTrueColor)
	bg := "\x1b[48;2;30;30;46m"

	frame := theme.Accent("first") + "\n" + theme.Muted("second")
	out := theme.Backdrop(20, 5, frame)

	lines := strings.Split(out, "\n")
	if len(lines) != 5 {
		t.Fatalf("backdrop produced %d lines, want 5", len(lines))
	}
	for i, line := range lines {
		if !strings.HasPrefix(line, bg) {
			t.Errorf("line %d does not start with the page colour: %q", i, line)
		}
		if got := visibleRunes(line); got != 20 {
			t.Errorf("line %d is %d columns, want 20", i, got)
		}
		// A reset is allowed only at the end of the line, or when the fill is
		// restored immediately: anything else is a hole in the surface.
		body := strings.TrimSuffix(line, "\x1b[0m")
		for rest := body; ; {
			index := strings.Index(rest, "\x1b[0m")
			if index < 0 {
				break
			}
			rest = rest[index+len("\x1b[0m"):]
			if !strings.HasPrefix(rest, bg) {
				t.Fatalf("line %d resets the background without restoring it: %q", i, line)
			}
		}
	}
}

// TestBackdropLeavesColourlessOutputAlone: a pipe, NO_COLOR, or the
// terminal-native theme must not emit background escapes.
func TestBackdropLeavesColourlessOutputAlone(t *testing.T) {
	frame := "one\ntwo"

	for _, theme := range []Theme{
		NewThemeProfile("catppuccin", ProfileAscii),
		NewThemeProfile("terminal", ProfileTrueColor),
	} {
		if got := theme.Backdrop(40, 10, frame); got != frame {
			t.Errorf("%s painted a backdrop: %q", theme.Name, got)
		}
	}
}
