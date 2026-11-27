// Package golang implements the Go runner.
//
// It supports both execution models (ADR-011): a suite of `*_test.go` files
// compiled into the user's module, or black-box cases in `cases.json` that run
// the built program and compare its output.
package golang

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

	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/runner/exec"
)

// Runner executes Go challenges.
type Runner struct{}

// New returns a Go runner.
func New() *Runner { return &Runner{} }

// ID is the manifest's runner identifier.
func (r *Runner) ID() string { return "go" }

// installHint is shown before the user invests time, not after a build fails.
const installHint = "install Go 1.21 or newer from https://go.dev/dl/ and make sure `go` is on PATH"

// Probe reports whether the Go toolchain is usable.
func (r *Runner) Probe(ctx context.Context, ex *exec.Executor) runner.Toolchain {
	if !ex.Available("go") {
		return runner.Toolchain{Hint: installHint}
	}
	res, err := ex.Run(ctx, exec.Spec{
		Argv:    []string{"go", "version"},
		Timeout: 15 * time.Second,
	})
	if err != nil || res.ExitCode != 0 {
		return runner.Toolchain{Hint: installHint}
	}
	return runner.Toolchain{Available: true, Version: strings.TrimSpace(res.Stdout)}
}

// Run builds and executes the challenge in the appropriate mode.
func (r *Runner) Run(ctx context.Context, ex *exec.Executor, in runner.Input) (runner.Result, error) {
	work, err := os.MkdirTemp(in.SandboxDir, "pantheon-go-*")
	if err != nil {
		return runner.Result{}, fmt.Errorf("creating a scratch directory: %w", err)
	}
	defer os.RemoveAll(work)

	module := filepath.Join(work, "module")
	if err := runner.CopyTree(in.WorkspaceDir, module); err != nil {
		return runner.Result{}, fmt.Errorf("copying the workspace: %w", err)
	}

	env := []string{
		// No module downloads during a test run: a challenge must be
		// reproducible offline, and a test must not be able to fetch code.
		"GOPROXY=off",
		"GOTOOLCHAIN=local",
		"GOFLAGS=-mod=mod",
		"CGO_ENABLED=0",
	}
	if in.BuildCacheDir != "" {
		if err := os.MkdirAll(in.BuildCacheDir, 0o755); err == nil {
			env = append(env, "GOCACHE="+in.BuildCacheDir)
		}
	}

	if _, ok := runner.FindCaseFile(in.TestsDir); ok {
		return r.runCases(ctx, ex, in, work, module, env)
	}
	return r.runSuite(ctx, ex, in, module, env)
}

// runSuite merges the author's tests into the user's module and runs `go test`.
func (r *Runner) runSuite(ctx context.Context, ex *exec.Executor, in runner.Input, module string, env []string) (runner.Result, error) {
	entries, err := os.ReadDir(in.TestsDir)
	if err != nil {
		return runner.Result{}, err
	}
	merged := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(in.TestsDir, name))
		if err != nil {
			return runner.Result{}, err
		}
		if err := os.WriteFile(filepath.Join(module, name), data, 0o644); err != nil {
			return runner.Result{}, err
		}
		merged++
	}
	if merged == 0 {
		return runner.Result{}, fmt.Errorf(
			"no test suite found: %s contains neither %s files nor %s",
			in.TestsDir, "*_test.go", runner.CasesFile)
	}

	res, err := ex.Run(ctx, exec.Spec{
		Argv:     []string{"go", "test", "-json", "-count=1", "./..."},
		Dir:      module,
		Env:      env,
		Timeout:  in.Timeout,
		MaxBytes: in.MaxBytes,
	})
	if err != nil {
		if errors.Is(err, exec.ErrToolchainMissing) {
			return runner.Result{Verdict: runner.VerdictToolchainMissing}, nil
		}
		return runner.Result{}, err
	}

	result := runner.Result{
		Stdout:    res.Stdout,
		Stderr:    res.Stderr,
		ExitCode:  res.ExitCode,
		Duration:  res.Duration,
		Truncated: res.Truncated,
	}

	outcomes, buildOutput, parsed := parseTestJSON(res.Stdout)
	switch {
	case res.TimedOut:
		result.Verdict = runner.VerdictTimeout
		return result, nil
	case parsed:
		result.Tests = outcomes
		result.DetailAvailable = true
		if res.ExitCode == 0 {
			result.Verdict = runner.VerdictPass
		} else {
			result.Verdict = runner.VerdictFail
		}
		return result, nil
	}

	// No test events: the package did not compile. The compiler's own output is
	// the only useful thing to show, and it is not a test failure list.
	result.Verdict = runner.VerdictFail
	if res.ExitCode == 0 {
		result.Verdict = runner.VerdictPass
	}
	if buildOutput != "" {
		result.Stderr = strings.TrimSpace(buildOutput)
	}
	return result, nil
}

