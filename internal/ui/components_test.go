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
