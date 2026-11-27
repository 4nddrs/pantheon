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

// Badge renders a short classification, e.g. a difficulty. Metadata is uppercase
// and quiet: it labels the content without competing with it.
func (t Theme) Badge(text string) string {
	return t.BadgeMuted(text)
}

// BadgeMuted is a neutral classification: time, version, counts.
func (t Theme) BadgeMuted(text string) string {
	return t.chip(" "+strings.ToUpper(text)+" ", t.palette.Surface, t.palette.TextSecondary, false)
}

// BadgeInfo labels a language or a technical attribute.
func (t Theme) BadgeInfo(text string) string {
	return t.chip(" "+strings.ToUpper(text)+" ", t.palette.Surface, t.palette.Info, false)
}

// BadgeWarn labels difficulty, which is a caution rather than a state.
func (t Theme) BadgeWarn(text string) string {
	return t.chip(" "+strings.ToUpper(text)+" ", t.palette.Surface, t.palette.Warning, false)
}

// BadgeSuccess marks a completed result.
func (t Theme) BadgeSuccess(text string) string {
	return t.chip(" "+strings.ToUpper(text)+" ", t.palette.Surface, t.palette.Success, false)
}

// BadgeError marks a failure.
func (t Theme) BadgeError(text string) string {
	return t.chip(" "+strings.ToUpper(text)+" ", t.palette.Surface, t.palette.Error, false)
}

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
	label = strings.ToUpper(label)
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

// PanelTone selects a panel's border strength.
type PanelTone int

const (
	// PanelDefault is a resting container.
	PanelDefault PanelTone = iota
	// PanelFocused is the region that currently has the user's attention.
	PanelFocused
	// PanelSubtle is a low-emphasis grouping.
	PanelSubtle
)

// Panel draws a bordered region with an optional title set into the top border.
// It is the only box in the interface, and the reason screens no longer draw
// their own rules: structure comes from one component, so it cannot drift.
func (t Theme) Panel(g Glyphs, title, content string, width int, tone PanelTone) string {
	// Only a single trailing newline is an artefact; any further blank lines are
	// padding a pane was sized with, and must survive.
	lines := strings.Split(content, "\n")
	if len(lines) > 1 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if strings.TrimSpace(content) == "" {
		lines = []string{""}
	}
	return t.panelLines(g, title, lines, width, tone)
}

// panelLines draws a panel around lines that are already padded to their height.
func (t Theme) panelLines(g Glyphs, title string, lines []string, width int, tone PanelTone) string {
	if width < 6 {
		return strings.Join(lines, "\n")
	}

	borderColor := t.palette.Border
	titleColor := t.palette.TextSecondary
	switch tone {
	case PanelFocused:
		borderColor, titleColor = t.palette.BorderFocused, t.palette.Lavender
	case PanelSubtle:
		borderColor = t.palette.BorderSubtle
	}

	border := func(s string) string { return t.styled(s, borderColor) }
	bs := g.Border
	inner := width - 2
	contentWidth := width - 6

	var b strings.Builder

	// Top border, with the title set into it: ╭─ TITLE ──────╮
	if title != "" {
		label := " " + strings.ToUpper(title) + " "
		if visibleRunes(label) > inner-2 {
			label = " " + strings.ToUpper(Truncate(title, inner-4, g.Ellipsis)) + " "
		}
		fill := inner - 1 - visibleRunes(label)
		if fill < 0 {
			fill = 0
		}
		b.WriteString(border(bs.TopLeft + bs.Horizontal))
		b.WriteString(t.styled(label, titleColor))
		b.WriteString(border(strings.Repeat(bs.Horizontal, fill)+bs.TopRight) + "\n")
	} else {
		b.WriteString(border(bs.TopLeft+strings.Repeat(bs.Horizontal, inner)+bs.TopRight) + "\n")
	}

	for _, line := range lines {
		b.WriteString(border(bs.Vertical))
		b.WriteString("  " + padVisible(line, contentWidth) + "  ")
		b.WriteString(border(bs.Vertical) + "\n")
	}

	b.WriteString(border(bs.BottomLeft + strings.Repeat(bs.Horizontal, inner) + bs.BottomRight))
	return b.String()
}

