// Package crunner implements the C runner.
//
// Two conventions, matching ADR-011:
//
//   - Script mode (`cases.json` present): every `.c` file in the workspace is
//     compiled into one program, then run once per case.
//   - Suite mode: the author's `tests/*.c` provides `main()` and is linked with
//     the user's files. This means a suite-style C challenge is library-shaped:
//     the starter must not define `main` itself, or linking fails with a
//     duplicate-symbol error. That is stated in CONTRIBUTING rather than guessed
//     around.
package crunner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/runner/exec"
)

// Runner executes C challenges.
type Runner struct{}

// New returns a C runner.
func New() *Runner { return &Runner{} }

// ID is the manifest's runner identifier.
func (r *Runner) ID() string { return "c" }

const installHint = "install a C compiler (Xcode Command Line Tools on macOS, `build-essential` on Debian) so `cc` is on PATH"

// compileFlags are fixed rather than read from the challenge: the manifest is
// declarative and must not carry build commands (ADR-004).
var compileFlags = []string{"-std=c11", "-O1", "-Wall", "-Wextra"}

// Probe reports whether a C compiler is usable.
func (r *Runner) Probe(ctx context.Context, ex *exec.Executor) runner.Toolchain {
	compiler := r.compiler(ex)
	if compiler == "" {
		return runner.Toolchain{Hint: installHint}
	}
	res, err := ex.Run(ctx, exec.Spec{
		Argv:    []string{compiler, "--version"},
		Timeout: 15 * time.Second,
	})
	if err != nil || res.ExitCode != 0 {
		return runner.Toolchain{Hint: installHint}
	}
	line := res.Stdout
	if i := strings.IndexByte(line, '\n'); i > 0 {
		line = line[:i]
	}
	return runner.Toolchain{Available: true, Version: strings.TrimSpace(line)}
}

func (r *Runner) compiler(ex *exec.Executor) string {
	for _, candidate := range []string{"cc", "gcc", "clang"} {
		if ex.Available(candidate) {
			return candidate
		}
	}
	return ""
}

// Run builds and executes the challenge in the appropriate mode.
func (r *Runner) Run(ctx context.Context, ex *exec.Executor, in runner.Input) (runner.Result, error) {
	compiler := r.compiler(ex)
	if compiler == "" {
		return runner.Result{Verdict: runner.VerdictToolchainMissing, Stderr: installHint}, nil
	}

	work, err := os.MkdirTemp(in.SandboxDir, "pantheon-c-*")
	if err != nil {
		return runner.Result{}, fmt.Errorf("creating a scratch directory: %w", err)
	}
	defer os.RemoveAll(work)

	if _, ok := runner.FindCaseFile(in.TestsDir); ok {
		return r.runCases(ctx, ex, in, work, compiler)
	}
	return r.runSuite(ctx, ex, in, work, compiler)
}

