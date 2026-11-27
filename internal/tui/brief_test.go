package tui

import (
	"strings"
	"testing"
)

// TestNormaliseBriefReadsLikeProse: headings, bullets, tables and code fences are
// normalised so the terminal shows a statement, not Markdown punctuation.
func TestNormaliseBriefReadsLikeProse(t *testing.T) {
	raw := "# Build your own grep\n\n" +
		"`grep` tells you which lines match.\n\n" +
		"- one\n- two\n\n" +
		"| Flag | Meaning |\n| --- | --- |\n| -i | Ignore case |\n\n" +
		"```\ngrep -i PATTERN\n```\n"

	lines := normaliseBrief(raw)

	var kinds []briefKind
	var text []string
	for _, line := range lines {
		kinds = append(kinds, line.kind)
		text = append(text, line.text)
	}
	joined := strings.Join(text, "\n")

	if strings.Contains(joined, "#") || strings.Contains(joined, "|") || strings.Contains(joined, "`") {
		t.Errorf("markdown punctuation survived:\n%s", joined)
	}
	if !strings.Contains(joined, "Build your own grep") {
		t.Error("the heading text is missing")
	}
	if !strings.Contains(joined, "-i · Ignore case") {
		t.Errorf("the table row was not flattened: %q", joined)
	}
	if kinds[0] != briefHeading {
		t.Errorf("the first line should be a heading, got %v", kinds[0])
	}
}

// TestBriefWrapsToThePane: no statement line may exceed the pane width.
func TestBriefWrapsToThePane(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := newTestModelAt(t, svc, fixedDate())
	model = resize(model, 120, 30)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})
	model.workspace = &WorkspaceSummary{ChallengeID: "build-your-own-grep", Path: "/tmp/x"}
	model.brief = &Detail{
		Entry:        sampleCatalog().Challenges[0],
		Instructions: "# Rules\n\n" + strings.Repeat("A long paragraph that keeps going ", 12),
	}

	width := 40
	for _, line := range model.briefDocument(width) {
		if got := len([]rune(strings.ReplaceAll(line, "\x1b", ""))); got > width*4 {
			// styled strings are measured by the ui package; this guards runaway lines
			t.Errorf("line looks unbounded (%d runes): %q", got, line)
		}
		if wrap := len([]rune(stripForTest(line))); wrap > width {
			t.Errorf("line is %d columns, want at most %d: %q", wrap, width, stripForTest(line))
		}
	}
}

// stripForTest removes ANSI sequences for measurement.
func stripForTest(s string) string {
	var b strings.Builder
	inEscape := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			inEscape = true
		case inEscape:
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
				inEscape = false
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
