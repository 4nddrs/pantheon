package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

// Rule draws a horizontal line of exactly width columns. It is the only
// separator Pantheon uses: no boxes, no double borders, no rounded corners.
func (t Theme) Rule(width int, g Glyphs) string {
	if width <= 0 {
		return ""
	}
	return t.Faint(strings.Repeat(g.Rule, width))
}

// Field renders a label/value pair on one line with a fixed label column, which
// is what gives detail screens their calm alignment.
func (t Theme) Field(g Glyphs, label, value string, labelWidth int) string {
	padded := label
	if pad := labelWidth - len(label); pad > 0 {
		padded += strings.Repeat(" ", pad)
	}
	return "  " + t.Muted(padded) + "  " + value
}

// Cursor renders a list row, marking the focused one with an accent chevron
// rather than a background, so the terminal's own selection colour is untouched.
func (t Theme) Cursor(focused bool, g Glyphs, text string) string {
	if focused {
		return "  " + t.Accent(g.Chevron) + " " + t.Selected(text)
	}
	return "    " + text
}

// Hint renders one keyboard shortcut: key in accent, description faint. The
// footer must be readable without competing with the content above it.
func (t Theme) Hint(key, description string) string {
	return t.Accent(key) + " " + t.Faint(description)
}

// Hints joins shortcuts with the theme's dot separator.
func (t Theme) Hints(g Glyphs, pairs ...[2]string) string {
	parts := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		parts = append(parts, t.Hint(pair[0], pair[1]))
	}
	return strings.Join(parts, t.Faint("  "+g.Dot+"  "))
}

// Badge renders a short classification, e.g. a difficulty. It is text plus
// colour, never a filled block: a filled block competes with the content.
func (t Theme) Badge(text string) string { return t.Muted(text) }

// SuccessLine is a confirmation, used sparingly.
func (t Theme) SuccessLine(g Glyphs, text string) string {
	return t.Success(g.Check) + " " + text
}

// FailureLine is a failure headline.
func (t Theme) FailureLine(g Glyphs, text string) string {
	return t.Failure(g.Cross) + " " + text
}

// Empty renders an empty state: what is missing, and the one action that fixes it.
func (t Theme) Empty(g Glyphs, title, hint string) string {
	var b strings.Builder
	b.WriteString(t.Muted(g.Dot) + " " + t.Body(title) + "\n")
	if hint != "" {
		b.WriteString("\n  " + t.Muted(hint) + "\n")
	}
	return b.String()
}

// Loading renders progress. With ReduceMotion the spinner is replaced by a static
// marker, because motion is never load-bearing.
func (t Theme) Loading(frame, label string, reduced bool) string {
	marker := frame
	if reduced || frame == "" {
		marker = "·"
	}
	return t.Accent(marker) + " " + t.Muted(label)
}

// Danger renders a blocking error with a hint line.
func (t Theme) Danger(g Glyphs, title, hint string) string {
	var b strings.Builder
	b.WriteString(t.Failure(g.Cross) + " " + t.Failure(title) + "\n")
	if hint != "" {
		b.WriteString("\n  " + t.Muted(hint) + "\n")
	}
	return b.String()
}

// Truncate shortens text to width visible columns, appending the ellipsis when it
// cuts.
//
// Width is measured in visible runes: escape sequences are copied through but do
// not consume columns. Counting raw runes silently ate styled text instead — with
// colour enabled the footer showed two shortcuts out of six — and the bug stayed
// invisible for as long as the interface could not open at all.
func Truncate(s string, width int, ellipsis string) string {
	if width <= 0 {
		return ""
	}
	if visibleRunes(s) <= width {
		return s
	}

	limit := width - visibleRunes(ellipsis)
	if limit < 0 {
		limit = width
		ellipsis = ""
	}

	var b strings.Builder
	visible := 0
	for i := 0; i < len(s) && visible < limit; {
		if s[i] == 0x1b {
			end := ansiSequenceEnd(s, i)
			b.WriteString(s[i:end])
			i = end
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		b.WriteRune(r)
		visible++
		i += size
	}

	b.WriteString(ellipsis)
	if strings.ContainsRune(s, 0x1b) {
		// The cut may land inside a styled run; close it so colour cannot bleed
		// into the rest of the frame.
		b.WriteString(ansiReset)
	}
	return b.String()
}

const ansiReset = "\x1b[0m"

// visibleRunes counts the runes a reader would see, ignoring escape sequences.
func visibleRunes(s string) int {
	count := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = ansiSequenceEnd(s, i)
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		count++
		i += size
	}
	return count
}