// runCases builds the user's program once and runs it per case.
func (r *Runner) runCases(ctx context.Context, ex *exec.Executor, in runner.Input, work, module string, env []string) (runner.Result, error) {
	casesPath, _ := runner.FindCaseFile(in.TestsDir)
	cases, err := runner.LoadCases(casesPath)
	if err != nil {
		return runner.Result{}, err
	}

	program := runner.BinaryPath(work, "prog")
	build, err := ex.Run(ctx, exec.Spec{
		Argv:     []string{"go", "build", "-o", program, "."},
		Dir:      module,
		Env:      env,
		Timeout:  in.Timeout,
		MaxBytes: in.MaxBytes,
	})
	if err != nil {
		if errors.Is(err, exec.ErrToolchainMissing) {
			return runner.Result{Verdict: runner.VerdictToolchainMissing}, nil
		}
		return runner.Result{}, err
	}
	if build.ExitCode != 0 || build.TimedOut {
		result := runner.SuiteResultFromExit(build, build.Stdout, build.Stderr)
		if build.TimedOut {
			result.Verdict = runner.VerdictTimeout
		} else {
			result.Verdict = runner.VerdictFail
		}
		result.Stderr = strings.TrimSpace(build.Stderr)
		return result, nil
	}

	result := runner.Result{DetailAvailable: true}
	started := time.Now()

	for _, c := range cases {
		timeout := in.Timeout
		if c.TimeoutSeconds > 0 {
			timeout = time.Duration(c.TimeoutSeconds) * time.Second
		}
		res, err := ex.Run(ctx, exec.Spec{
			Argv:     append([]string{program}, c.Args...),
			Dir:      module,
			Env:      env,
			Stdin:    []byte(c.Stdin),
			Timeout:  timeout,
			MaxBytes: in.MaxBytes,
		})
		if err != nil {
			return runner.Result{}, err
		}
		outcome := runner.CompareCase(c, res)
		result.Tests = append(result.Tests, outcome)
		if result.Stdout == "" && outcome.Status == runner.TestFail {
			result.Stdout = res.Stdout
			result.Stderr = res.Stderr
			result.ExitCode = res.ExitCode
		}
	}

	result.Duration = time.Since(started)
	result.Verdict = runner.VerdictPass
	for _, test := range result.Tests {
		if test.Status == runner.TestFail {
			result.Verdict = runner.VerdictFail
			break
		}
	}
	return result, nil
}

// testEvent is the subset of `go test -json` we consume.
type testEvent struct {
	Action  string `json:"Action"`
	Package string `json:"Package"`
	Test    string `json:"Test"`
	Output  string `json:"Output"`
}

// parseTestJSON returns per-test outcomes, the accumulated output (for build
// failures), and whether any test event was seen at all.
func parseTestJSON(stdout string) ([]runner.TestOutcome, string, bool) {
	status := make(map[string]runner.TestStatus)
	var order []string
	var output strings.Builder
	seen := false

	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var event testEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		if event.Output != "" {
			output.WriteString(event.Output)
		}
		if event.Test == "" {
			continue
		}
		switch event.Action {
		case "pass", "fail", "skip":
			name := event.Test
			if event.Package != "" {
				name = shortPackage(event.Package) + "/" + event.Test
			}
			if _, ok := status[name]; !ok {
				order = append(order, name)
			}
			switch event.Action {
			case "pass":
				status[name] = runner.TestPass
			case "fail":
				status[name] = runner.TestFail
			case "skip":
				status[name] = runner.TestSkip
			}
			seen = true
		}
	}

	outcomes := make([]runner.TestOutcome, 0, len(order))
	for _, name := range order {
		outcomes = append(outcomes, runner.TestOutcome{Name: name, Status: status[name]})
	}
	sort.SliceStable(outcomes, func(i, j int) bool { return false }) // keep execution order
	return outcomes, output.String(), seen
}

// shortPackage trims the module path so test names stay readable.
func shortPackage(pkg string) string {
	if i := strings.LastIndex(pkg, "/"); i >= 0 && i+1 < len(pkg) {
		return pkg[i+1:]
	}
	return pkg
}