// Tab is one entry in the navigation bar.
type Tab struct {
	Label   string
	Enabled bool
}

// TabBar renders the primary navigation. The active tab is filled and takes the
// interaction colour; inactive tabs are quiet; a disabled tab says so by fading,
// never by disappearing.
func (t Theme) TabBar(tabs []Tab, active int) string {
	parts := make([]string, 0, len(tabs))
	for i, tab := range tabs {
		label := " " + strings.ToUpper(tab.Label) + " "
		switch {
		case !tab.Enabled:
			parts = append(parts, t.Disabled(label))
		case i == active:
			parts = append(parts, t.chip(label, t.palette.SurfaceElevated, t.palette.Secondary, true))
		default:
			parts = append(parts, t.Muted(label))
		}
	}
	return strings.Join(parts, " ")
}

// StatusTone selects a status-bar segment's colours.
type StatusTone int

const (
	StatusMode StatusTone = iota
	StatusSection
	StatusInfo
	StatusSuccess
	StatusError
)

// StatusSegment is one piece of the status bar.
type StatusSegment struct {
	Text string
	Tone StatusTone
}

// StatusBar renders the bottom bar: context on the left, shortcuts on the right,
// and a filled surface between them. Segments that do not fit are dropped from the
// right rather than clipped mid-word.
func (t Theme) StatusBar(width int, left, right []StatusSegment) string {
	if width <= 0 {
		return ""
	}

	type piece struct {
		text string
		size int
	}

	render := func(seg StatusSegment) piece {
		text := " " + strings.ToUpper(seg.Text) + " "
		size := len([]rune(text))

		switch seg.Tone {
		case StatusMode:
			return piece{t.chip(text, t.palette.Primary, t.palette.Background, true), size}
		case StatusSection:
			return piece{t.chip(text, t.palette.SurfaceElevated, t.palette.TextPrimary, true), size}
		case StatusSuccess:
			return piece{t.chip(text, t.palette.Surface, t.palette.Success, false), size}
		case StatusError:
			return piece{t.chip(text, t.palette.Surface, t.palette.Error, false), size}
		default:
			return piece{t.chip(text, t.palette.Surface, t.palette.TextSecondary, false), size}
		}
	}

	leftPieces := make([]piece, 0, len(left))
	used := 0
	for _, seg := range left {
		p := render(seg)
		leftPieces = append(leftPieces, p)
		used += p.size
	}

	rightPieces := make([]piece, 0, len(right))
	for _, seg := range right {
		p := render(seg)
		rightPieces = append(rightPieces, p)
		used += p.size
	}
	for len(rightPieces) > 0 && used >= width {
		used -= rightPieces[len(rightPieces)-1].size
		rightPieces = rightPieces[:len(rightPieces)-1]
	}

	var b strings.Builder
	for _, p := range leftPieces {
		b.WriteString(p.text)
	}
	if gap := width - used; gap > 0 {
		b.WriteString(t.chip(strings.Repeat(" ", gap), t.palette.Surface, t.palette.TextSecondary, false))
	}
	for _, p := range rightPieces {
		b.WriteString(p.text)
	}
	return b.String()
}

