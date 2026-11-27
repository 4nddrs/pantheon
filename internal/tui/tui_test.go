package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/editor"
	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/ui"
)

// fakeService is a Service with no I/O, so a screen renders deterministically.
type fakeService struct {
	catalog    *catalog.Catalog
	catalogErr error
	workspaces []WorkspaceSummary
	detail     Detail
	startErr   error
	testView   TestResultView
	testErr    error
	syncResult SyncResult
	// detailRequests records which challenges the interface asked for, so a key
	// can be tested without a database.
	detailRequests *[]string
	// consentErr makes Test refuse the way the application does; accepted
	// records what the interface agreed to run.
	consentErr *ConsentRequired
	accepted   *[]string
	testCalls  *int
	attempts   []Attempt
}

func (f fakeService) BuildInfo() string { return "0.0.1-test" }

func (f fakeService) Catalog(context.Context) (*catalog.Catalog, error) {
	return f.catalog, f.catalogErr
}

func (f fakeService) Sync(context.Context) (SyncResult, error) {
	return f.syncResult, nil
}

func (f fakeService) Workspaces(context.Context) ([]WorkspaceSummary, error) {
	return f.workspaces, nil
}

func (f fakeService) RecentAttempts(context.Context, int) ([]Attempt, error) {
	return f.attempts, nil
}

func (f fakeService) Detail(_ context.Context, id string) (Detail, error) {
	if f.detailRequests != nil {
		*f.detailRequests = append(*f.detailRequests, id)
	}
	return f.detail, nil
}

func (f fakeService) Start(context.Context, string, string) (StartResult, error) {
	return StartResult{}, f.startErr
}

func (f fakeService) Test(context.Context, string) (TestResultView, error) {
	call := 0
	if f.testCalls != nil {
		call = *f.testCalls
		*f.testCalls = call + 1
	}
	// Consent is checked first, exactly as app.Test does: the gate precedes the
	// run, and only the first call is refused.
	if f.consentErr != nil && call == 0 {
		return TestResultView{}, f.consentErr
	}
	return f.testView, f.testErr
}

func (f fakeService) AcceptConsent(_ context.Context, challengeID, version string) error {
	if f.accepted != nil {
		*f.accepted = append(*f.accepted, challengeID+"@"+version)
	}
	return nil
}

func (f fakeService) EditorFor(string) (editor.Spec, bool) {
	return editor.Spec{Command: "true"}, true
}

func (f fakeService) WorkspaceDirFor(id string) string { return "/tmp/" + id }

// sampleCatalog builds a catalog with entries long enough to stress truncation.
func sampleCatalog() *catalog.Catalog {
	minutes := 120
	long := "Build your own extremely long-titled terminal application that nobody should have named this way"

	entries := []catalog.Entry{
		{
			ID: "build-your-own-grep", Version: "1.0.0", SpecVersion: "1.0",
			Title: "Build your own grep", Description: "Implement the matching core of grep.",
			Category: "low-level", Difficulty: "intermediate",
			Languages: []string{"go"}, Tags: []string{}, EstimatedTime: &minutes,
		},
		{
			ID: "implement-a-hashmap", Version: "1.0.0", SpecVersion: "1.0",
			Title: long, Description: strings.Repeat("A very long description that keeps going. ", 6),
			Category: "data-structures", Difficulty: "beginner",
			Languages: []string{"go"}, Tags: []string{}, EstimatedTime: &minutes,
		},
	}
	return &catalog.Catalog{
		SchemaVersion: "1.0", CatalogVersion: "0.1.0",
		GeneratedAt: time.Now(), Publisher: catalog.Publisher{Name: "test"},
		Challenges: entries,
	}
}

func newTestModel(t *testing.T, svc Service, color bool, glyphs ui.Glyphs) *Model {
	t.Helper()
	model := New(Options{
		Service:       svc,
		Theme:         ui.NewTheme("default", color),
		Glyphs:        glyphs,
		ReducedMotion: true,
	})
	return model
}

func send(model *Model, msg tea.Msg) *Model {
	next, _ := model.Update(msg)
	return next.(*Model)
}

func resize(model *Model, width, height int) *Model {
	return send(model, tea.WindowSizeMsg{Width: width, Height: height})
}

