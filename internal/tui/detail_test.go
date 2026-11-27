package tui

import (
	"strings"
	"testing"
)

// TestInstructionsPreviewStopsAtTheFirstParagraph keeps the challenge screen from
// dragging table pipes and code fences into a one-paragraph preview.
func TestInstructionsPreviewStopsAtTheFirstParagraph(t *testing.T) {
	markdown := "# Rules\n\n" +
		"`grep` tells you which lines match a pattern. Implement that one thing.\n\n" +
		"```\ngrep [-i] [-v] PATTERN [FILE...]\n```\n\n" +
		"| Flag | Meaning |\n| --- | --- |\n| `-i` | Ignore case |\n\n" +
		"## Functions\n\nTwo functions.\n"

	got := roflatten(markdown)

	if strings.Contains(got, "|") || strings.Contains(got, "```") {
		t.Errorf("the preview kept markup:\n%s", got)
	}
	if got != "`grep` tells you which lines match a pattern. Implement that one thing." {
		t.Errorf("preview = %q", got)
	}
}

func TestInstructionsPreviewSurvivesMarkdownWithoutParagraphs(t *testing.T) {
	if got := roflatten("# Only a heading\n"); got != "" {
		t.Errorf("preview = %q, want empty", got)
	}
	if got := roflatten("One line, no blank line\nsecond line"); got != "One line, no blank line second line" {
		t.Errorf("preview = %q", got)
	}
}