func (r *Runner) runCases(ctx context.Context, ex *exec.Executor, in runner.Input, work, compiler string) (runner.Result, error) {
	casesPath, _ := runner.FindCaseFile(in.TestsDir)
	cases, err := runner.LoadCases(casesPath)
	if err != nil {
		return runner.Result{}, err
	}

	sources, err := cSources(in.WorkspaceDir)
	if err != nil {
		return runner.Result{}, err
	}
	if len(sources) == 0 {
		return runner.Result{}, fmt.Errorf("no .c files found in %s", in.WorkspaceDir)
	}

	program := runner.BinaryPath(work, "prog")
	build, err := r.compile(ctx, ex, in, compiler, sources, program)
	if err != nil {
		if errors.Is(err, exec.ErrToolchainMissing) {
			return runner.Result{Verdict: runner.VerdictToolchainMissing, Stderr: installHint}, nil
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
			Dir:      work,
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

func (r *Runner) runSuite(ctx context.Context, ex *exec.Executor, in runner.Input, work, compiler string) (runner.Result, error) {
	workspaceSources, err := cSources(in.WorkspaceDir)
	if err != nil {
		return runner.Result{}, err
	}
	testSources, err := cSources(in.TestsDir)
	if err != nil {
		return runner.Result{}, err
	}
	if len(testSources) == 0 {
		return runner.Result{}, fmt.Errorf(
			"%s contains neither .c files nor %s", in.TestsDir, runner.CasesFile)
	}

	// Copy everything into the scratch directory so the build never writes a
	// .o file next to the user's code.
	merged := filepath.Join(work, "merged")
	if err := os.MkdirAll(merged, 0o755); err != nil {
		return runner.Result{}, err
	}
	if err := runner.CopyTree(in.WorkspaceDir, merged); err != nil {
		return runner.Result{}, err
	}

	sources := append([]string{}, workspaceSources...)
	for _, testFile := range testSources {
		data, err := os.ReadFile(testFile)
		if err != nil {
			return runner.Result{}, err
		}
		target := filepath.Join(merged, filepath.Base(testFile))
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return runner.Result{}, err
		}
	}
	// Re-derive the list from the merged tree so duplicates by basename collapse
	// deterministically.
	sources, err = cSources(merged)
	if err != nil {
		return runner.Result{}, err
	}

	suiteBinary := runner.BinaryPath(work, "suite")
	build, err := r.compile(ctx, ex, in, compiler, sources, suiteBinary)
	if err != nil {
		if errors.Is(err, exec.ErrToolchainMissing) {
			return runner.Result{Verdict: runner.VerdictToolchainMissing, Stderr: installHint}, nil
		}
		return runner.Result{}, err
	}
	if build.ExitCode != 0 || build.TimedOut {
		result := runner.SuiteResultFromExit(build, build.Stdout, build.Stderr)
		result.Verdict = runner.VerdictFail
		if build.TimedOut {
			result.Verdict = runner.VerdictTimeout
		}
		result.Stderr = strings.TrimSpace(build.Stderr)
		return result, nil
	}

	res, err := ex.Run(ctx, exec.Spec{
		Argv:     []string{suiteBinary},
		Dir:      merged,
		Timeout:  in.Timeout,
		MaxBytes: in.MaxBytes,
	})
	if err != nil {
		return runner.Result{}, err
	}

	result := runner.SuiteResultFromExit(res, res.Stdout, res.Stderr)
	outcomes, ok := parseTAP(res.Stdout)
	if ok {
		result.Tests = outcomes
		result.DetailAvailable = true
		if res.ExitCode == 0 {
			result.Verdict = runner.VerdictPass
		} else {
			result.Verdict = runner.VerdictFail
		}
	}
	return result, nil
}

func (r *Runner) compile(ctx context.Context, ex *exec.Executor, in runner.Input, compiler string, sources []string, output string) (exec.Result, error) {
	argv := []string{compiler}
	argv = append(argv, compileFlags...)
	argv = append(argv, "-I", in.WorkspaceDir, "-o", output)
	argv = append(argv, sources...)
	argv = append(argv, "-lm")

	return ex.Run(ctx, exec.Spec{
		Argv:     argv,
		Dir:      in.WorkspaceDir,
		Timeout:  in.Timeout,
		MaxBytes: in.MaxBytes,
	})
}

// cSources returns every .c file under dir, sorted for a deterministic build.
func cSources(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".c") {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// parseTAP extracts per-test outcomes from a TAP stream. Detail is all-or-nothing:
// a partial parse would hide failures and read as green (ADR-009).
func parseTAP(output string) ([]runner.TestOutcome, bool) {
	var outcomes []runner.TestOutcome
	seen := false

	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "ok "):
			outcomes = append(outcomes, runner.TestOutcome{Name: tapName(line), Status: runner.TestPass})
			seen = true
		case strings.HasPrefix(line, "not ok "):
			outcomes = append(outcomes, runner.TestOutcome{Name: tapName(line), Status: runner.TestFail})
			seen = true
		}
	}
	return outcomes, seen
}

func tapName(line string) string {
	fields := strings.SplitN(line, " ", 3)
	if len(fields) < 2 {
		return line
	}
	number := fields[1]
	name := ""
	if len(fields) == 3 {
		name = strings.TrimPrefix(fields[2], "- ")
	}
	if name == "" {
		if n, err := strconv.Atoi(number); err == nil {
			return fmt.Sprintf("test %d", n)
		}
		return number
	}
	return name
}
