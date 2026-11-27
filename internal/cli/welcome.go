package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/4nddrs/pantheon/internal/buildinfo"
	"github.com/4nddrs/pantheon/internal/ui"
)

// runWelcome is what `pantheon` with no arguments prints. It is also the first
// run: constructing the App creates the data directories and the database, so a
// fresh installation is initialised by simply launching the tool.
func runWelcome(cmd *cobra.Command, ctx *Context, theme ui.Theme) error {
	runtime, err := ctx.NewApp()
	if err != nil {
		return err
	}
	defer runtime.Close()

	out := cmd.OutOrStdout()

	fmt.Fprintf(out, "%s\n", theme.Heading("pantheon "+buildinfo.Short()))
	fmt.Fprintf(out, "%s\n\n", theme.Muted("Code for the love of it."))

	fmt.Fprintf(out, "  %-11s %s\n", theme.Muted("challenges"), runtime.SourceDescription())
	if runtime.Conf.Config.Challenge.Source == "" {
		fmt.Fprintf(out, "  %-11s %s\n", "", theme.Muted("set challenge.source in "+runtime.Conf.Path))
	}
	fmt.Fprintf(out, "  %-11s %s\n", theme.Muted("workspaces"), runtime.Paths.WorkspacesDir())
	fmt.Fprintf(out, "  %-11s %s\n", theme.Muted("storage"), runtime.Paths.DatabaseFile())

	counts, err := runtime.RowCounts(cmd.Context())
	if err == nil {
		fmt.Fprintf(out, "  %-11s %s\n", theme.Muted("history"),
			theme.Muted(fmt.Sprintf("%d workspace(s), %d session(s), %d attempt(s)",
				counts["workspaces"], counts["sessions"], counts["attempts"])))
	}

	fmt.Fprintf(out, "\n  %s  %s\n", theme.Accent("pantheon explore"), theme.Muted("list challenges"))
	fmt.Fprintf(out, "  %s  %s\n", theme.Accent("pantheon config "), theme.Muted("show configuration and paths"))
	fmt.Fprintf(out, "  %s  %s\n", theme.Accent("pantheon help   "), theme.Muted("every command"))
	return nil
}

func newVersionCommand(ctx *Context) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintln(cmd.OutOrStdout(), buildinfo.String())
			return nil
		},
	}
}
