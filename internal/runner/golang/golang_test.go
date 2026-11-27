package golang

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/runner/exec"
	"github.com/4nddrs/pantheon/internal/testkit"
)

type fixture struct {
	workspace string
	tests     string
	sandbox   string
}

func newFixture(t *testing.T, spec testkit.Spec) fixture {
	t.Helper()
	dir, err := spec.WriteDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sandbox := t.TempDir()
	return fixture{
		workspace: filepath.Join(dir, "starter", spec.Language),
		tests:     filepath.Join(dir, "tests", spec.Language),
		sandbox:   sandbox,
	}
}

func (f fixture) input() runner.Input {
	return runner.Input{
		WorkspaceDir:  f.workspace,
		TestsDir:      f.tests,
		Language:      "go",
		Timeout:       90 * time.Second,
		BuildCacheDir: filepath.Join(f.sandbox, "gocache"),
		SandboxDir:    f.sandbox,
	}
}

func executorFor(f fixture) *exec.Executor {
	ex := exec.New()
	ex.SandboxDir = f.sandbox
	return ex
}

func TestProbeFindsGo(t *testing.T) {
	ex := exec.New()
	toolchain := New().Probe(context.Background(), ex)
	if !toolchain.Available {
		t.Fatalf("Go should be available in this environment: %s", toolchain.Hint)
	}
	if toolchain.Version == "" {
		t.Error("version should be reported")
	}
}

func TestSuiteModeFailsOnTheStarter(t *testing.T) {
	f := newFixture(t, testkit.GoSuiteChallenge("suite-fixture", "1.0.0"))

	result, err := New().Run(context.Background(), executorFor(f), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictFail {
		t.Fatalf("verdict = %q, want fail", result.Verdict)
	}
	if !result.DetailAvailable {
		t.Fatal("go test -json should produce per-test detail")
	}
	if len(result.Failed()) == 0 {
		t.Error("at least one test should be reported as failing")
	}
}

func TestSuiteModePassesOnASolution(t *testing.T) {
	f := newFixture(t, testkit.GoSuiteChallenge("suite-fixture", "1.0.0"))
	if err := os.WriteFile(filepath.Join(f.workspace, "main.go"), []byte(testkit.SolutionGoSuite), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := New().Run(context.Background(), executorFor(f), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictPass {
		t.Fatalf("verdict = %q, want pass (stdout=%q stderr=%q)", result.Verdict, result.Stdout, result.Stderr)
	}
	if passed, failed, known := result.Counts(); !known || passed != 1 || failed != 0 {
		t.Errorf("counts = %d/%d known=%v", passed, failed, known)
	}
}

func TestScriptModeFailsOnTheStarter(t *testing.T) {
	f := newFixture(t, testkit.GoScriptChallenge("script-fixture", "1.0.0"))

	result, err := New().Run(context.Background(), executorFor(f), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictFail {
		t.Fatalf("verdict = %q, want fail", result.Verdict)
	}
	if len(result.Tests) != 3 {
		t.Fatalf("cases run = %d, want 3", len(result.Tests))
	}
	if len(result.Failed()) != 3 {
		t.Errorf("all three cases should fail on an unimplemented starter, failed = %v", result.Failed())
	}
}

func TestScriptModePassesOnASolution(t *testing.T) {
	f := newFixture(t, testkit.GoScriptChallenge("script-fixture", "1.0.0"))
	if err := os.WriteFile(filepath.Join(f.workspace, "main.go"), []byte(testkit.SolutionGoScript), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := New().Run(context.Background(), executorFor(f), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictPass {
		t.Fatalf("verdict = %q, want pass (stderr=%q)", result.Verdict, result.Stderr)
	}
	if passed, _, known := result.Counts(); !known || passed != 3 {
		t.Errorf("passed = %d", passed)
	}
}

func TestCompileErrorIsNotATestFailureList(t *testing.T) {
	f := newFixture(t, testkit.GoSuiteChallenge("suite-fixture", "1.0.0"))
	if err := os.WriteFile(filepath.Join(f.workspace, "main.go"), []byte("package main\n\nfunc broken() {\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := New().Run(context.Background(), executorFor(f), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictFail {
		t.Fatalf("verdict = %q, want fail", result.Verdict)
	}
	if result.DetailAvailable {
		t.Error("a build failure must not claim per-test detail")
	}
	if result.Stderr == "" {
		t.Error("the compiler output should be preserved: it is the only useful thing to show")
	}
}

func TestMissingTestTreeIsAnError(t *testing.T) {
	f := newFixture(t, testkit.GoSuiteChallenge("suite-fixture", "1.0.0"))
	if err := os.RemoveAll(f.tests); err != nil {
		t.Fatal(err)
	}
	if _, err := New().Run(context.Background(), executorFor(f), f.input()); err == nil {
		t.Fatal("a missing test tree must be reported")
	}
}
