package tui

import (
	"strings"
	"testing"

	"github.com/4nddrs/pantheon/internal/ui"
)

// TestWelcomeBannerIsAlwaysPresent: the mark is one line, so even a narrow
// terminal gets it; only the ASCII set swaps the symbol.
func TestWelcomeBannerIsAlwaysPresent(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}

	narrow := newTestModelAt(t, svc, fixedDate())
	narrow = resize(narrow, 40, 24)
	narrow = send(narrow, catalogLoadedMsg{catalog: svc.catalog})

	if !strings.Contains(narrow.View(), "P A N T H E O N") {
		t.Errorf("a 40-column terminal should still show the wordmark:\n%s", narrow.View())
	}

	ascii := New(Options{
		Service: svc,
		Theme:   ui.NewTheme("nocturne", false),
		Glyphs:  ui.ASCIIGlyphs,
		Now:     fixedDate,
	})
	ascii = resize(ascii, 80, 24)
	ascii = send(ascii, catalogLoadedMsg{catalog: svc.catalog})

	if strings.Contains(ascii.View(), "◇") {
		t.Errorf("ASCII mode leaked the Unicode mark:\n%s", ascii.View())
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
	if !strings.Contains(model.welcome(80), "P") {
		t.Fatal("the wordmark should draw after the first step")
	}

	width := ui.WordmarkWidth("pantheon")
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
	if got := model.welcome(80); !strings.Contains(got, "P A N T H E O N") {
		t.Errorf("the completed wordmark is missing:\n%s", got)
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

	status := model.viewStatus()
	for _, want := range []string{"NORMAL", "HOME", "T TODAY", "? HELP"} {
		if !strings.Contains(status, want) {
			t.Errorf("the status bar lost %q at 56 columns:\n%s", want, status)
		}
	}
	if strings.Contains(status, "\n") {
		t.Errorf("the status bar must stay on one line:\n%s", status)
	}
}
