package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newSyncCommand(ctx *Context) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Refresh the challenge catalog",
		Long: `Fetch the configured catalog, validate it, and record its metadata.

Synchronisation updates the index only. It never downloads challenge packages and
never touches your workspaces: a package arrives when you start that challenge.

If the network is unavailable, the last valid catalog keeps working.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			theme := runtime.Theme
			out := cmd.OutOrStdout()

			report, err := runtime.Sync(cmd.Context(), force)
			if err != nil {
				return err
			}

			if report.Offline {
				fmt.Fprintln(out, theme.Warning("Offline: could not reach the catalog."))
				fmt.Fprintf(out, "  %s\n", theme.Muted(report.Warning))
				fmt.Fprintf(out, "  using cached catalog %s (%d challenge(s))\n",
					report.CatalogVersion, report.Challenges)
				return nil
			}

			if report.NotModified {
				fmt.Fprintf(out, "%s %s\n", theme.Muted("catalog unchanged:"), report.CatalogVersion)
				return nil
			}

			if report.PreviousVersion == "" {
				fmt.Fprintf(out, "%s %s\n", theme.Muted("catalog loaded:"), theme.Accent(report.CatalogVersion))
			} else if report.Changed {
				fmt.Fprintf(out, "%s %s %s %s\n", theme.Muted("catalog updated:"),
					report.PreviousVersion, theme.Muted("→"), theme.Accent(report.CatalogVersion))
			} else {
				fmt.Fprintf(out, "%s %s\n", theme.Muted("catalog refreshed:"), report.CatalogVersion)
			}

			fmt.Fprintf(out, "  %-12s %d available\n", "challenges", report.Challenges)
			if len(report.Added) > 0 {
				fmt.Fprintf(out, "  %-12s %s\n", "added", strings.Join(report.Added, ", "))
			}
			if len(report.Removed) > 0 {
				fmt.Fprintf(out, "  %-12s %s\n", "removed", strings.Join(report.Removed, ", "))
			}
			if report.Unsupported > 0 {
				fmt.Fprintf(out, "  %s\n", theme.Warning(fmt.Sprintf(
					"%d version(s) need a newer Pantheon", report.Unsupported)))
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "ignore the cached catalog and refetch unconditionally")
	return cmd
}
