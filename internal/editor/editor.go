// Package editor launches the user's editor.
//
// This is one of two places outside internal/runner/exec allowed to start a
// process, and it does so differently on purpose: the editor is a trusted binary
// the user chose, it inherits the real environment (an editor needs the user's
// whole setup to be usable), it has no timeout, and it is attached to the terminal
// rather than captured.
//
// Challenge code never passes through here.
package editor

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Spec is a resolved editor invocation.
type Spec struct {
	// Command is the editor command, possibly with arguments ("code --wait").
	Command string
	// Dir is the workspace to open.
	Dir string
}

// Command builds the process without running it, so a caller can hand the
// terminal to it (Bubble Tea does this with tea.ExecProcess) instead of capturing
// its output.
func Command(spec Spec) (*exec.Cmd, error) {
	command := strings.TrimSpace(spec.Command)
	if command == "" {
		return nil, fmt.Errorf("no editor configured")
	}
	if spec.Dir == "" {
		return nil, fmt.Errorf("no directory to open")
	}

	fields := strings.Fields(command)
	argv := append(fields, spec.Dir)

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = spec.Dir
	return cmd, nil
}

// Options describes one launch for Interactive.
type Options struct {
	Spec
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Interactive runs the editor and waits for it to exit.
func Interactive(ctx context.Context, opts Options) error {
	cmd, err := Command(opts.Spec)
	if err != nil {
		return err
	}

	cmd = exec.CommandContext(ctx, cmd.Path, cmd.Args[1:]...)
	cmd.Dir = opts.Spec.Dir
	cmd.Stdin = orReader(opts.Stdin)
	cmd.Stdout = orWriter(opts.Stdout)
	cmd.Stderr = orWriter(opts.Stderr)

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("opening %s: %w", strings.Fields(opts.Spec.Command)[0], err)
	}
	return nil
}

func orReader(value io.Reader) io.Reader {
	if value != nil {
		return value
	}
	return os.Stdin
}

func orWriter(value io.Writer) io.Writer {
	if value != nil {
		return value
	}
	return os.Stdout
}
