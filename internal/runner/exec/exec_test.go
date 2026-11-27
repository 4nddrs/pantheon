package exec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// skipUnlessPOSIX marks tests that drive sh(1). Windows has no equivalent, and
// rewriting them around cmd.exe would test a different program.
func skipUnlessPOSIX(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("drives a POSIX shell; Windows is untested for execution")
	}
}

func newExecutor(t *testing.T) *Executor {
	t.Helper()
	skipUnlessPOSIX(t)
	sandbox := t.TempDir()
	ex := New()
	ex.SandboxDir = sandbox
	return ex
}

func TestRunCapturesExitCodeAndStreams(t *testing.T) {
	ex := newExecutor(t)
	res, err := ex.Run(context.Background(), Spec{
		Argv:    []string{"sh", "-c", "echo out; echo err >&2; exit 3"},
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.ExitCode != 3 {
		t.Errorf("exit code = %d, want 3", res.ExitCode)
	}
	if strings.TrimSpace(res.Stdout) != "out" {
		t.Errorf("stdout = %q", res.Stdout)
	}
	if strings.TrimSpace(res.Stderr) != "err" {
		t.Errorf("stderr = %q", res.Stderr)
	}
	if res.TimedOut {
		t.Error("TimedOut should be false")
	}
}

func TestTimeoutKillsTheWholeProcessGroup(t *testing.T) {
	ex := newExecutor(t)

	started := time.Now()
	res, err := ex.Run(context.Background(), Spec{
		// The shell ignores SIGTERM and spawns a child that also sleeps: killing
		// only the parent would leave the child behind and the pipe open.
		Argv:    []string{"sh", "-c", "trap '' TERM; sleep 30 & sleep 30; wait"},
		Timeout: 300 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.TimedOut {
		t.Fatal("TimedOut should be true")
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("the process group was not killed promptly: %s", elapsed)
	}
}

func TestOutputIsCappedAndReported(t *testing.T) {
	ex := newExecutor(t)
	res, err := ex.Run(context.Background(), Spec{
		Argv:     []string{"sh", "-c", "for i in $(seq 1 5000); do echo 0123456789; done"},
		Timeout:  10 * time.Second,
		MaxBytes: 512,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Stdout) != 512 {
		t.Errorf("captured %d bytes, want exactly the 512 byte cap", len(res.Stdout))
	}
	if !res.Truncated {
		t.Error("Truncated should be true: silent truncation hides the error that mattered")
	}
}

func TestEnvironmentIsAllowlisted(t *testing.T) {
	t.Setenv("PANTHEON_TEST_SECRET", "hunter2")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "also-secret")

	ex := newExecutor(t)
	res, err := ex.Run(context.Background(), Spec{
		Argv:    []string{"sh", "-c", "echo \"[${PANTHEON_TEST_SECRET:-absent}][${AWS_SECRET_ACCESS_KEY:-absent}][${PATH:+path-present}]\""},
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := strings.TrimSpace(res.Stdout)
	if got != "[absent][absent][path-present]" {
		t.Fatalf("child environment = %s, want secrets stripped and PATH kept", got)
	}
}

func TestHomeAndTempAreRedirected(t *testing.T) {
	ex := newExecutor(t)
	res, err := ex.Run(context.Background(), Spec{
		Argv:    []string{"sh", "-c", "echo $HOME"},
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.TrimSpace(res.Stdout) != ex.SandboxDir {
		t.Errorf("HOME = %q, want the sandbox %q", strings.TrimSpace(res.Stdout), ex.SandboxDir)
	}
}

func TestCallerCanAddEnvironment(t *testing.T) {
	ex := newExecutor(t)
	res, err := ex.Run(context.Background(), Spec{
		Argv:    []string{"sh", "-c", "echo $PANTHEON_EXTRA"},
		Env:     []string{"PANTHEON_EXTRA=added"},
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.TrimSpace(res.Stdout) != "added" {
		t.Errorf("stdout = %q, want the caller-supplied value", res.Stdout)
	}
}

func TestMissingToolchainIsDistinguishable(t *testing.T) {
	ex := newExecutor(t)
	_, err := ex.Run(context.Background(), Spec{
		Argv:    []string{"pantheon-definitely-not-installed"},
		Timeout: 5 * time.Second,
	})
	if !errors.Is(err, ErrToolchainMissing) {
		t.Fatalf("err = %v, want ErrToolchainMissing", err)
	}
}

func TestStdinIsDelivered(t *testing.T) {
	ex := newExecutor(t)
	res, err := ex.Run(context.Background(), Spec{
		Argv:    []string{"cat"},
		Stdin:   []byte("hello stdin"),
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Stdout != "hello stdin" {
		t.Errorf("stdout = %q", res.Stdout)
	}
}

func TestWorkingDirectoryIsHonoured(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	ex := newExecutor(t)
	res, err := ex.Run(context.Background(), Spec{
		Argv:    []string{"cat", "marker.txt"},
		Dir:     dir,
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("exit = %d, stderr = %q", res.ExitCode, res.Stderr)
	}
}
