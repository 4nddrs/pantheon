package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// startedWorkspace publishes the fixture challenge, syncs it, and creates a
// workspace. It returns the workspace directory.
func startedWorkspace(t *testing.T, inst *installation) string {
	t.Helper()
	root := t.TempDir()
	catalogPath, err := testkitPublish(root)
	if err != nil {
		t.Fatal(err)
	}
	inst.writeConfig(t, "challenge:\n  source: "+catalogPath+"\n")

	if code, _, errOut := inst.run("sync"); code != ExitOK {
		t.Fatalf("sync exit = %d, stderr = %q", code, errOut)
	}
	if code, _, errOut := inst.run("start", "fixture-challenge", "--no-editor"); code != ExitOK {
		t.Fatalf("start exit = %d, stderr = %q", code, errOut)
	}

	return inst.root + "/data/workspaces/fixture-challenge"
}

// historyState reads the recorded progress state of the fixture workspace.
func historyState(t *testing.T, inst *installation) string {
	t.Helper()
	code, out, errOut := inst.run("history", "--json")
	if code != ExitOK {
		t.Fatalf("history exit = %d, stderr = %q", code, errOut)
	}
	var payload struct {
		Workspaces []struct {
			Challenge string `json:"challenge"`
			State     string `json:"state"`
		} `json:"workspaces"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("history output is not JSON: %v\n%s", err, out)
	}
	for _, ws := range payload.Workspaces {
		if ws.Challenge == "fixture-challenge" {
			return ws.State
		}
	}
	t.Fatal("the fixture workspace is missing from history")
	return ""
}

// TestTestRefusesToRunBeforeConsent is the ADR-014 gate: no terminal, no --yes,
// no execution — and no attempt recorded as if something had run.
func TestTestRefusesToRunBeforeConsent(t *testing.T) {
	inst := newInstallation(t)
	workspace := startedWorkspace(t, inst)

	code, out, errOut := inst.run("test", "--workspace", workspace)
	if code != ExitFailure {
		t.Fatalf("exit = %d, want %d", code, ExitFailure)
	}

	if strings.TrimSpace(out) != "" {
		t.Errorf("a refused run must print no result, got:\n%s", out)
	}
	for _, want := range []string{
		"before this runs",
		"fixture-challenge",
		"Testkit",
		"not a sandbox",
		"pantheon test --yes",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("the notice should contain %q:\n%s", want, errOut)
		}
	}

	if state := historyState(t, inst); state != "created" {
		t.Errorf("a refused run changed progress to %q; nothing should have been recorded", state)
	}
}

// TestTestAcceptsWithTheFlagAndRemembers proves two things at once: --yes is a
// real acceptance, and the next run does not ask again.
func TestTestAcceptsWithTheFlagAndRemembers(t *testing.T) {
	inst := newInstallation(t)
	workspace := startedWorkspace(t, inst)

	// The shipped starter fails its own suite: exit 1 is the normal outcome, and
	// the run did happen.
	code, out, errOut := inst.run("test", "--workspace", workspace, "--yes")
	if code != ExitFailure {
		t.Fatalf("exit = %d, want %d\n%s", code, ExitFailure, out)
	}
	if !strings.Contains(errOut, "accepted") {
		t.Errorf("the acceptance should be reported:\n%s", errOut)
	}
	if strings.Contains(errOut, "run it?") {
		t.Errorf("--yes must not ask:\n%s", errOut)
	}
	if !strings.Contains(out, "failed") {
		t.Errorf("the suite should have run:\n%s", out)
	}
	if state := historyState(t, inst); state != "attempted" {
		t.Errorf("state = %q, want attempted", state)
	}

	// Second run: no prompt, no flag.
	code, out, errOut = inst.run("test", "--workspace", workspace)
	if code != ExitFailure {
		t.Fatalf("second exit = %d, want %d", code, ExitFailure)
	}
	if strings.Contains(errOut, "before this runs") {
		t.Errorf("consent should be remembered:\n%s", errOut)
	}
	if !strings.Contains(out, "failed") {
		t.Errorf("the second run should have run the suite:\n%s", out)
	}
}

// TestConsentKeepsStdoutValidJSON: the notice and the acceptance are diagnostics,
// so a --json consumer still gets exactly one JSON document on stdout.
func TestConsentKeepsStdoutValidJSON(t *testing.T) {
	inst := newInstallation(t)
	workspace := startedWorkspace(t, inst)

	code, out, errOut := inst.run("test", "--workspace", workspace, "--yes", "--json")
	if code != ExitFailure {
		t.Fatalf("exit = %d, want %d (the starter fails)", code, ExitFailure)
	}
	if !strings.Contains(errOut, "accepted") {
		t.Errorf("stderr should report the acceptance:\n%s", errOut)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("stdout is not valid JSON after a consent prompt: %v\n%s", err, out)
	}
	if payload["challenge"] != "fixture-challenge" {
		t.Errorf("challenge = %v", payload["challenge"])
	}
}

// TestTestAsksOnATerminal covers the interactive path, including a decline.
func TestTestAsksOnATerminal(t *testing.T) {
	t.Run("decline", func(t *testing.T) {
		inst := newInstallation(t)
		workspace := startedWorkspace(t, inst)

		inst.ctx.IsTerminal = true
		inst.ctx.In = strings.NewReader("n\n")

		code, out, errOut := inst.run("test", "--workspace", workspace)
		if code != ExitFailure {
			t.Fatalf("exit = %d, want %d", code, ExitFailure)
		}
		if !strings.Contains(errOut, "run it?") {
			t.Errorf("an interactive run should ask:\n%s", errOut)
		}
		if !strings.Contains(errOut, "cancelled") {
			t.Errorf("a decline should say nothing ran:\n%s", errOut)
		}
		if strings.TrimSpace(out) != "" {
			t.Errorf("a declined run printed a result:\n%s", out)
		}
		if state := historyState(t, inst); state != "created" {
			t.Errorf("a declined run changed progress to %q", state)
		}

		// The next attempt asks again: declining is not a setting.
		inst.ctx.In = strings.NewReader("y\n")
		code, out, errOut = inst.run("test", "--workspace", workspace)
		if code != ExitFailure {
			t.Fatalf("exit after accepting = %d, want %d (the starter fails)", code, ExitFailure)
		}
		if !strings.Contains(errOut, "accepted") {
			t.Errorf("accepting should be reported:\n%s", errOut)
		}
		if !strings.Contains(out, "failed") {
			t.Errorf("the accepted run should have executed the suite:\n%s", out)
		}
	})

	t.Run("accept", func(t *testing.T) {
		inst := newInstallation(t)
		workspace := startedWorkspace(t, inst)

		inst.ctx.IsTerminal = true
		inst.ctx.In = strings.NewReader("y\n")

		code, out, errOut := inst.run("test", "--workspace", workspace)
		if code != ExitFailure {
			t.Fatalf("exit = %d, want %d", code, ExitFailure)
		}
		if !strings.Contains(errOut, "accepted") {
			t.Errorf("accepting should be reported:\n%s", errOut)
		}
		if !strings.Contains(out, "failed") {
			t.Errorf("the suite should have run:\n%s", out)
		}
	})
}
