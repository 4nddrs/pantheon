// Package exec is the single place in Pantheon that starts a process.
//
// Every guarantee that matters is implemented here exactly once: a wall-clock
// deadline, a process-group kill that survives a child ignoring SIGTERM, an
// output cap, a working directory, and an environment assembled from an
// allowlist instead of inherited wholesale.
//
// This is not a sandbox, and the package does not pretend to be one. A compiled
// challenge binary runs with the user's privileges and can reach the network and
// the filesystem. What this package guarantees is a bounded blast radius, not
// isolation. See ADR-008.
package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrToolchainMissing is returned when the program to run does not exist.
var ErrToolchainMissing = errors.New("toolchain not found")

// Defaults chosen to be generous enough for a real test suite and small enough
// that a runaway program cannot fill memory.
const (
	DefaultTimeout  = 120 * time.Second
	DefaultMaxBytes = 1 << 20 // 1 MiB per stream
)

// Spec is one process invocation.
type Spec struct {
	Argv     []string
	Dir      string
	Stdin    []byte
	Env      []string // additions or removals ("KEY=" removes) on top of the allowlist
	Timeout  time.Duration
	MaxBytes int64
}

// Result is the outcome of one invocation. TimedOut and Truncated are reported
// separately because each has a different remedy and neither is a plain failure.
type Result struct {
	Stdout    string
	Stderr    string
	ExitCode  int
	TimedOut  bool
	Truncated bool
	Duration  time.Duration
}

// Executor runs processes.
type Executor struct {
	LookPath func(string) (string, error)
	Getenv   func(string) string
	// SandboxDir is used as HOME and TMPDIR so a challenge cannot read the
	// user's dotfiles or write to their real temp directory by accident.
	SandboxDir string
}

// New returns an Executor wired to the real process environment.
func New() *Executor {
	return &Executor{LookPath: exec.LookPath, Getenv: os.Getenv}
}

// Available reports whether a program is on PATH.
func (e *Executor) Available(name string) bool {
	if e == nil || e.LookPath == nil {
		return false
	}
	_, err := e.LookPath(name)
	return err == nil
}

// Run executes one process and never returns before it, or its process group,
// has been terminated.
func (e *Executor) Run(ctx context.Context, spec Spec) (Result, error) {
	if len(spec.Argv) == 0 {
		return Result{}, errors.New("empty argv")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	maxBytes := spec.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	stdout := newLimitedBuffer(maxBytes)
	stderr := newLimitedBuffer(maxBytes)

	cmd := exec.Command(spec.Argv[0], spec.Argv[1:]...)
	cmd.Dir = spec.Dir
	cmd.Env = e.buildEnv(spec.Env)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if len(spec.Stdin) > 0 {
		cmd.Stdin = bytes.NewReader(spec.Stdin)
	}
	setProcAttr(cmd)

	started := time.Now()

	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || os.IsNotExist(err) {
			return Result{Duration: time.Since(started)}, fmt.Errorf("%w: %s", ErrToolchainMissing, spec.Argv[0])
		}
		return Result{Duration: time.Since(started)}, err
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var waitErr error
	timedOut := false

	select {
	case waitErr = <-done:
	case <-timeoutCtx.Done():
		timedOut = true
		// Kill the whole group: a shell script that spawned children would
		// otherwise leave them running after its parent dies.
		_ = killTree(cmd.Process)
		waitErr = <-done
	}

	result := Result{
		Stdout:    stdout.String(),
		Stderr:    stderr.String(),
		TimedOut:  timedOut,
		Truncated: stdout.Truncated() || stderr.Truncated(),
		Duration:  time.Since(started),
		ExitCode:  exitCode(cmd, waitErr),
	}

	if timedOut {
		return result, nil
	}
	if waitErr != nil && result.ExitCode < 0 {
		return result, waitErr
	}
	return result, nil
}

func exitCode(cmd *exec.Cmd, waitErr error) int {
	if cmd.ProcessState != nil {
		if code := cmd.ProcessState.ExitCode(); code >= 0 {
			return code
		}
	}
	if waitErr == nil {
		return 0
	}
	return -1
}

// allowlist is what a challenge may see of the user's environment. Everything
// else — tokens, SSH agent sockets, cloud credentials, CI secrets — is dropped
// on purpose. That single decision prevents the most likely real incident.
var allowlist = []string{
	"PATH",
	"LANG",
	"LC_ALL",
	"TZ",
	// Windows needs these to resolve DLLs and create temporary files.
	"SYSTEMROOT",
	"SystemRoot",
	"USERPROFILE",
	"COMSPEC",
	"TEMP",
	"TMP",
}

func (e *Executor) buildEnv(extra []string) []string {
	getenv := os.Getenv
	if e != nil && e.Getenv != nil {
		getenv = e.Getenv
	}

	values := make(map[string]string, len(allowlist)+len(extra))
	for _, key := range allowlist {
		if value := getenv(key); value != "" {
			values[key] = value
		}
	}

	// Redirect the "home" and temporary directories into the sandbox so a
	// challenge writing to ~ or $TMPDIR does not touch the user's real ones.
	if sandbox := e.sandboxDir(); sandbox != "" {
		values["HOME"] = sandbox
		values["TMPDIR"] = sandbox
		values["TEMP"] = sandbox
		values["TMP"] = sandbox
		if _, ok := values["PATH"]; !ok {
			values["PATH"] = "/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
		}
	}

	for _, entry := range extra {
		key, value, found := strings.Cut(entry, "=")
		if !found {
			continue
		}
		if value == "" {
			delete(values, key)
			continue
		}
		values[key] = value
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	env := make([]string, 0, len(keys))
	for _, key := range keys {
		env = append(env, key+"="+values[key])
	}
	return env
}

func (e *Executor) sandboxDir() string {
	if e == nil {
		return ""
	}
	return e.SandboxDir
}

// limitedBuffer captures at most limit bytes and records that more arrived.
// Silently truncating would turn "the build printed 40 MB" into an unexplained
// missing error message.
type limitedBuffer struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int64
	truncated bool
}

func newLimitedBuffer(limit int64) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	remaining := l.limit - int64(l.buf.Len())
	if remaining <= 0 {
		l.truncated = true
		return len(p), nil // swallow: the writer is a process pipe
	}
	if int64(len(p)) > remaining {
		l.truncated = true
		l.buf.Write(p[:remaining])
		return len(p), nil
	}
	l.buf.Write(p)
	return len(p), nil
}

func (l *limitedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func (l *limitedBuffer) Truncated() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.truncated
}

var _ io.Writer = (*limitedBuffer)(nil)
