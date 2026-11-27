package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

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
	if model.reveal <= 0 {
		t.Fatal("the entrance should advance after a tick")
	}

	width := model.revealWidth()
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
	if got := model.banner(80); !strings.Contains(got, "██") {
		t.Errorf("the completed art is missing:\n%s", got)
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
	for _, want := range []string{"NORMAL", "HOME", "1-5 VIEWS", "? HELP"} {
		if !strings.Contains(status, want) {
			t.Errorf("the status bar lost %q at 56 columns:\n%s", want, status)
		}
	}
	if strings.Contains(status, "\n") {
		t.Errorf("the status bar must stay on one line:\n%s", status)
	}
}

// TestNumberKeysNavigateTheViews: the tabs advertise their index, so the digits
// must do what the labels say.
func TestNumberKeysNavigateTheViews(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := newTestModelAt(t, svc, fixedDate())
	model = resize(model, 100, 30)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})

	if next := press(model, "2"); next.screen != screenExplore {
		t.Errorf("2 should open explore, got %v", next.screen)
	}
	if next := press(model, "4"); next.screen != screenHistory {
		t.Errorf("4 should open history, got %v", next.screen)
	}
	if next := press(model, "1"); next.screen != screenHome {
		t.Errorf("1 should return home, got %v", next.screen)
	}

	next := press(model, "5")
	if next.screen != screenHome {
		t.Errorf("5 must not navigate to a screen that does not exist, got %v", next.screen)
	}
	if !strings.Contains(next.status, "not implemented") {
		t.Errorf("5 should say settings is not implemented, status = %q", next.status)
	}
}

// TestHomeHeaderHasNoStreak: the brief asked for one; the product does not keep
// streaks, and the activity histogram must not become one.
func TestHomeHeaderHasNoStreak(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog(), attempts: []Attempt{{
		Challenge: "build-your-own-grep", Verdict: "fail", StartedAt: time.Now(),
	}}}
	model := newTestModelAt(t, svc, fixedDate())
	model = resize(model, 120, 34)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})
	model = send(model, attemptsLoadedMsg{attempts: svc.attempts})
	if len(model.workspaces) == 0 {
		model = send(model, workspacesLoadedMsg{})
	}

	view := model.View()
	if strings.Contains(strings.ToLower(view), "streak") {
		t.Errorf("the header must not show a streak:\n%s", view)
	}
	// The header carries the mark and a greeting; the recent line is the only
	// activity, and it is one line.
	if !strings.Contains(view, "recent") {
		t.Errorf("the recent line should be present:\n%s", view)
	}
}

// TestBrowsingSelectsAChallenge: the list is navigable with j/k, and Enter opens
// the selected challenge instead of the active workspace.
func TestBrowsingSelectsAChallenge(t *testing.T) {
	requests := []string{}
	svc := fakeService{catalog: sampleCatalog(), detailRequests: &requests}
	model := newTestModelAt(t, svc, fixedDate())
	model = resize(model, 120, 34)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})

	if model.nextCursor != -1 {
		t.Fatalf("nothing should be selected before browsing")
	}

	model = press(model, "j")
	if model.nextCursor != 0 {
		t.Fatalf("j should select the first row, got %d", model.nextCursor)
	}
	if !strings.Contains(model.View(), "▸") {
		t.Errorf("the selected row should carry its marker")
	}

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(*Model)
	if cmd == nil {
		t.Fatal("enter on a selection should open the challenge")
	}
	var messages []tea.Msg
	drain(cmd, &messages)
	if len(requests) != 1 {
		t.Fatalf("expected one detail request, got %v", requests)
	}

	// Escape clears the selection, so Enter resumes the active challenge again.
	model = pressSpecial(model, tea.KeyEsc)
	if model.nextCursor != -1 {
		t.Errorf("escape should clear the selection")
	}
}
