package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/4nddrs/pantheon/internal/app"
	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/ui"
)

func newTestCommand(ctx *Context) *cobra.Command {
	var asJSON bool
	var dir string
	var assumeYes bool

	cmd := &cobra.Command{
		Use:   "test",
		Short: "Run the challenge tests against your workspace",
		Long: `Run the pinned challenge's test suite against your code, using your own toolchain.

The suite comes from the cached package, not from your workspace, so editing test
files cannot weaken the result. Results are recorded locally, including failures.

Before the first run of a challenge version, Pantheon names the challenge, its
author, and what will happen, and asks. Use --yes when there is no terminal to ask
on. Consent is per version: new content asks again.

The challenge code runs with your privileges on your machine. Pantheon bounds the
time and output; it does not sandbox. See docs/adr/ADR-008 and ADR-014.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			target := dir
			if target == "" {
				target, err = os.Getwd()
				if err != nil {
					return err
				}
			}

			report, err := runtime.Test(cmd.Context(), target)
			if err != nil {
				var required *app.ConsentRequiredError
				if !errors.As(err, &required) {
					return err
				}

				accepted, consentErr := grantConsent(cmd, ctx, runtime, required, assumeYes)
				if consentErr != nil {
					return consentErr
				}
				if !accepted {
					return &reportedError{code: ExitFailure}
				}

				if report, err = runtime.Test(cmd.Context(), target); err != nil {
					return err
				}
			}

			if asJSON {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				if err := encoder.Encode(struct {
					Workspace string           `json:"workspace"`
					Challenge string           `json:"challenge"`
					Version   string           `json:"challenge_version"`
					Language  string           `json:"language"`
					Result    runner.Result    `json:"result"`
					Toolchain runner.Toolchain `json:"toolchain"`
				}{report.Workspace, report.Challenge, report.Version, report.Language,
					report.Result, report.Toolchain}); err != nil {
					return err
				}
			} else {
				renderResult(cmd, runtime.Theme, report.Challenge, report.Version, report.Language,
					report.Result, report.Toolchain)
			}

			// A failing suite is a normal outcome, not a crash: exit 1 so scripts
			// can branch, but print nothing extra. The contract is identical with
			// and without --json; an earlier version returned 0 for JSON output,
			// which quietly told every script the suite had passed.
			if report.Result.Verdict != runner.VerdictPass {
				return &reportedError{code: ExitFailure}
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the normalized result as JSON")
	cmd.Flags().StringVar(&dir, "workspace", "", "workspace directory (default: current directory)")
	cmd.Flags().BoolVar(&assumeYes, "yes", false,
		"accept running this challenge version without asking (required when there is no terminal)")
	return cmd
}

// grantConsent explains what is about to run and records acceptance. It returns
// false when the user declined or could not be asked; the caller then exits 1
// without running anything.
//
// Everything here goes to stderr: stdout carries the result (and, with --json,
// only JSON), so a prompt must never appear there.
func grantConsent(cmd *cobra.Command, ctx *Context, runtime *app.App,
	required *app.ConsentRequiredError, assumeYes bool) (bool, error) {

	out := cmd.ErrOrStderr()
	printConsentNotice(cmd, runtime.Theme, required)

	accept := func() (bool, error) {
		if err := runtime.AcceptConsent(cmd.Context(), required.Challenge, required.Version); err != nil {
			return false, err
		}
		fmt.Fprintln(out, runtime.Theme.Muted("accepted: this version will not ask again"))
		return true, nil
	}

	if assumeYes {
		return accept()
	}

	if !ctx.IsTerminal {
		fmt.Fprintf(out, "\n%s\n", runtime.Theme.Muted(
			"To accept, run `pantheon test --yes`, or run this command in a terminal."))
		return false, nil
	}

	fmt.Fprintf(out, "\n%s ", runtime.Theme.Accent("run it? [y/N]"))
	answer, err := readAnswer(ctx.In)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}

	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return accept()
	default:
		fmt.Fprintln(out, runtime.Theme.Muted("cancelled: nothing was run"))
		return false, nil
	}
}

// printConsentNotice is the fixed text of ADR-014. It names the challenge, the
// version, the author, what will happen, and what Pantheon does not protect.
func printConsentNotice(cmd *cobra.Command, theme ui.Theme, required *app.ConsentRequiredError) {
	out := cmd.ErrOrStderr()

	authors := strings.Join(required.Authors, ", ")
	if authors == "" {
		authors = "unknown"
	}

	fmt.Fprintf(out, "\n%s\n\n", theme.Heading("before this runs"))
	fmt.Fprintf(out, "  %-10s %s %s %s\n", "challenge", required.Challenge,
		required.Version, required.Language)
	fmt.Fprintf(out, "  %-10s %s\n", "author", authors)
	fmt.Fprintf(out, "  %-10s %s\n", "code",
		"the starter and the test suite will be built and run")
	fmt.Fprintf(out, "  %-10s %s\n", "risk",
		"this runs as you, on this machine: it can read your files, use your")
	fmt.Fprintf(out, "  %-10s %s\n", "",
		"network, and write where you can write.")
	fmt.Fprintf(out, "  %-10s %s\n", "",
		"Pantheon limits time and output. It is not a sandbox.")
	fmt.Fprintf(out, "  %-10s %s\n", "docs", "docs/SECURITY.md")
}

// readAnswer reads one line, tolerating a reader that ends without a newline.
func readAnswer(in io.Reader) (string, error) {
	if in == nil {
		return "", io.EOF
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return line, err
}

func renderResult(cmd *cobra.Command, theme ui.Theme, challengeName, version, language string,
	result runner.Result, toolchain runner.Toolchain) {

	out := cmd.OutOrStdout()

	fmt.Fprintf(out, "%s %s\n", theme.Accent(challengeName), theme.Muted(version+"  "+language))

	if result.Verdict == runner.VerdictToolchainMissing {
		fmt.Fprintf(out, "\n%s\n", theme.Warning("Cannot run: the toolchain is missing."))
		if toolchain.Hint != "" {
			fmt.Fprintf(out, "  %s\n", toolchain.Hint)
		}
		return
	}

	if result.DetailAvailable {
		for _, test := range result.Tests {
			switch test.Status {
			case runner.TestPass:
				fmt.Fprintf(out, "  %s %s\n", theme.Success("✓"), test.Name)
			case runner.TestSkip:
				fmt.Fprintf(out, "  %s %s\n", theme.Muted("·"), theme.Muted(test.Name+" (skipped)"))
			case runner.TestFail:
				fmt.Fprintf(out, "  %s %s\n", theme.Failure("✗"), test.Name)
				if test.Message != "" {
					fmt.Fprintf(out, "      %s\n", theme.Muted(test.Message))
				}
			}
		}
		fmt.Fprintln(out)
	}

	fmt.Fprintln(out, verdictLine(theme, result))

	// Without per-test detail, the compiler or program output IS the detail. Show
	// a bounded excerpt so a build failure is actionable.
	if !result.DetailAvailable && result.Verdict != runner.VerdictPass {
		if excerpt := firstLines(result.Stderr, 12); excerpt != "" {
			fmt.Fprintln(out)
			fmt.Fprintln(out, theme.Muted(excerpt))
		}
	}

	if result.Truncated {
		fmt.Fprintln(out, theme.Warning("output was truncated"))
	}
}

func verdictLine(theme ui.Theme, result runner.Result) string {
	passed, failed, known := result.Counts()
	duration := result.Duration.Round(millisecondRounding)

	switch result.Verdict {
	case runner.VerdictPass:
		if known {
			return fmt.Sprintf("%s %s", theme.Success("passed"),
				theme.Muted(fmt.Sprintf("%d test(s) in %s", passed+failed, duration)))
		}
		return fmt.Sprintf("%s %s", theme.Success("passed"), theme.Muted(duration.String()))
	case runner.VerdictTimeout:
		return theme.Failure("timed out") + " " + theme.Muted(duration.String())
	case runner.VerdictError:
		return theme.Failure("could not run") + " " + theme.Muted(duration.String())
	default:
		if known {
			return fmt.Sprintf("%s %s", theme.Failure("failed"),
				theme.Muted(fmt.Sprintf("%d passed, %d failed in %s", passed, failed, duration)))
		}
		return fmt.Sprintf("%s %s", theme.Failure("failed"), theme.Muted(duration.String()))
	}
}

const millisecondRounding = 1000 // 1µs rounding produces "ms" precision in String()

func firstLines(s string, max int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > max {
		lines = append(lines[:max], "…")
	}
	for i, line := range lines {
		lines[i] = "  " + line
	}
	return strings.Join(lines, "\n")
}