// ansiSequenceEnd returns the index just past the escape sequence that starts at
// i. It understands the CSI sequences lipgloss emits and OSC sequences used for
// hyperlinks, and falls back to consuming ESC plus one byte so a malformed
// sequence cannot swallow the rest of the line.
func ansiSequenceEnd(s string, i int) int {
	if i >= len(s) || s[i] != 0x1b {
		return i
	}
	j := i + 1
	if j >= len(s) {
		return j
	}

	switch s[j] {
	case '[':
		j++
		for j < len(s) {
			c := s[j]
			j++
			if c >= 0x40 && c <= 0x7e {
				break
			}
		}
		return j
	case ']':
		j++
		for j < len(s) {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
			j++
		}
		return j
	default:
		return j + 1
	}
}

// PadRight pads s with spaces to width columns. ANSI-styled strings must be
// measured before styling; callers pass the plain width.
func PadRight(s string, width int) string {
	if width <= 0 {
		return s
	}
	if pad := width - len([]rune(s)); pad > 0 {
		return s + strings.Repeat(" ", pad)
	}
	return s
}

// Wrap wraps plain text to width columns, preserving existing line breaks.
// It is deliberately simple: Pantheon renders Markdown with Glamour and reserves
// this for descriptions, where a paragraph is not a document.
func Wrap(s string, width int) string {
	if width <= 0 {
		return s
	}
	var out []string
	for _, paragraph := range strings.Split(s, "\n") {
		if strings.TrimSpace(paragraph) == "" {
			out = append(out, "")
			continue
		}
		words := strings.Fields(paragraph)
		line := ""
		for _, word := range words {
			switch {
			case line == "":
				line = word
			case len([]rune(line))+1+len([]rune(word)) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// WrapPlain wraps text that may already contain escape sequences, measuring by
// rune count. It exists because the help overlay styles each shortcut before it
// wraps, and Wrap cannot measure styled text.
func WrapPlain(s string, width int) string {
	if width <= 0 {
		return s
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return s
	}

	var lines []string
	line := ""
	for _, word := range words {
		// Strip escapes when measuring, so a styled word is not over-counted.
		plain := stripANSI(word)
		plainLine := stripANSI(line)

		switch {
		case plainLine == "":
			line = word
		case len([]rune(plainLine))+1+len([]rune(plain)) <= width:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// stripANSI removes escape sequences for measurement.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = ansiSequenceEnd(s, i)
			continue
		}
		j := i
		for j < len(s) && s[j] != 0x1b {
			j++
		}
		b.WriteString(s[i:j])
		i = j
	}
	return b.String()
}

// Clamp keeps n inside [low, high].
func Clamp(n, low, high int) int {
	if n < low {
		return low
	}
	if n > high {
		return high
	}
	return n
}

// JoinVertical stacks blocks with a single blank line between them.
func JoinVertical(blocks ...string) string {
	clean := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if strings.TrimSpace(block) != "" {
			clean = append(clean, block)
		}
	}
	return strings.Join(clean, "\n\n")
}

var _ = lipgloss.NewStyle

// Section is a label followed by a hairline to the full width. It replaces the
// full-width rule that used to sit under every heading: the label carries the
// structure, the line only closes it.
func (t Theme) Section(label string, width int, g Glyphs) string {
	if label == "" {
		return ""
	}
	labelWidth := len([]rune(label))
	fill := width - labelWidth - 2
	if fill < 2 {
		return t.Heading(label)
	}
	return t.Heading(label) + "  " + t.Faint(strings.Repeat(g.Rule, fill))
}

// Card renders a block with a one-column gutter down its left edge. It is the
// interface's only container: no borders, no fills, no boxes.
func (t Theme) Card(g Glyphs, lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	bar := t.Faint(g.Bar)
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = bar + " " + line
	}
	return strings.Join(out, "\n")
}

// TwoColumn puts left and right on one line, right-aligned to width. Both strings
// must be plain; styling happens after the arithmetic, because a styled string
// cannot be measured by its length.
func (t Theme) TwoColumn(left, right string, width int, g Glyphs) string {
	gap := width - len([]rune(left)) - len([]rune(right))
	if gap < 1 {
		return left + " " + right
	}
	return left + strings.Repeat(" ", gap) + right
}
