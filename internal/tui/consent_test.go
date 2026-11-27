package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/4nddrs/pantheon/internal/runner"
)

func consentFixture() *ConsentRequired {
	return &ConsentRequired{
		Challenge: "build-your-own-grep",
		Version:   "1.0.0",
		Language:  "go",
		Authors:   []string{"Pantheon"},
	}
}

// consentModel is a model sitting in front of the gate. It takes the real path:
// the interface starts a run against a workspace, and the application refuses
// until this content is accepted.
func consentModel(t *testing.T, svc fakeService) *Model {
	t.Helper()
	model := newTestModelAt(t, svc, fixedDate())
	model = resize(model, 90, 30)
	model = send(model, catalogLoadedMsg{catalog: sampleCatalog()})

	var messages []tea.Msg
	drain(model.startTests("/tmp/workspace"), &messages)
	for _, message := range messages {
		if tested, ok := message.(testedMsg); ok {
			model = send(model, tested)
		}
	}
	return model
}

func TestConsentOverlayNamesTheCodeAndTheRisk(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog(), consentErr: consentFixture()}
	model := consentModel(t, svc)

	if model.consent == nil {
		t.Fatal("a refusal to run should open the consent prompt")
	}

	view := model.View()
	for _, want := range []string{
		"BEFORE THIS RUNS",
		"build-your-own-grep",
		"1.0.0",
		"Pantheon",
		"not a sandbox",
		"docs/SECURITY.md",
		"run it",
		"cancel",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("consent prompt missing %q:\n%s", want, view)
		}
	}
	if !strings.Contains(model.footerLine(), "run") {
		t.Errorf("the footer should offer the consent keys, got %q", model.footerLine())
	}

	// Nothing ran while the question is open.
	if model.loading {
		t.Error("the prompt is a question, not a run in progress")
	}
}

func TestAcceptingConsentResumesTheRun(t *testing.T) {
	accepted := []string{}
	calls := 0
	svc := fakeService{
		catalog:    sampleCatalog(),
		consentErr: consentFixture(),
		testView: TestResultView{
			Challenge: "build-your-own-grep", Version: "1.0.0", Language: "go",
			Result: runner.Result{Verdict: runner.VerdictPass, DetailAvailable: true,
				Tests: []runner.TestOutcome{{Name: "TestMatch", Status: runner.TestPass}}},
		},
		testCalls: &calls,
		accepted:  &accepted,
	}
	model := consentModel(t, svc)

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	model = next.(*Model)

	if model.consent != nil {
		t.Fatal("accepting should close the prompt")
	}
	if cmd == nil {
		t.Fatal("accepting should record the consent")
	}
	if !model.loading {
		t.Error("accepting should show work in progress")
	}

	var messages []tea.Msg
	drain(cmd, &messages)
	if len(accepted) != 1 || accepted[0] != "build-your-own-grep@1.0.0" {
		t.Fatalf("accepted = %v, want [build-your-own-grep@1.0.0]", accepted)
	}

	// The acceptance resumes the run it interrupted, which now succeeds.
	next, retry := model.Update(consentedMsg{})
	model = next.(*Model)
	if retry == nil {
		t.Fatal("after accepting, the run should be retried")
	}

	var retried []tea.Msg
	drain(retry, &retried)
	// One refused call before the prompt, one run after accepting.
	if calls != 2 {
		t.Errorf("test calls = %d, want the refused call plus one retry", calls)
	}
	if model.results == nil {
		model = send(model, testedMsg{view: svc.testView})
	}
	if model.screen != screenResults {
		t.Errorf("screen = %v, want results", model.screen)
	}
}

func TestDecliningRunsNothing(t *testing.T) {
	accepted := []string{}
	calls := 0
	svc := fakeService{
		catalog:    sampleCatalog(),
		consentErr: consentFixture(),
		testCalls:  &calls,
		accepted:   &accepted,
	}
	model := consentModel(t, svc)
	before := calls

	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	model = next.(*Model)

	if model.consent != nil {
		t.Fatal("declining should close the prompt")
	}
	if cmd != nil {
		t.Error("declining must not queue any work")
	}
	if len(accepted) != 0 {
		t.Errorf("declining recorded consent: %v", accepted)
	}
	if calls != before {
		t.Errorf("declining started another run: calls %d -> %d", before, calls)
	}
	if !strings.Contains(model.status, "cancelled") {
		t.Errorf("status = %q, want a cancellation notice", model.status)
	}
}

func TestConsentOverlayOwnsTheKeyboard(t *testing.T) {
	svc := fakeService{catalog: sampleCatalog(), consentErr: consentFixture()}
	model := consentModel(t, svc)

	// q must not navigate away from a decision about running code: it is inert
	// here, and ctrl+c remains the way out.
	model = press(model, "q")
	if model.consent == nil {
		t.Fatal("q closed the prompt")
	}
	if model.screen != screenHome {
		t.Fatalf("q changed the screen to %v while the prompt was open", model.screen)
	}

	// escape cancels, as documented.
	model = pressSpecial(model, tea.KeyEsc)
	if model.consent != nil {
		t.Fatal("escape should cancel the prompt")
	}
	if !strings.Contains(model.status, "cancelled") {
		t.Errorf("status = %q, want a cancellation notice", model.status)
	}
}
