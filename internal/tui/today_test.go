package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/today"
	"github.com/4nddrs/pantheon/internal/ui"
)

// fixedDate is mid-morning so no test sits close to a midnight boundary.
func fixedDate() time.Time {
	return time.Date(2026, time.November, 27, 9, 0, 0, 0, time.UTC)
}

func newTestModelAt(t *testing.T, svc Service, at time.Time) *Model {
	t.Helper()
	return New(Options{
		Service:       svc,
		Theme:         ui.NewTheme("default", false),
		Glyphs:        ui.UnicodeGlyphs,
		ReducedMotion: true,
		Now:           func() time.Time { return at },
	})
}

// dailyPick is the challenge the documented rule names for the fixture catalog.
func dailyPick(t *testing.T, cat *catalog.Catalog, at time.Time) catalog.Entry {
	t.Helper()
	entry, ok := today.Pick(cat, at)
	if !ok {
		t.Fatal("the fixture catalog has no challenge")
	}
	return entry
}

func TestHomeLeadsWithTheDailySuggestion(t *testing.T) {
	cat := sampleCatalog()
	at := fixedDate()
	want := dailyPick(t, cat, at)

	svc := fakeService{catalog: cat}
	model := newTestModelAt(t, svc, at)
	model = resize(model, 80, 30)
	model = send(model, catalogLoadedMsg{catalog: cat})

	view := model.View()
	for _, text := range []string{
		"CODE FOR THE LOVE OF IT.",
		"Good morning.",
		"What are we building today?",
		"2 challenges",
		"TODAY  " + today.Date(at),
		want.ID,
		want.Description,
		"open",
	} {
		if !strings.Contains(view, text) {
			t.Errorf("home should show %q:\n%s", text, view)
		}
	}

	// The masthead leads, and the suggestion comes before anything else that
	// competes for attention.
	for _, text := range []string{"CODE FOR THE LOVE OF IT.", "Good morning.", "T TODAY", "? HELP"} {
		if !strings.Contains(view, text) {
			t.Errorf("home lost %q:\n%s", text, view)
		}
	}

	wordmarkAt := strings.Index(view, "CODE FOR THE LOVE OF IT.")
	questionAt := strings.Index(view, "What are we building today?")
	todayAt := strings.Index(view, "TODAY  ")
	if wordmarkAt < 0 || questionAt < 0 || todayAt < 0 || !(wordmarkAt < questionAt && questionAt < todayAt) {
		t.Errorf("order should be welcome, question, today:\n%s", view)
	}
}

func TestTheDailySuggestionOpensTheChallenge(t *testing.T) {
	cat := sampleCatalog()
	at := fixedDate()
	want := dailyPick(t, cat, at)

	requests := make([]string, 0, 1)
	svc := fakeService{catalog: cat, detail: Detail{Entry: want}, detailRequests: &requests}
	model := newTestModelAt(t, svc, at)
	model = resize(model, 80, 30)
	model = send(model, catalogLoadedMsg{catalog: cat})

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")})
	model = next.(*Model)

	if !model.loading {
		t.Error("pressing t should show that work started")
	}
	if cmd == nil {
		t.Fatal("pressing t should load the challenge")
	}

	var messages []tea.Msg
	drain(cmd, &messages)

	if len(requests) != 1 || requests[0] != want.ID {
		t.Errorf("today requested %v, want [%q]", requests, want.ID)
	}

	// Feeding the loaded detail back is what moves to the challenge screen.
	model = send(model, detailLoadedMsg{detail: &svc.detail})
	if model.screen != screenDetail {
		t.Errorf("screen = %v, want detail", model.screen)
	}
}

func TestTheDailySuggestionIsStableAllDayAndMovesTomorrow(t *testing.T) {
	cat := sampleCatalog()

	morning := newTestModelAt(t, fakeService{catalog: cat},
		time.Date(2026, time.November, 27, 6, 0, 0, 0, time.UTC))
	morning = resize(morning, 80, 30)
	morning = send(morning, catalogLoadedMsg{catalog: cat})

	evening := newTestModelAt(t, fakeService{catalog: cat},
		time.Date(2026, time.November, 27, 23, 0, 0, 0, time.UTC))
	evening = resize(evening, 80, 30)
	evening = send(evening, catalogLoadedMsg{catalog: cat})

	if morning.today == nil || evening.today == nil {
		t.Fatal("both days should have a suggestion")
	}
	if morning.today.ID != evening.today.ID {
		t.Errorf("the same day suggested %q then %q", morning.today.ID, evening.today.ID)
	}

	tomorrow := newTestModelAt(t, fakeService{catalog: cat},
		time.Date(2026, time.November, 28, 6, 0, 0, 0, time.UTC))
	tomorrow = resize(tomorrow, 80, 30)
	tomorrow = send(tomorrow, catalogLoadedMsg{catalog: cat})

	if tomorrow.today == nil || tomorrow.today.ID == morning.today.ID {
		t.Errorf("tomorrow should be a different challenge, got %v", tomorrow.today)
	}
}

func TestHomeWithoutADailySuggestionStaysHonest(t *testing.T) {
	empty := &catalog.Catalog{
		SchemaVersion: "1.0", CatalogVersion: "0.1.0", GeneratedAt: time.Now(),
		Publisher:  catalog.Publisher{Name: "test"},
		Challenges: []catalog.Entry{},
	}

	model := newTestModelAt(t, fakeService{catalog: empty}, fixedDate())
	model = resize(model, 80, 30)
	model = send(model, catalogLoadedMsg{catalog: empty})

	view := model.View()
	if strings.Contains(view, "press t to open it") {
		t.Errorf("an empty catalog must not suggest a challenge:\n%s", view)
	}

	// Pressing t explains instead of opening a challenge that does not exist.
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")})
	model = next.(*Model)
	if cmd != nil {
		t.Error("pressing t with no suggestion should not load anything")
	}
	if model.err == nil || !strings.Contains(model.err.Error(), "refresh the catalog") {
		t.Errorf("the empty state should point at refresh, got %v", model.err)
	}
}

// drain runs a command to completion, including batched commands. The spinner's
// tick is a timer, so it is executed and discarded like any other message.
func drain(cmd tea.Cmd, seen *[]tea.Msg) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, child := range msg {
			drain(child, seen)
		}
	case nil:
	default:
		*seen = append(*seen, msg)
	}
}
