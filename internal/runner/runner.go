// Package runner defines how Core turns a challenge plus a user's code into a
// pass/fail verdict.
//
// Two execution models are supported, and which one applies is decided by the
// content of the challenge's test tree rather than by a manifest field, so the
// published specification does not need a version bump to gain the second model
// (ADR-011).
//
//   - Suite mode: the author ships a test program (`*_test.go`, `*.c`). Core
//     builds and runs it; the suite reports its own detail.
//   - Script mode: the author ships input/expected-output cases in
//     `cases.json`. Core builds the user's program and runs it once per case.
//
// Script mode is the better fit for the content direction — small, self-contained
// programs — and it is language-neutral, which is why it exists alongside the
// suite model that the first challenges already use.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/4nddrs/pantheon/internal/runner/exec"
)

// Verdict is the outcome of one run.
type Verdict string

// Verdicts. Timeout and toolchain problems are distinct from a failing suite
// because each has a different remedy and must never be rendered as "fail".
const (
	VerdictPass             Verdict = "pass"
	VerdictFail             Verdict = "fail"
	VerdictError            Verdict = "error"
	VerdictTimeout          Verdict = "timeout"
	VerdictToolchainMissing Verdict = "toolchain_missing"
)

// TestStatus is the outcome of one test or case.
type TestStatus string

// Test statuses.
const (
	TestPass TestStatus = "pass"
	TestFail TestStatus = "fail"
	TestSkip TestStatus = "skip"
)

// CasesFile is the file that switches a tests directory into script mode.
const CasesFile = "cases.json"

// Toolchain is the result of probing for a language toolchain.
type Toolchain struct {
	Available bool
	Version   string
	// Hint is an actionable install instruction when Available is false.
	Hint string
}

// TestOutcome is one test or one case.
type TestOutcome struct {
	Name    string
	Status  TestStatus
	Message string
}

// Result is the uniform shape every runner produces. The suite-level verdict is
// mandatory; per-test detail is optional but must be all-or-nothing, because a
// partially parsed suite under-reports failures and reads as green (ADR-009).
type Result struct {
	Verdict         Verdict
	Tests           []TestOutcome
	DetailAvailable bool
	Duration        time.Duration
	Stdout          string
	Stderr          string
	ExitCode        int
	Truncated       bool
}

// Counts returns pass/fail totals and whether they are meaningful.
func (r Result) Counts() (passed, failed int, known bool) {
	if !r.DetailAvailable {
		return 0, 0, false
	}
	for _, test := range r.Tests {
		switch test.Status {
		case TestPass:
			passed++
		case TestFail:
			failed++
		}
	}
	return passed, failed, true
}

// Failed returns the names of failing tests, for the summary line.
func (r Result) Failed() []string {
	var names []string
	for _, test := range r.Tests {
		if test.Status == TestFail {
			names = append(names, test.Name)
		}
	}
	return names
}

// Input is everything a runner needs for one run.
type Input struct {
	WorkspaceDir string
	TestsDir     string
	Language     string
	Timeout      time.Duration
	MaxBytes     int64
	// BuildCacheDir is where a runner may keep a compiler cache. It lives in
	// Pantheon's cache directory, never inside the user's workspace.
	BuildCacheDir string
	// SandboxDir is HOME and TMPDIR for every child process.
	SandboxDir string
}

// Runner is implemented once per language.
type Runner interface {
	// ID is the manifest's runner identifier, e.g. "go".
	ID() string
	// Probe reports whether the toolchain is present. It must have no side
	// effects that touch the user's workspace: it runs before they start working.
	Probe(ctx context.Context, ex *exec.Executor) Toolchain
	// Run builds, executes and normalises. It owns temporary directories and
	// removes them before returning.
	Run(ctx context.Context, ex *exec.Executor, in Input) (Result, error)
}

// Case is one black-box test: run the program with Stdin and compare.
type Case struct {
	Name string   `json:"name"`
	Args []string `json:"args,omitempty"`
	// Stdin is written verbatim to the process.
	Stdin string `json:"stdin,omitempty"`
	// ExpectedStdout is compared after NormalizeOutput.
	ExpectedStdout string `json:"expected_stdout"`
	// ExpectedExitCode defaults to 0.
	ExpectedExitCode int `json:"expected_exit_code,omitempty"`
	// TimeoutSeconds overrides the challenge timeout for this case.
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
}

// casesFile is the on-disk shape of cases.json.
type casesFile struct {
	Cases []Case `json:"cases"`
}

