// Package editor launches the user's editor.
//
// This is the one place outside internal/runner/exec that starts a process, and
// it does so deliberately differently: the editor is a trusted binary the user
// chose, it inherits the real environment (an editor needs the user's whole
// setup to be usable), it has no timeout, and it is attached to the terminal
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

// Options describes one launch.
type Options struct {
	// Command is the editor command, possibly with arguments ("code --wait").
	Command string
	// Dir is the workspace to open.
	Dir    string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Open runs the editor and waits for it to exit.
func Open(ctx context.Context, opts Options) error {
	command := strings.TrimSpace(opts.Command)
	if command == "" {
		return fmt.Errorf("no editor configured")
	}

	fields := strings.Fields(command)
	argv := append(fields, opts.Dir)

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = opts.Dir
	cmd.Stdin = orReader(opts.Stdin)
	cmd.Stdout = orWriter(opts.Stdout)
	cmd.Stderr = orWriter(opts.Stderr)

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("opening %s: %w", fields[0], err)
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
