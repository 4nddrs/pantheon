package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/4nddrs/pantheon/internal/workspace"
)

func newStartCommand(ctx *Context) *cobra.Command {
	var language string
	var noEditor bool

	cmd := &cobra.Command{
		Use:   "start <challenge-id>",
		Short: "Create a workspace for a challenge",
		Long: `Download the challenge if needed, copy its starter into a new workspace, and
open it in your editor.

An existing workspace is never overwritten. If one is already there, Pantheon
says so and leaves it alone.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			theme := runtime.Theme
			out := cmd.OutOrStdout()

			report, err := runtime.Start(cmd.Context(), args[0], language)
			if err != nil {
				if errors.Is(err, workspace.ErrExists) {
					fmt.Fprintln(out, theme.Warning(err.Error()))
					return &reportedError{code: ExitFailure}
				}
				return err
			}

			fmt.Fprintf(out, "%s %s\n", theme.Muted("workspace"), theme.Accent(report.Workspace))
			fmt.Fprintf(out, "  %-10s %s@%s\n", "challenge", report.Challenge, report.Version)
			if len(report.Authors) > 0 {
				fmt.Fprintf(out, "  %-10s %s\n", "author", strings.Join(report.Authors, ", "))
			} else {
				fmt.Fprintf(out, "  %-10s %s\n", "author", theme.Muted("unknown"))
			}
			fmt.Fprintf(out, "  %-10s %s%s\n", "language", report.Language,
				downloadedNote(theme, report.Downloaded))

			if report.Toolchain != nil && !report.Toolchain.Available {
				fmt.Fprintf(out, "\n  %s\n", theme.Warning("toolchain missing: "+report.Toolchain.Hint))
			} else if report.Toolchain != nil && report.Toolchain.Version != "" {
				fmt.Fprintf(out, "  %-10s %s\n", "toolchain", theme.Muted(report.Toolchain.Version))
			}

			if noEditor || !ctx.IsTerminal {
				fmt.Fprintf(out, "\n%s\n", theme.Muted("Open it with your editor, then run `pantheon test`."))
				return nil
			}

			editorCommand, err := runtime.OpenEditor(cmd.Context(), report.Workspace)
			if err != nil {
				return err
			}
			if editorCommand == "" {
				fmt.Fprintf(out, "\n%s\n", theme.Warning(
					"No editor configured. Set `editor`, $VISUAL, or $EDITOR — see `pantheon config`."))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&language, "language", "", "language to work in (default: the challenge's first)")
	cmd.Flags().BoolVar(&noEditor, "no-editor", false, "create the workspace without launching an editor")
	return cmd
}

func downloadedNote(theme interface{ Muted(string) string }, downloaded bool) string {
	if !downloaded {
		return theme.Muted("  (cached)")
	}
	return theme.Muted("  (downloaded and verified)")
}

// countByJoin is a small formatting helper shared by the result renderers.
func countByJoin(values []string, limit int) string {
	if len(values) <= limit {
		return strings.Join(values, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(values[:limit], ", "), len(values)-limit)
}