// Welcome is the landing banner: the mark, the wordmark, the promise, and one quiet
// line of orientation. It is three lines on purpose; a splash belongs on the home
// screen, not on every screen.
//
// columns reveals the wordmark letter by letter; pass -1 for the whole mark. The
// symbol and the tagline are never withheld, because the entrance must not delay
// information.
func (t Theme) Welcome(g Glyphs, title, tagline, subtitle string, columns int) string {
	wordmark := Wordmark(title)
	letters := []rune(wordmark)
	if columns >= 0 && columns < len(letters) {
		letters = letters[:columns]
	}
	// The spaces between letters belong to the mark, so a partial reveal keeps its
	// shape instead of collapsing.
	spaced := string(letters) + strings.Repeat(" ", len([]rune(wordmark))-len(letters))

	lines := []string{
		t.Secondary(g.Logo) + "  " + t.Strong(spaced),
	}
	if strings.TrimSpace(tagline) != "" {
		lines = append(lines, t.Faint(strings.ToUpper(tagline)))
	}
	if strings.TrimSpace(subtitle) != "" {
		lines = append(lines, t.Muted(subtitle))
	}
	return strings.Join(lines, "\n")
}

// Progress is the bar alone: the completed run in the success colour and the
// remaining run faint, so the shape reads at 0% as clearly as at 100%. The caller
// owns the count and its colour, because only it knows the verdict.
func (t Theme) Progress(g Glyphs, done, total, width int) string {
	if total <= 0 || width <= 0 {
		return ""
	}
	if done > total {
		done = total
	}
	if done < 0 {
		done = 0
	}

	filled := done * width / total
	bar := t.Success(strings.Repeat(g.ProgressFilled, filled)) +
		t.Faint(strings.Repeat(g.ProgressEmpty, width-filled))
	// Rails make the track visible at 0%: without them an empty bar is a flat grey
	// line that reads as decoration rather than as progress.
	rail := t.Faint(g.Border.Vertical)
	return rail + bar + rail
}

// chip renders text on a filled background. Nested styling is not allowed here:
// a reset inside would clear the fill, which is exactly the artefact this
// component exists to avoid.
func (t Theme) chip(text, background, foreground string, bold bool) string {
	if t.renderer == nil {
		return text
	}
	style := t.renderer.NewStyle()
	if t.Native || background == "" {
		// The terminal-native theme has no surface colours of its own; reverse video
		// is the honest way to highlight without inventing one.
		if bold {
			style = style.Reverse(true).Bold(true)
		}
		if foreground != "" && !bold {
			style = style.Foreground(lipgloss.Color(foreground))
		}
		return style.Render(text)
	}
	style = style.Background(lipgloss.Color(background))
	if foreground != "" {
		style = style.Foreground(lipgloss.Color(foreground))
	}
	if bold {
		style = style.Bold(true)
	}
	if !t.Color {
		return text
	}
	return style.Render(text)
}

