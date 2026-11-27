package tui

import (
	"fmt"
	"strings"

	"github.com/4nddrs/pantheon/internal/ui"
)

// briefLine is one line of the challenge statement after normalisation.
type briefKind int

const (
	briefBody briefKind = iota
	briefHeading
	briefBullet
	briefCode
)

type briefLine struct {
	kind briefKind
	text string
}

// normaliseBrief turns the challenge Markdown into lines the terminal can render
// without a Markdown library: headings that read as headings, bullets, code, and
// table rows as labelled pairs. Emphasis markers are stripped; the words are what
// matter, not the punctuation.
func normaliseBrief(raw string) []briefLine {
	var out []briefLine
	inFence := false

	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)

		switch {
		case strings.HasPrefix(trimmed, "```"):
			inFence = !inFence
			continue
		case inFence:
			out = append(out, briefLine{briefCode, stripInline(trimmed)})
		case trimmed == "":
			out = append(out, briefLine{briefBody, ""})
		case strings.HasPrefix(trimmed, "#"):
			title := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			out = append(out, briefLine{briefHeading, stripInline(title)})
		case strings.HasPrefix(trimmed, "|"):
			if isTableSeparator(trimmed) {
				continue
			}
			out = append(out, briefLine{briefBody, tableRow(trimmed)})
		case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "):
			out = append(out, briefLine{briefBullet, stripInline(trimmed[2:])})
		case strings.HasPrefix(trimmed, "> "):
			out = append(out, briefLine{briefBody, stripInline(trimmed[2:])})
		default:
			out = append(out, briefLine{briefBody, stripInline(trimmed)})
		}
	}
	return out
}

// stripInline removes the Markdown that only gets in the way in a terminal:
// emphasis and inline code markers.
func stripInline(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "`", "")
	return s
}

func isTableSeparator(line string) bool {
	body := strings.Trim(line, "| ")
	for _, r := range body {
		if r != '-' && r != ':' && r != '|' && r != ' ' {
			return false
		}
	}
	return body != ""
}

// tableRow renders "| -i | Ignore case |" as "-i   Ignore case".
func tableRow(line string) string {
	cells := strings.Split(strings.Trim(line, "|"), "|")
	for i, cell := range cells {
		cells[i] = stripInline(strings.TrimSpace(cell))
	}
	return strings.Join(cells, " · ")
}

// briefDocument renders the statement to styled lines, wrapped to width.
func (m *Model) briefDocument(width int) []string {
	if m.brief == nil {
		return nil
	}

	theme, g := m.theme, m.glyphs
	width = ui.Clamp(width, 20, width)

	var out []string
	for _, line := range normaliseBrief(m.brief.Instructions) {
		switch line.kind {
		case briefHeading:
			out = append(out, theme.Heading(ui.Truncate(line.text, width, g.Ellipsis)))
		case briefCode:
			out = append(out, theme.Faint("  "+ui.Truncate(line.text, width-2, g.Ellipsis)))
		case briefBullet:
			wrapped := strings.Split(ui.Wrap(line.text, width-2), "\n")
			for i, part := range wrapped {
				if i == 0 {
					out = append(out, theme.Body(g.Bullet+" "+part))
					continue
				}
				out = append(out, theme.Body("  "+part))
			}
		default:
			if strings.TrimSpace(line.text) == "" {
				out = append(out, "")
				continue
			}
			for _, part := range strings.Split(ui.Wrap(line.text, width), "\n") {
				out = append(out, theme.Body(part))
			}
		}
	}
	return out
}

// briefVisibleLines is how many statement lines the pane can show.
func (m *Model) briefVisibleLines() int {
	height := m.bodyLines() - 4 // borders, title and the scroll hint
	if height < 3 {
		height = 3
	}
	return height
}

// briefLinesCount is the scroll bound.
func (m *Model) briefLinesCount() int {
	return len(m.briefDocument(m.briefContentWidth()))
}

// briefContentWidth is the inner width of the brief pane at this terminal size.
func (m *Model) briefContentWidth() int {
	width := m.contentWidth()
	if width >= 100 {
		width = ui.Clamp(width*56/100, 50, 110)
	}
	return width - 6
}

// scrollBrief moves the statement one line, clamped to what can be read.
func (m *Model) scrollBrief(delta int) {
	total := m.briefLinesCount()
	visible := m.briefVisibleLines()
	max := total - visible
	if max < 0 {
		max = 0
	}
	m.briefOffset = ui.Clamp(m.briefOffset+delta, 0, max)
}

// briefContent renders the visible slice of the statement and its scroll position.
func (m *Model) briefContent(width int) string {
	theme := m.theme

	if m.brief == nil || m.brief.Entry.ID != m.workspace.ChallengeID {
		return theme.Loading(m.spinner.View(), "reading the statement", m.reducedMotion)
	}
	if strings.TrimSpace(m.brief.Instructions) == "" {
		return theme.Muted("This challenge ships no statement; the tests are the spec.")
	}

	all := m.briefDocument(width - 6)
	visible := m.briefVisibleLines()
	if visible > len(all) {
		visible = len(all)
	}
	offset := ui.Clamp(m.briefOffset, 0, maxInt(0, len(all)-visible))

	body := strings.Join(all[offset:offset+visible], "\n")
	if len(all) > visible {
		body += "\n" + theme.Faint(fmt.Sprintf("%d/%d · j/k scroll", offset+visible, len(all)))
	}
	return body
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
