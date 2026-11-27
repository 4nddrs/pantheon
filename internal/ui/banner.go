package ui

import "strings"

// The wordmark exists in three sizes, chosen by the width the terminal can hold.
// It is art, not a font: the wide form uses the box-drawing alphabet that every
// terminal with UTF-8 can draw, the compact form uses half blocks, and the ASCII
// form is deliberately plain so a terminal without UTF-8 gets the same shape
// instead of replacement characters.

var shadowFont = map[rune][]string{
	'P': {"██████╗ ", "██╔══██╗", "██████╔╝", "██╔═══╝ ", "██║     ", "╚═╝     "},
	'A': {" █████╗ ", "██╔══██╗", "███████║", "██╔══██║", "██║  ██║", "╚═╝  ╚═╝"},
	'N': {"███╗   ██╗", "████╗  ██║", "██╔██╗ ██║", "██║╚██╗██║", "██║ ╚████║", "╚═╝  ╚═══╝"},
	'T': {"████████╗", "╚══██╔══╝", "   ██║   ", "   ██║   ", "   ██║   ", "   ╚═╝   "},
	'H': {"██╗  ██╗", "██║  ██║", "███████║", "██╔══██║", "██║  ██║", "╚═╝  ╚═╝"},
	'E': {"███████╗", "██╔════╝", "█████╗  ", "██╔══╝  ", "███████╗", "╚══════╝"},
	'O': {" ██████╗ ", "██╔═══██╗", "██║   ██║", "██║   ██║", "╚██████╔╝", " ╚═════╝ "},
}

var halfBlockFont = map[rune][]string{
	'P': {"█▀▀▄", "█▀▀ ", "▀   "},
	'A': {"▄▀▀▄", "█▀▀█", "▀  ▀"},
	'N': {"█▄ █", "█ ▀█", "▀  ▀"},
	'T': {"▀█▀ ", " █  ", " ▀  "},
	'H': {"█ █ ", "█▀█ ", "▀ ▀ "},
	'E': {"█▀▀ ", "█▀▀ ", "▀▀▀ "},
	'O': {"▄▀▄ ", "█ █ ", " ▀  "},
}

var asciiFont = map[rune][]string{
	'P': {"### ", "#  #", "### ", "#   ", "#   "},
	'A': {" ## ", "#  #", "####", "#  #", "#  #"},
	'N': {"#  #", "## #", "# ##", "#  #", "#  #"},
	'T': {"####", " #  ", " #  ", " #  ", " #  "},
	'H': {"#  #", "#  #", "####", "#  #", "#  #"},
	'E': {"####", "#   ", "### ", "#   ", "####"},
	'O': {" ## ", "#  #", "#  #", "#  #", " ## "},
}

var (
	wideWordmark    = assemble("PANTHEON", shadowFont, 0)
	compactWordmark = assemble("PANTHEON", halfBlockFont, 1)
	asciiWordmark   = assemble("PANTHEON", asciiFont, 1)
)

// assemble sets text in a banner font, one row per line. Every row is the same
// width, because a banner with ragged edges is a banner that looks broken.
func assemble(text string, font map[rune][]string, gap int) []string {
	runes := []rune(text)
	height := 0
	widths := make([]int, len(runes))

	for i, r := range runes {
		glyph, ok := font[r]
		if !ok {
			return nil
		}
		if len(glyph) > height {
			height = len(glyph)
		}
		for _, line := range glyph {
			if n := len([]rune(line)); n > widths[i] {
				widths[i] = n
			}
		}
	}

	rows := make([]string, height)
	var b strings.Builder
	for row := 0; row < height; row++ {
		b.Reset()
		for i, r := range runes {
			glyph := font[r]
			line := ""
			if row < len(glyph) {
				line = glyph[row]
			}
			b.WriteString(line)
			b.WriteString(strings.Repeat(" ", widths[i]-len([]rune(line))))
			if i < len(runes)-1 {
				b.WriteString(strings.Repeat(" ", gap))
			}
		}
		rows[row] = strings.TrimRight(b.String(), " ")
	}
	return rows
}

// BannerArt returns the largest wordmark that fits in width columns, or nil when
// the terminal gets the typeset fallback instead. unicode selects the box-drawing
// art; a terminal without UTF-8 gets the plain one, at the same size.
func BannerArt(width int, unicode bool) []string {
	if unicode {
		switch {
		case width >= bannerWidth(wideWordmark):
			return wideWordmark
		case width >= bannerWidth(compactWordmark):
			return compactWordmark
		}
		return nil
	}
	if width >= bannerWidth(asciiWordmark) {
		return asciiWordmark
	}
	return nil
}

// BannerWidth is the visible width of a set of art rows.
func bannerWidth(rows []string) int {
	width := 0
	for _, row := range rows {
		if n := len([]rune(row)); n > width {
			width = n
		}
	}
	return width
}

// ArtWidth is the width of an art set, exported for the reveal animation.
func ArtWidth(rows []string) int { return bannerWidth(rows) }

// Banner renders the art with light falling through the identity: lavender at the
// top, mauve through the middle, pink at the base. columns reveals only that many
// columns; pass -1 for the whole mark.
//
// One style per row, not per glyph: a foreground colour on spaces is invisible, and
// a few hundred escapes per frame is a banner that stutters over SSH.
func (t Theme) Banner(rows []string, columns int) string {
	if len(rows) == 0 {
		return ""
	}

	total := bannerWidth(rows)
	if columns >= 0 && columns < total {
		total = columns
	}
	if total <= 0 {
		return ""
	}

	stops := [3]string{t.palette.Lavender, t.palette.Primary, t.palette.Secondary}
	styled := make([]string, 0, len(rows))

	for i, row := range rows {
		runes := []rune(row)
		if len(runes) > total {
			runes = runes[:total]
		}

		band := 0
		if len(rows) > 1 {
			band = i * len(stops) / len(rows)
			if band >= len(stops) {
				band = len(stops) - 1
			}
		}

		line := t.styled(string(runes), stops[band])
		if pad := total - len(runes); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		styled = append(styled, line)
	}
	return strings.Join(styled, "\n")
}

// CompactArt is the small wordmark: half blocks, or the plain alphabet when the
// terminal has no UTF-8. Callers use it when height, not width, is the constraint.
func CompactArt(unicode bool) []string {
	if unicode {
		return compactWordmark
	}
	return asciiWordmark
}
