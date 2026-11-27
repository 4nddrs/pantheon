// Package runner defines the contract between Core and a language toolchain.
//
// No implementation ships in this phase. The interface exists now because
// retrofitting the execution seam after five runners exist is the expensive
// mistake (ADR-007): every runner must hand process creation to a single
// Executor, never to os/exec directly.
package runner

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"
)

// Verdict is the outcome of one test run.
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

// TestStatus is the outcome of one test in a suite.
type TestStatus string

// Test statuses.
const (
	TestPass TestStatus = "pass"
	TestFail TestStatus = "fail"
	TestSkip TestStatus = "skip"
)

// Toolchain is the result of probing for a language toolchain, before the user
// invests any time.
type Toolchain struct {
	Available bool
	Version   string
	// Hint is an actionable install instruction when Available is false.
	Hint string
}

// Plan is everything the Executor needs. Runners construct it; they never run a
// process themselves.
type Plan struct {
	Argv     []string
	Dir      string
	Env      []string
	Timeout  time.Duration
	MaxBytes int64
}

// TestOutcome is one test in a suite.
type TestOutcome struct {
	Name    string
	Status  TestStatus
	Message string
}

// Result is the uniform shape every runner must produce. The suite-level verdict
// is mandatory; per-test detail is optional but must be all-or-nothing, because a
// partially parsed suite under-reports failures and looks green. See ADR-009.
type Result struct {
	Verdict         Verdict
	Tests           []TestOutcome
	DetailAvailable bool
	Duration        time.Duration
	Stdout          string
	Stderr          string
	ExitCode        int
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

// Input is what a runner receives for one run.
type Input struct {
	WorkspaceDir string
	TestsDir     string
	Language     string
	// Timeout and MaxBytes come from the manifest's validation block.
	Timeout  time.Duration
	MaxBytes int64
}

// Runner is implemented once per language.
type Runner interface {
	// ID is the manifest's runner identifier, e.g. "go".
	ID() string
	// Probe reports whether the toolchain is present. It must have no side
	// effects: it is called before the user starts working.
	Probe(ctx context.Context) Toolchain
	// Prepare builds the execution plan.
	Prepare(ctx context.Context, in Input) (Plan, error)
	// Run executes the plan. Implementations must not use os/exec directly.
	Run(ctx context.Context, plan Plan) (Result, error)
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
