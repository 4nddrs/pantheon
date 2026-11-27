// Package cli is Pantheon's command surface: flag parsing, verb dispatch, and
// human-facing output. It owns no domain rules and starts no processes.
//
// Non-interactive verbs write plain, pipe-safe text and never construct a TUI
// program. Bootstrap and teardown of shared services live in one place so every
// command behaves the same way on a broken installation.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/4nddrs/pantheon/internal/app"
	"github.com/4nddrs/pantheon/internal/buildinfo"
	"github.com/4nddrs/pantheon/internal/config"
	"github.com/4nddrs/pantheon/internal/paths"
	"github.com/4nddrs/pantheon/internal/ui"
)

// Exit codes. A distinct code for "not implemented yet" keeps scripts honest:
// they can tell "this failed" from "this does not exist in your build".
const (
	ExitOK      = 0
	ExitFailure = 1
	// ExitNotImplemented is distinct from ExitFailure so a script can tell "this
	// build cannot do that yet" from "this broke".
	ExitNotImplemented = 3
)

// Context carries the process-level dependencies of the command tree, so the
// whole CLI can be exercised without touching real streams.
type Context struct {
	Out      io.Writer
	Err      io.Writer
	In       io.Reader
	Getenv   func(string) string
	LookPath func(string) (string, error)
	// NewApp builds the runtime. Injectable so tests can substitute a temporary
	// installation without environment gymnastics.
	NewApp func() (*app.App, error)
	// IsTerminal reports whether Out is interactive.
	IsTerminal bool
}

// DefaultContext wires the real process streams.
//
// IsTerminal is resolved here, once, because it is a property of the process
// rather than of a command: the interface, the editor launch and the consent
// prompt all read it. Leaving it unset made `pantheon` print the pipe summary in a
// terminal and stopped `pantheon start` from opening an editor.
func DefaultContext() *Context {
	return contextFor(os.Stdout, os.Stderr, os.Stdin, ui.IsTerminal(os.Stdout))
}

// contextFor builds a context from explicit streams. The terminal flag is a
// parameter so both branches are testable without allocating a pty.
func contextFor(out io.Writer, errOut io.Writer, in io.Reader, isTerminal bool) *Context {
	return &Context{
		Out:        out,
		Err:        errOut,
		In:         in,
		Getenv:     os.Getenv,
		LookPath:   func(name string) (string, error) { return exec.LookPath(name) },
		NewApp:     app.New,
		IsTerminal: isTerminal,
	}
}

// exitError carries a non-zero code through cobra, which otherwise only knows
// about "an error happened".
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

func withCode(code int, err error) error { return &exitError{code: code, err: err} }

// reportedError signals a non-zero exit for a condition the command has already
// explained in full. Execute prints nothing for it, which avoids the classic
// "friendly advice followed by a line of raw error" double message.
type reportedError struct{ code int }

func (e *reportedError) Error() string { return "" }

// notImplemented builds the standard "component has not landed" error.
func notImplemented(command, needs string) error {
	return withCode(ExitNotImplemented, app.NotImplemented(command, needs))
}

// Execute runs the command tree and returns a process exit code. It never calls
// os.Exit, which is what makes the CLI testable.
func Execute(args []string, ctx *Context) int {
	if ctx == nil {
		ctx = DefaultContext()
	}

	root := NewRoot(ctx)
	root.SetArgs(args)

	if err := root.Execute(); err != nil {
		var reported *reportedError
		if errors.As(err, &reported) {
			return reported.code
		}

		fmt.Fprintf(ctx.Err, "%s\n", ctx.errorLine(err))

		var coded *exitError
		if errors.As(err, &coded) {
			return coded.code
		}
		return ExitFailure
	}
	return ExitOK
}

// errorLine renders an error for the user. An empty message means the command
// already explained itself.
func (c *Context) errorLine(err error) string {
	if err.Error() == "" {
		return ""
	}
	return "pantheon: " + err.Error()
}

// NewRoot builds the command tree.
func NewRoot(ctx *Context) *cobra.Command {
	theme := ui.NewThemeProfile(themeName(ctx), ui.DetectProfile(ctx.Getenv, ctx.IsTerminal))

	root := &cobra.Command{
		Use:   "pantheon",
		Short: "A terminal playground for people who program for the love of it",
		Long: `Pantheon is a terminal-first playground for people who program because they
enjoy programming. It is not a productivity tool, an interview platform, or an
AI agent.

It presents programming challenges, gives you a workspace you open in your own
editor, runs the challenge's tests with your own toolchain, and records what you
did locally.`,
		Version:       buildinfo.Short(),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWelcome(cmd, ctx, theme)
		},
	}
	root.SetOut(ctx.Out)
	root.SetErr(ctx.Err)
	root.SetIn(ctx.In)

	root.AddCommand(
		newVersionCommand(ctx),
		newConfigCommand(ctx),
		newExploreCommand(ctx),
		newHistoryCommand(ctx),
		newTodayCommand(ctx),
		newStartCommand(ctx),
		newTestCommand(ctx),
		newSyncCommand(ctx),
		newCacheCommand(ctx),
	)
	return root
}

// themeName reads the theme without opening storage, so even the help screen
// respects the user's configuration. A broken configuration must never prevent
// `pantheon help` from working, hence the silent fallback.
func themeName(ctx *Context) string {
	resolved, err := paths.Resolve()
	if err != nil {
		return config.DefaultTheme
	}
	loaded, err := config.Load(resolved.ConfigFile())
	if err != nil {
		return config.DefaultTheme
	}
	return loaded.Config.Theme
}
