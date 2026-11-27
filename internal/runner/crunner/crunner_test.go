package crunner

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

const cScriptStarter = `#include <stdio.h>

int main(void) {
    int n;
    while (scanf("%d", &n) == 1) {
        printf("%d\n", n); /* TODO: double it */
    }
    return 0;
}
`

const cScriptSolution = `#include <stdio.h>

int main(void) {
    int n;
    while (scanf("%d", &n) == 1) {
        printf("%d\n", n * 2);
    }
    return 0;
}
`

const cScriptCases = `{
  "cases": [
    {"name": "one", "stdin": "3\n", "expected_stdout": "6\n"},
    {"name": "several", "stdin": "1\n2\n", "expected_stdout": "2\n4\n"},
    {"name": "negative", "stdin": "-5\n", "expected_stdout": "-10\n"}
  ]
}
`

const cLibraryStarter = `int double_it(int n) {
    return n;
}
`

const cLibrarySuite = `#include <stdio.h>

int double_it(int n);

int main(void) {
    int failures = 0;

    if (double_it(3) == 6) {
        printf("ok 1 - doubles three\n");
    } else {
        printf("not ok 1 - doubles three\n");
        failures++;
    }

    if (double_it(0) == 0) {
        printf("ok 2 - doubles zero\n");
    } else {
        printf("not ok 2 - doubles zero\n");
        failures++;
    }

    return failures == 0 ? 0 : 1;
}
`

const cLibrarySolution = `int double_it(int n) {
    return n * 2;
}
`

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
	return fixture{
		workspace: filepath.Join(dir, "starter", "c"),
		tests:     filepath.Join(dir, "tests", "c"),
		sandbox:   t.TempDir(),
	}
}

func (f fixture) input() runner.Input {
	return runner.Input{
		WorkspaceDir: f.workspace,
		TestsDir:     f.tests,
		Language:     "c",
		Timeout:      60 * time.Second,
		SandboxDir:   f.sandbox,
	}
}

func (f fixture) executor() *exec.Executor {
	ex := exec.New()
	ex.SandboxDir = f.sandbox
	return ex
}

func TestProbeFindsACompiler(t *testing.T) {
	toolchain := New().Probe(context.Background(), exec.New())
	if !toolchain.Available {
		t.Fatalf("a C compiler should be available here: %s", toolchain.Hint)
	}
}

func TestScriptModeFailsOnTheStarter(t *testing.T) {
	f := newFixture(t, testkit.Spec{
		ID: "c-script", Version: "1.0.0", Language: "c",
		Starter: map[string]string{"main.c": cScriptStarter},
		Tests:   map[string]string{"cases.json": cScriptCases},
	})

	result, err := New().Run(context.Background(), f.executor(), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictFail {
		t.Fatalf("verdict = %q, want fail (stderr=%q)", result.Verdict, result.Stderr)
	}
	if len(result.Tests) != 3 {
		t.Fatalf("cases = %d, want 3", len(result.Tests))
	}
}

func TestScriptModePassesOnASolution(t *testing.T) {
	f := newFixture(t, testkit.Spec{
		ID: "c-script", Version: "1.0.0", Language: "c",
		Starter: map[string]string{"main.c": cScriptStarter},
		Tests:   map[string]string{"cases.json": cScriptCases},
	})
	if err := os.WriteFile(filepath.Join(f.workspace, "main.c"), []byte(cScriptSolution), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := New().Run(context.Background(), f.executor(), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictPass {
		t.Fatalf("verdict = %q, want pass (stderr=%q stdout=%q)", result.Verdict, result.Stderr, result.Stdout)
	}
}

func TestSuiteModeFailsOnTheStarter(t *testing.T) {
	f := newFixture(t, testkit.Spec{
		ID: "c-suite", Version: "1.0.0", Language: "c",
		Starter: map[string]string{"lib.c": cLibraryStarter},
		Tests:   map[string]string{"test_double.c": cLibrarySuite},
	})

	result, err := New().Run(context.Background(), f.executor(), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictFail {
		t.Fatalf("verdict = %q, want fail", result.Verdict)
	}
	if !result.DetailAvailable {
		t.Fatal("a TAP stream should produce per-test detail")
	}
	if len(result.Failed()) != 1 {
		t.Errorf("failed = %v, want one failing assertion", result.Failed())
	}
}

func TestSuiteModePassesOnASolution(t *testing.T) {
	f := newFixture(t, testkit.Spec{
		ID: "c-suite", Version: "1.0.0", Language: "c",
		Starter: map[string]string{"lib.c": cLibraryStarter},
		Tests:   map[string]string{"test_double.c": cLibrarySuite},
	})
	if err := os.WriteFile(filepath.Join(f.workspace, "lib.c"), []byte(cLibrarySolution), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := New().Run(context.Background(), f.executor(), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictPass {
		t.Fatalf("verdict = %q, want pass (stderr=%q)", result.Verdict, result.Stderr)
	}
}

func TestCompileErrorIsReported(t *testing.T) {
	f := newFixture(t, testkit.Spec{
		ID: "c-script", Version: "1.0.0", Language: "c",
		Starter: map[string]string{"main.c": "int main(void) { this is not C }\n"},
		Tests:   map[string]string{"cases.json": cScriptCases},
	})

	result, err := New().Run(context.Background(), f.executor(), f.input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Verdict != runner.VerdictFail {
		t.Fatalf("verdict = %q, want fail", result.Verdict)
	}
	if result.Stderr == "" {
		t.Error("the compiler diagnostic should be preserved")
	}
}
