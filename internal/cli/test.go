package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/4nddrs/pantheon/internal/runner"
	"github.com/4nddrs/pantheon/internal/ui"
)

func newTestCommand(ctx *Context) *cobra.Command {
	var asJSON bool
	var dir string

	cmd := &cobra.Command{
		Use:   "test",
		Short: "Run the challenge tests against your workspace",
		Long: `Run the pinned challenge's test suite against your code, using your own toolchain.

The suite comes from the cached package, not from your workspace, so editing test
files cannot weaken the result. Results are recorded locally, including failures.

The challenge code runs with your privileges on your machine. Pantheon bounds the
time and output; it does not sandbox. See docs/adr/ADR-008.`,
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
				return err
			}

			if asJSON {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				return encoder.Encode(struct {
					Workspace string           `json:"workspace"`
					Challenge string           `json:"challenge"`
					Version   string           `json:"challenge_version"`
					Language  string           `json:"language"`
					Result    runner.Result    `json:"result"`
					Toolchain runner.Toolchain `json:"toolchain"`
				}{report.Workspace, report.Challenge, report.Version, report.Language,
					report.Result, report.Toolchain})
			}

			renderResult(cmd, runtime.Theme, report.Challenge, report.Version, report.Language,
				report.Result, report.Toolchain)

			// A failing suite is a normal outcome, not a crash: exit 1 so scripts
			// can branch, but print nothing extra.
			if report.Result.Verdict != runner.VerdictPass {
				return &reportedError{code: ExitFailure}
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the normalized result as JSON")
	cmd.Flags().StringVar(&dir, "workspace", "", "workspace directory (default: current directory)")
	return cmd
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
