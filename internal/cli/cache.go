package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newCacheCommand(ctx *Context) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Inspect or clean downloaded challenge packages",
		Long: `Manage the immutable package cache.

Content used by a workspace is never removed, including workspaces you have not
opened in months. Disk is cheap; someone's work in progress is not.`,
		Args: cobra.NoArgs,
	}

	cmd.AddCommand(newCacheListCommand(ctx), newCacheCleanCommand(ctx))
	return cmd
}

func newCacheListCommand(ctx *Context) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List cached challenge packages",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			entries, err := runtime.CacheList(cmd.Context())
			if err != nil {
				return err
			}

			theme := runtime.Theme
			out := cmd.OutOrStdout()

			if asJSON {
				if entries == nil {
					entries = nil
				}
				encoder := newJSONEncoder(out)
				if entries == nil {
					return encoder.Encode([]any{})
				}
				return encoder.Encode(entries)
			}

			if len(entries) == 0 {
				fmt.Fprintln(out, theme.Muted("The cache is empty. Packages are downloaded when you start a challenge."))
				return nil
			}

			var total int64
			w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
				theme.Muted("CHALLENGE"), theme.Muted("VERSION"), theme.Muted("SIZE"), theme.Muted("IN USE"))
			for _, entry := range entries {
				inUse := theme.Muted("no")
				if entry.InUse {
					inUse = theme.Success("yes")
				}
				total += entry.Bytes
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
					theme.Accent(entry.ChallengeID), entry.Version, humanBytes(entry.Bytes), inUse)
			}
			w.Flush()
			fmt.Fprintf(out, "\n%s\n", theme.Muted(fmt.Sprintf("%d package(s), %s total", len(entries), humanBytes(total))))
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the listing as JSON")
	return cmd
}

func newCacheCleanCommand(ctx *Context) *cobra.Command {
	var dryRun bool

	cmd := &cobra.Command{
		Use:   "clean",
		Short: "Remove cached packages no workspace depends on",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			removed, kept, err := runtime.CacheClean(cmd.Context(), dryRun)
			if err != nil {
				return err
			}

			theme := runtime.Theme
			out := cmd.OutOrStdout()

			if len(removed) == 0 && len(kept) == 0 {
				fmt.Fprintln(out, theme.Muted("Nothing to clean."))
				return nil
			}

			var freed int64
			for _, entry := range removed {
				freed += entry.Bytes
				verb := "removed"
				if dryRun {
					verb = "would remove"
				}
				fmt.Fprintf(out, "  %s %s\n", theme.Muted(verb+" "), entry.ChallengeID+"@"+entry.Version)
			}
			for _, entry := range kept {
				fmt.Fprintf(out, "  %s %s\n", theme.Muted("kept    "), entry.ChallengeID+"@"+entry.Version+" (in use)")
			}

			if dryRun {
				fmt.Fprintf(out, "\n%s\n", theme.Muted(fmt.Sprintf("dry run: %s would be freed", humanBytes(freed))))
			} else {
				fmt.Fprintf(out, "\n%s\n", theme.Muted(fmt.Sprintf("%s freed", humanBytes(freed))))
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report what would be removed without deleting")
	return cmd
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for value := n / unit; value >= unit; value /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}
