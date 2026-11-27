package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/ui"
)

func (m *Model) updateDetail(msg tea.KeyMsg) tea.Cmd {
	if m.detail == nil {
		return nil
	}
	entry := m.detail.Entry

	switch {
	case matches(msg, m.keys.Language):
		if len(entry.Languages) > 0 {
			m.languageIndex = (m.languageIndex + 1) % len(entry.Languages)
		}

	case matches(msg, m.keys.Start):
		m.loading = true
		m.err = nil
		return tea.Batch(startChallenge(m.svc, entry.ID, m.selectedLanguage()), m.spinner.Tick)

	case matches(msg, m.keys.Edit):
		if m.detail.WorkspacePath == "" {
			m.err = fmt.Errorf("no workspace yet — press s to create one")
			return nil
		}
		return editorCommand(m, m.detail.WorkspacePath)

	case matches(msg, m.keys.Test):
		if m.detail.WorkspacePath == "" {
			m.err = fmt.Errorf("no workspace yet — press s to create one")
			return nil
		}
		return m.startTests(m.detail.WorkspacePath)
	}
	return nil
}

func (m *Model) selectedLanguage() string {
	if m.detail == nil || len(m.detail.Entry.Languages) == 0 {
		return ""
	}
	return m.detail.Entry.Languages[m.languageIndex]
}

func (m *Model) viewDetail() string {
	if m.detail == nil {
		return m.margin() + m.theme.Loading(m.spinner.View(), "loading challenge", m.reducedMotion)
	}

	theme, g, width := m.theme, m.glyphs, m.contentWidth()
	entry := m.detail.Entry

	var blocks []string

	title := entry.Title
	if entry.Subtitle != "" {
		title += "  " + theme.Muted(entry.Subtitle)
	}
	blocks = append(blocks, theme.Title(ui.Truncate(title, width, g.Ellipsis)))

	meta := []string{
		theme.Badge(entry.Category),
		theme.Badge(entry.Difficulty),
		entry.DisplayTime(),
	}
	if m.detail.Installed {
		meta = append(meta, theme.Success("installed"))
	} else {
		meta = append(meta, theme.Muted("not downloaded"))
	}
	// Chips already carry their own padding; the separator stays tight so the row
	// reads as pills, not as a ladder.
	blocks = append(blocks, strings.Join(meta, theme.Faint(" "+g.Dot+" ")))

	// Authors are part of the contract, not decoration: this screen is where the
	// user decides to run someone else's code (ADR-014). Before the package is
	// downloaded the manifest has not been read, so there is nothing honest to
	// show yet.
	if m.detail.Installed {
		authors := "unknown"
		if len(m.detail.Authors) > 0 {
			authors = strings.Join(m.detail.Authors, ", ")
		}
		blocks = append(blocks, theme.Field(g, "author",
			ui.Truncate(authors, width-14, g.Ellipsis), 10))
	}

	blocks = append(blocks, m.languageLine(width))

	if entry.Description != "" {
		blocks = append(blocks, theme.Body(ui.Wrap(entry.Description, width)))
	}

	if m.detail.Installed && m.detail.Instructions != "" {
		preview := ui.Truncate(roflatten(m.detail.Instructions), m.bodyHeight()*width/2, g.Ellipsis)
		blocks = append(blocks,
			theme.Section("instructions", width, g)+"\n"+
				theme.Muted(ui.Wrap(preview, width)))
	} else if !m.detail.Installed {
		blocks = append(blocks, theme.Muted(
			"Instructions appear once the package is downloaded (press s)."))
	}

	blocks = append(blocks, m.detailActions())
	return ui.JoinVertical(blocks...)
}

func (m *Model) languageLine(width int) string {
	theme := m.theme
	entry := m.detail.Entry
	if len(entry.Languages) == 0 {
		return theme.Muted("no languages declared")
	}

	parts := make([]string, 0, len(entry.Languages))
	for i, lang := range entry.Languages {
		if i == m.languageIndex {
			parts = append(parts, theme.Accent("["+lang+"]"))
		} else {
			parts = append(parts, theme.Faint(lang))
		}
	}
	return theme.Muted("language  ") + strings.Join(parts, " ")
}

func (m *Model) detailActions() string {
	theme := m.theme
	var rows [][2]string

	if m.detail.WorkspacePath == "" {
		rows = append(rows, [2]string{"s", "create a workspace in " + m.selectedLanguage()})
	} else {
		rows = append(rows, [2]string{"t", "run the tests"})
		rows = append(rows, [2]string{"e", "open your editor"})
	}

	var b strings.Builder
	for _, row := range rows {
		b.WriteString(theme.Action(row[0], row[1]) + "\n")
	}
	if m.detail.WorkspacePath != "" {
		b.WriteString("\n" + theme.Faint(m.detail.WorkspacePath))
	}
	return strings.TrimRight(b.String(), "\n")
}

// roflatten collapses a Markdown body to its first prose paragraph. Full rendering
// with Glamour belongs on a dedicated reading surface, not a preview — and a
// preview that drags in table pipes and code fences reads worse than no preview.
func roflatten(markdown string) string {
	var out []string
	inFence := false

	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)

		switch {
		case strings.HasPrefix(trimmed, "```"):
			inFence = !inFence
			continue
		case inFence:
			continue
		case trimmed == "":
			// A blank line ends the first paragraph; keep collecting only until
			// the preview has something to show.
			if len(out) > 0 {
				return strings.Join(out, " ")
			}
			continue
		case strings.HasPrefix(trimmed, "#"),
			strings.HasPrefix(trimmed, "|"),
			strings.HasPrefix(trimmed, "---"):
			if len(out) > 0 {
				return strings.Join(out, " ")
			}
			continue
		}

		out = append(out, trimmed)
	}
	return strings.Join(out, " ")
}