// padVisible pads s to width visible columns, truncating when it is wider.
func padVisible(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = Truncate(s, width, "")
	if pad := width - visibleRunes(s); pad > 0 {
		return s + strings.Repeat(" ", pad)
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := make([]byte, 0, 4)
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// Key renders a keycap: one key with a small surface behind it. It is how every
// action in the interface is drawn, so a shortcut reads as something you press
// rather than a letter that happens to be coloured.
func (t Theme) Key(key string) string {
	return t.chip(" "+key+" ", t.palette.SurfaceElevated, t.palette.Secondary, true)
}

// Action is a keycap and its label: the smallest unit of interaction.
func (t Theme) Action(key, label string) string {
	return t.Key(key) + " " + t.Muted(label)
}

// CanFill reports whether surfaces can be painted. A terminal without colour, and
// the terminal-native theme, get structure instead of fills.
func (t Theme) CanFill() bool {
	return t.Color && !t.Native && t.palette.SurfaceElevated != ""
}

// FillRow pads s to width and paints the elevated surface behind it, restoring the
// fill after every nested reset so inner colour survives. It is what makes a
// selected list row read as a row rather than as a line with a marker.
func (t Theme) FillRow(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if !t.CanFill() {
		return padVisible(s, width)
	}

	background := t.sequenceFor(t.palette.SurfaceElevated)
	if background == "" {
		return padVisible(s, width)
	}

	s = padVisible(Truncate(s, width, ""), width)
	s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+background)
	return background + s + "\x1b[0m"
}

// VisibleWidth is the number of columns a rendered string occupies, ignoring
// escape sequences. Callers that pad styled text need this instead of len().
func VisibleWidth(s string) int { return visibleRunes(s) }

// PanelSize is Panel with a fixed height: the content is padded so the box fills
// the space the layout gave it. A pane that stops at its last line leaves the
// screen half empty, which is exactly what a full-screen layout must not do.
func (t Theme) PanelSize(g Glyphs, title, content string, width, height int, tone PanelTone) string {
	if height <= 2 {
		return t.Panel(g, title, content, width, tone)
	}

	lines := strings.Split(content, "\n")
	if strings.TrimSpace(content) == "" {
		lines = nil
	}
	for len(lines) < height-2 {
		lines = append(lines, "")
	}
	if len(lines) > height-2 {
		lines = lines[:height-2]
	}
	return t.panelLines(g, title, lines, width, tone)
}

// JoinColumns places two blocks side by side, padding the left one to its width.
// It is how a list and a preview share the screen: the panes keep their own
// borders, and each line is measured in visible columns, not bytes.
func JoinColumns(left string, leftWidth, gap int, right string) string {
	leftLines := strings.Split(left, "\n")
	rightLines := strings.Split(right, "\n")

	height := len(leftLines)
	if len(rightLines) > height {
		height = len(rightLines)
	}

	rows := make([]string, 0, height)
	for i := 0; i < height; i++ {
		var row strings.Builder
		if i < len(leftLines) {
			row.WriteString(padVisible(leftLines[i], leftWidth))
		} else {
			row.WriteString(strings.Repeat(" ", leftWidth))
		}
		if gap > 0 {
			row.WriteString(strings.Repeat(" ", gap))
		}
		if i < len(rightLines) {
			row.WriteString(rightLines[i])
		}
		rows = append(rows, row.String())
	}
	return strings.Join(rows, "\n")
}

// Frame is the page: a rounded border with a title in the top edge and controls
// written into the bottom one. It wraps the whole interface, so the terminal's
// remaining space reads as margin around a window instead of emptiness inside it.
func (t Theme) Frame(g Glyphs, title, footer string, lines []string, width int, tone PanelTone) string {
	if width < 8 {
		return strings.Join(lines, "\n")
	}

	borderColor := t.palette.Border
	titleColor := t.palette.Lavender
	if tone == PanelSubtle {
		borderColor = t.palette.BorderSubtle
	}
	border := func(s string) string { return t.styled(s, borderColor) }

	bs := g.Border
	inner := width - 2

	var b strings.Builder

	b.WriteString(border(bs.TopLeft + bs.Horizontal))
	if title != "" {
		label := " " + title + " "
		fill := inner - 1 - visibleRunes(label)
		if fill < 0 {
			label = " " + Truncate(title, inner-3, g.Ellipsis) + " "
			fill = inner - 1 - visibleRunes(label)
			if fill < 0 {
				fill = 0
			}
		}
		b.WriteString(t.styled(label, titleColor))
		b.WriteString(border(strings.Repeat(bs.Horizontal, fill)))
	}
	b.WriteString(border(bs.TopRight) + "\n")

	for _, line := range lines {
		b.WriteString(border(bs.Vertical))
		b.WriteString(padVisible(line, inner))
		b.WriteString(border(bs.Vertical) + "\n")
	}

	b.WriteString(border(bs.BottomLeft + bs.Horizontal))
	if footer != "" {
		label := " " + footer + " "
		fill := inner - 1 - visibleRunes(label)
		if fill < 0 {
			label = ""
			fill = inner
		}
		b.WriteString(t.styled(label, t.palette.TextMuted))
		b.WriteString(border(strings.Repeat(bs.Horizontal, fill)))
	} else {
		b.WriteString(border(strings.Repeat(bs.Horizontal, inner)))
	}
	b.WriteString(border(bs.BottomRight))
	return b.String()
}