func press(model *Model, key string) *Model {
	return send(model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
}

func pressSpecial(model *Model, key tea.KeyType) *Model {
	return send(model, tea.KeyMsg{Type: key})
}

// visibleLines splits a rendered view, ignoring trailing blank lines.
func visibleLines(view string) []string {
	lines := strings.Split(view, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func TestMainMenuRequiresUsableSize(t *testing.T) {
	model := newTestModel(t, fakeService{}, false, ui.UnicodeGlyphs)
	model = resize(model, 10, 4)

	view := model.View()
	if !strings.Contains(view, "too small") {
		t.Errorf("a tiny terminal should say so, got:\n%s", view)
	}
}

func TestScreensRenderWithinTheTerminalWidth(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
	model = resize(model, 80, 24)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})

	screens := []struct {
		name  string
		setup func(*Model) *Model
	}{
		{"home", func(m *Model) *Model { return m }},
		{"explore", func(m *Model) *Model { return press(m, "e") }},
		{"detail", func(m *Model) *Model {
			return m
		}},
		{"consent", func(m *Model) *Model {
			m.consent = consentFixture()
			return m
		}},
		{"history", func(m *Model) *Model { return press(m, "H") }},
		{"help", func(m *Model) *Model { return press(m, "?") }},
	}

	for _, width := range []int{56, 80, 120, 200} {
		for _, screen := range screens {
			t.Run(screen.name, func(t *testing.T) {
				m := model
				m = resize(m, width, 30)
				m = screen.setup(m)

				for _, line := range visibleLines(m.View()) {
					if got := len([]rune(line)); got > width {
						t.Errorf("%s at width %d: line is %d columns wide: %q",
							screen.name, width, got, line)
					}
				}
			})
		}
	}
}

func TestDetailScreenRenders(t *testing.T) {
	svc := fakeService{
		catalog: sampleCatalog(),
		detail: Detail{
			Entry:        sampleCatalog().Challenges[0],
			Authors:      []string{"Pantheon"},
			License:      "MIT",
			Installed:    true,
			Instructions: "# Rules\n\nImplement the matcher.\n",
		},
	}
	model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
	model = resize(model, 90, 30)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})
	model = send(model, detailLoadedMsg{detail: &svc.detail})

	view := model.View()
	for _, want := range []string{"Build your own grep", "LOW-LEVEL", "INTERMEDIATE", "[go]", "INSTRUCTIONS"} {
		if !strings.Contains(view, want) {
			t.Errorf("detail view missing %q:\n%s", want, view)
		}
	}
}

func TestLongContentIsTruncatedNotWrappedOver(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
	model = resize(model, 60, 24)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})
	model = press(model, "e")
	model = pressSpecial(model, tea.KeyDown)

	view := model.View()
	if strings.Contains(view, "extremely long-titled terminal application that nobody should") {
		t.Error("a long title should be truncated in a list")
	}
	for _, line := range visibleLines(view) {
		if len([]rune(line)) > 60 {
			t.Errorf("line exceeds width: %q", line)
		}
	}
}

func TestASCIIFallbackAvoidsUnicodeGlyphs(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := newTestModel(t, svc, false, ui.ASCIIGlyphs)
	model = resize(model, 80, 24)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})

	view := model.View()
	for _, glyph := range []string{"✓", "✗", "›", "·", "─", "█", "▀", "▄", "▎"} {
		if strings.Contains(view, glyph) {
			t.Errorf("ASCII mode leaked the unicode glyph %q", glyph)
		}
	}
}

func TestEmptyStatesExplainThemselves(t *testing.T) {
	t.Run("no catalog", func(t *testing.T) {
		svc := fakeService{catalogErr: errors.New("no catalog yet")}
		model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
		model = resize(model, 80, 24)
		model = send(model, catalogLoadedMsg{err: svc.catalogErr})

		view := model.View()
		if !strings.Contains(view, "No catalog") {
			t.Errorf("expected a catalog empty state:\n%s", view)
		}
		if !strings.Contains(view, "synchronise") {
			t.Errorf("an empty state must offer the action that fixes it:\n%s", view)
		}
	})

	t.Run("no workspaces", func(t *testing.T) {
		svc := fakeService{catalog: sampleCatalog()}
		model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
		model = resize(model, 80, 24)
		model = send(model, catalogLoadedMsg{catalog: svc.catalog})
		model = press(model, "H")

		view := model.View()
		if !strings.Contains(view, "Nothing recorded yet") {
			t.Errorf("expected a history empty state:\n%s", view)
		}
	})

	t.Run("no filter matches", func(t *testing.T) {
		svc := fakeService{catalog: sampleCatalog()}
		model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
		model = resize(model, 80, 24)
		model = send(model, catalogLoadedMsg{catalog: svc.catalog})
		model = press(model, "e")
		model.filterValues = [3]string{"compilers", "", ""}
		model.applyFilters()

		if !strings.Contains(model.View(), "Nothing matches") {
			t.Errorf("expected a filtered-empty state:\n%s", model.View())
		}
	})
}

