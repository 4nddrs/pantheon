package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/ui"
)

// updateConsent handles the one decision the overlay exists for (ADR-014).
func (m *Model) updateConsent(msg tea.KeyMsg) tea.Cmd {
	switch {
	case matches(msg, m.keys.Accept):
		required := m.consent
		if required == nil {
			return nil
		}
		m.consent = nil
		m.loading = true
		m.err = nil
		return tea.Batch(
			grantConsent(m.svc, required.Challenge, required.Version),
			m.spinner.Tick,
		)

	case matches(msg, m.keys.Decline):
		m.consent = nil
		m.status = "cancelled: nothing was run"
		m.statusAt = time.Now()
	}

	return nil
}

// viewConsent is the prompt itself. It says who wrote the code, what will happen,
// and what Pantheon does not protect — in that order, before the question.
func (m *Model) viewConsent() string {
	theme, g, width := m.theme, m.glyphs, m.contentWidth()
	required := m.consent

	const labelWidth = 11
	// The panel spends four columns on borders and padding.
	valueWidth := ui.Clamp(width-labelWidth-8, 12, width)

	authors := strings.Join(required.Authors, ", ")
	if authors == "" {
		authors = "unknown"
	}

	var b strings.Builder

	row := func(label, value string) {
		b.WriteString(theme.Field(g, label, ui.Truncate(value, valueWidth, g.Ellipsis), labelWidth) + "\n")
	}

	row("challenge", required.Challenge)
	row("version", required.Version+"  "+required.Language)
	row("author", authors)
	row("code", "the starter and the test suite will be built and run")

	// The risk paragraph is the part that must not be skimped: wrap it in a
	// hanging indent rather than truncating it to one line.
	risk := ui.Wrap("This runs as you, on this machine: it can read your files, "+
		"use your network, and write where you can write. Pantheon limits time and "+
		"output. It is not a sandbox.", valueWidth)
	for i, line := range strings.Split(risk, "\n") {
		if i == 0 {
			b.WriteString(theme.Field(g, "risk", theme.Body(line), labelWidth) + "\n")
			continue
		}
		b.WriteString("  " + strings.Repeat(" ", labelWidth) + "  " + theme.Body(line) + "\n")
	}

	row("docs", "docs/SECURITY.md")

	b.WriteString("\n")
	b.WriteString(theme.Secondary("y") + " " + theme.Muted("run it") +
		theme.Faint("  "+g.Dot+"  ") + theme.Secondary("n") + " " + theme.Muted("cancel"))

	return theme.Panel(g, "before this runs", strings.TrimRight(b.String(), "\n"),
		width, ui.PanelFocused)
}
