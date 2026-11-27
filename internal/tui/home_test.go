package tui

import (
	"strings"
	"testing"

	"github.com/4nddrs/pantheon/internal/ui"
)

// TestMastheadDisappearsWhenItCannotFit: a clipped block-letter mark is worse
// than none, so a narrow terminal gets the plain greeting instead.
func TestMastheadDisappearsWhenItCannotFit(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}

	narrow := newTestModelAt(t, svc, fixedDate())
	narrow = resize(narrow, 40, 24)
	narrow = send(narrow, catalogLoadedMsg{catalog: svc.catalog})

	if strings.Contains(narrow.View(), "█") {
		t.Errorf("a 40-column terminal must not show the masthead:\n%s", narrow.View())
	}

	wide := newTestModelAt(t, svc, fixedDate())
	wide = resize(wide, 80, 24)
	wide = send(wide, catalogLoadedMsg{catalog: svc.catalog})

	if !strings.Contains(wide.View(), "█") {
		t.Errorf("an 80-column terminal should show the masthead:\n%s", wide.View())
	}
}

// TestMastheadEntranceRunsAndEnds: the reveal is decoration, so it must finish on
// its own and never delay information.
func TestMastheadEntranceRunsAndEnds(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := New(Options{
		Service: svc,
		Theme:   ui.NewTheme("default", false),
		Glyphs:  ui.UnicodeGlyphs,
		Now:     fixedDate,
	})

	if model.reveal != 0 {
		t.Fatalf("reveal = %d, want the entrance to start at 0", model.reveal)
	}

	// The first frame is empty by design: the mark wipes in. One step later it is
	// already drawing.
	next, _ := model.Update(introTickMsg{})
	model = next.(*Model)
	if model.banner(80) == "" {
		t.Fatal("the banner should draw after the first step")
	}

	width := ui.UnicodeGlyphs.BannerWidth()
	for step := 0; step < width; step += introStep {
		next, cmd := model.Update(introTickMsg{})
		model = next.(*Model)
		if model.reveal < 0 && cmd != nil {
			t.Error("the entrance should stop asking for ticks once it is done")
		}
	}

	if model.reveal != -1 {
		t.Fatalf("reveal = %d, want -1 (complete)", model.reveal)
	}
	if got := model.banner(80); !strings.Contains(got, "█▀▀▄") {
		t.Errorf("the completed masthead is missing:\n%s", got)
	}
}

// TestReducedMotionSkipsTheEntrance: PANTHEON_NO_ANIMATION means no frame of
// motion, not a faster one.
func TestReducedMotionSkipsTheEntrance(t *testing.T) {
	model := newTestModelAt(t, fakeService{catalog: sampleCatalog()}, fixedDate())
	if model.reveal != -1 {
		t.Errorf("reveal = %d, want -1 with reduced motion", model.reveal)
	}
}

// TestFooterKeepsEveryHintAtNarrowWidths: the footer used to clip the way out of
// the program at 56 columns. Every bound key must still be visible.
func TestFooterKeepsEveryHintAtNarrowWidths(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := newTestModelAt(t, svc, fixedDate())
	model = resize(model, 56, 26)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})

	footer := model.viewFooter()
	for _, want := range []string{"today", "explore", "continue", "history", "help", "quit"} {
		if !strings.Contains(footer, want) {
			t.Errorf("the footer lost %q at 56 columns:\n%s", want, footer)
		}
	}
	if lines := strings.Count(footer, "\n") + 1; lines > 2 {
		t.Errorf("footer used %d lines, want at most 2", lines)
	}
}