func TestNavigationAndBackHandling(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
	model = resize(model, 80, 24)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})

	if model.screen != screenHome {
		t.Fatalf("expected to start on home, got %v", model.screen)
	}

	model = press(model, "e")
	if model.screen != screenExplore {
		t.Fatalf("e should open explore, got %v", model.screen)
	}
	if len(model.filtered) != 2 {
		t.Errorf("filtered = %d, want 2", len(model.filtered))
	}

	model = pressSpecial(model, tea.KeyDown)
	if model.cursor != 1 {
		t.Errorf("cursor = %d, want 1", model.cursor)
	}
	model = pressSpecial(model, tea.KeyUp)
	if model.cursor != 0 {
		t.Errorf("cursor = %d, want 0", model.cursor)
	}

	model = pressSpecial(model, tea.KeyEsc)
	if model.screen != screenHome {
		t.Errorf("escape should return home, got %v", model.screen)
	}

	model = press(model, "?")
	if model.screen != screenHelp {
		t.Fatalf("? should open help, got %v", model.screen)
	}
	model = pressSpecial(model, tea.KeyEsc)
	if model.screen != screenHome {
		t.Errorf("escape should close help, got %v", model.screen)
	}
}

func TestHelpListsEveryBoundKey(t *testing.T) {
	model := newTestModel(t, fakeService{}, false, ui.UnicodeGlyphs)
	model = resize(model, 100, 30)
	model = press(model, "?")

	view := model.View()
	for _, want := range []string{"KEYBOARD", "GLOBAL", "HOME", "EXPLORE", "CHALLENGE", "RESULTS", "never needs a mouse"} {
		if !strings.Contains(view, want) {
			t.Errorf("help missing %q:\n%s", want, view)
		}
	}
}

func TestResultsDistinguishVerdicts(t *testing.T) {
	tests := []struct {
		name    string
		result  runner.Result
		want    string
		notWant string
	}{
		{
			name: "pass",
			result: runner.Result{
				Verdict: runner.VerdictPass, DetailAvailable: true,
				Tests: []runner.TestOutcome{{Name: "a", Status: runner.TestPass}},
			},
			want: "passed",
		},
		{
			name: "fail",
			result: runner.Result{
				Verdict: runner.VerdictFail, DetailAvailable: true,
				Tests: []runner.TestOutcome{
					{Name: "a", Status: runner.TestPass},
					{Name: "b", Status: runner.TestFail, Message: "want 6, got 3"},
				},
			},
			want: "1 failed",
		},
		{
			name:   "timeout",
			result: runner.Result{Verdict: runner.VerdictTimeout},
			want:   "timed out",
		},
		{
			name:   "toolchain missing",
			result: runner.Result{Verdict: runner.VerdictToolchainMissing},
			want:   "toolchain missing",
		},
		{
			name:   "error",
			result: runner.Result{Verdict: runner.VerdictError},
			want:   "could not run",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc := fakeService{
				catalog:  sampleCatalog(),
				testView: TestResultView{Challenge: "c", Version: "1.0.0", Language: "go", Result: test.result},
			}
			model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
			model = resize(model, 80, 24)
			model = send(model, testedMsg{view: svc.testView})

			view := model.View()
			if !strings.Contains(view, test.want) {
				t.Errorf("expected %q in:\n%s", test.want, view)
			}
		})
	}
}

func TestFailedTestShowsItsMessage(t *testing.T) {
	svc := fakeService{
		catalog: sampleCatalog(),
		testView: TestResultView{
			Challenge: "c", Version: "1.0.0", Language: "go",
			Result: runner.Result{
				Verdict: runner.VerdictFail, DetailAvailable: true,
				Tests: []runner.TestOutcome{{Name: "TestDouble", Status: runner.TestFail, Message: "want 6, got 3"}},
			},
		},
	}
	model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
	model = resize(model, 90, 24)
	model = send(model, testedMsg{view: svc.testView})

	if !strings.Contains(model.View(), "want 6, got 3") {
		t.Errorf("a failure message should be visible:\n%s", model.View())
	}
}

func TestThemeSelectionDoesNotPanicOnUnknownName(t *testing.T) {
	for _, name := range append(ui.ThemeNames(), "solarized-nope") {
		theme := ui.NewTheme(name, false)
		model := New(Options{Service: fakeService{}, Theme: theme, Glyphs: ui.ASCIIGlyphs})
		model = resize(model, 80, 24)
		if model.View() == "" {
			t.Errorf("theme %q rendered nothing", name)
		}
	}
}

func TestFiltersCycleThroughTheirOptions(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog()}
	model := newTestModel(t, svc, false, ui.UnicodeGlyphs)
	model = resize(model, 80, 24)
	model = send(model, catalogLoadedMsg{catalog: svc.catalog})
	model = press(model, "e")

	// Cycle difficulty: any -> beginner, which keeps one entry.
	model.filterField = 1
	model.cycleFilterValue()
	if model.filterValues[1] == "" {
		t.Fatal("cycling should select a value")
	}
	if len(model.filtered) == 0 {
		t.Fatal("the beginner challenge should still match")
	}

	// Cycle to the next value until the list empties or wraps.
	seen := map[string]bool{}
	for i := 0; i < len(filterOptions(1)); i++ {
		model.cycleFilterValue()
		seen[model.filterValues[1]] = true
	}
	if len(seen) < 3 {
		t.Errorf("expected to cycle through several difficulties, saw %d", len(seen))
	}
}