// LoadCases reads and validates a cases.json file.
func LoadCases(path string) ([]Case, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file casesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(file.Cases) == 0 {
		return nil, fmt.Errorf("%s: contains no cases", path)
	}
	for i, c := range file.Cases {
		if strings.TrimSpace(c.Name) == "" {
			return nil, fmt.Errorf("%s: case %d has no name", path, i)
		}
		if c.TimeoutSeconds < 0 {
			return nil, fmt.Errorf("%s: case %q has a negative timeout", path, c.Name)
		}
	}
	return file.Cases, nil
}

// NormalizeOutput makes comparison about behaviour rather than trailing
// whitespace: carriage returns are dropped, trailing spaces on each line are
// trimmed, and the result ends with exactly one newline.
//
// Being strict about "exactly what printf produced" would fail a correct program
// on a stray newline, which teaches the wrong lesson.
func NormalizeOutput(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	s = strings.Join(lines, "\n")
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return ""
	}
	return s + "\n"
}

// CompareCase judges one case outcome.
func CompareCase(c Case, res exec.Result) TestOutcome {
	outcome := TestOutcome{Name: c.Name, Status: TestPass}

	if res.TimedOut {
		outcome.Status = TestFail
		outcome.Message = fmt.Sprintf("timed out after %s", res.Duration.Round(time.Millisecond))
		return outcome
	}

	expectedCode := c.ExpectedExitCode
	if res.ExitCode != expectedCode {
		outcome.Status = TestFail
		outcome.Message = fmt.Sprintf("exit code %d, want %d", res.ExitCode, expectedCode)
	}

	got := NormalizeOutput(res.Stdout)
	want := NormalizeOutput(c.ExpectedStdout)
	if got != want {
		outcome.Status = TestFail
		if outcome.Message != "" {
			outcome.Message += "; "
		}
		outcome.Message += describeStdoutDiff(want, got)
	}
	return outcome
}

// describeStdoutDiff reports the first differing line, which is almost always the
// one that explains the bug.
func describeStdoutDiff(want, got string) string {
	if want == got {
		return "output matched"
	}
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	for i := 0; i < len(wantLines) || i < len(gotLines); i++ {
		var w, g string
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if w != g {
			return fmt.Sprintf("line %d: want %q, got %q", i+1, truncate(w, 120), truncate(g, 120))
		}
	}
	return "output differs"
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// SuiteResultFromExit turns a finished suite process into a verdict. Used by
// runners that have no structured output to parse.
func SuiteResultFromExit(res exec.Result, stdout, stderr string) Result {
	result := Result{
		Stdout:    stdout,
		Stderr:    stderr,
		ExitCode:  res.ExitCode,
		Duration:  res.Duration,
		Truncated: res.Truncated,
	}
	switch {
	case res.TimedOut:
		result.Verdict = VerdictTimeout
	case res.ExitCode == 0:
		result.Verdict = VerdictPass
	default:
		result.Verdict = VerdictFail
	}
	return result
}

// ErrNotImplemented is returned by callers that need execution before any runner
// exists.
var ErrNotImplemented = errors.New("test execution is not implemented yet")

// Registry maps a runner identifier to its implementation.
type Registry struct {
	runners map[string]Runner
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{runners: make(map[string]Runner)} }

// Register adds a runner. Registering the same id twice is an error rather than
// a silent override, because which runner executes a challenge must be
// unambiguous.
func (r *Registry) Register(runner Runner) error {
	id := runner.ID()
	if id == "" {
		return errors.New("runner has an empty id")
	}
	if _, exists := r.runners[id]; exists {
		return fmt.Errorf("runner %q is already registered", id)
	}
	r.runners[id] = runner
	return nil
}

// Lookup returns the runner for a language.
func (r *Registry) Lookup(id string) (Runner, bool) {
	runner, ok := r.runners[id]
	return runner, ok
}

// IDs lists registered runner identifiers in sorted order.
func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.runners))
	for id := range r.runners {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// FindCaseFile returns the cases.json path inside a tests directory, if present.
func FindCaseFile(testsDir string) (string, bool) {
	path := filepath.Join(testsDir, CasesFile)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", false
	}
	return path, true
}

// CopyTree copies a directory tree, preserving the executable bit and refusing
// symlinks. It is the only copy implementation runners use, so the "no symlinks"
// rule has one enforcement point.
func CopyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		switch {
		case info.IsDir():
			return os.MkdirAll(target, 0o755)
		case info.Mode()&os.ModeSymlink != 0:
			return fmt.Errorf("%s: symlinks are not copied", rel)
		case info.Mode().IsRegular():
			return copyFile(path, target, info.Mode().Perm())
		default:
			return fmt.Errorf("%s: unsupported file type", rel)
		}
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if mode&0o111 != 0 {
		mode = 0o755
	} else {
		mode = 0o644
	}
	return os.WriteFile(dst, data, mode)
}
