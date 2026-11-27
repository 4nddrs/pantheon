package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/today"
	"github.com/4nddrs/pantheon/internal/ui"
)

func newTodayCommand(ctx *Context) *cobra.Command {
	return &cobra.Command{
		Use:   "today",
		Short: "Show the challenge for today",
		Long: `Print the challenge the catalog names for today's local date.

The pick is deterministic: the challenges this build can run, ordered by id, take
turns; today's date selects one of them. It is the same challenge all day and the
next one tomorrow, and it needs no network, no account and no streak to keep.

The rule is documented in docs/CLI.md and
docs/adr/ADR-013-daily-challenge-selection.md.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			// The cached catalog only. `today` is a front door, and a front door
			// that silently reaches the network is one that hangs on a train: the
			// rule is stable exactly because it never depends on a fetch.
			cat, err := runtime.LoadCachedCatalog()
			if err != nil {
				return reportTodayUnavailable(cmd, runtime, err)
			}

			at := runtime.Now()
			entry, ok := today.Pick(cat, at)
			if !ok {
				fmt.Fprint(cmd.OutOrStdout(), emptyTodayReport(cat))
				return &reportedError{code: ExitFailure}
			}

			printToday(cmd, runtime.Theme, today.Date(at), entry)
			return nil
		},
	}
}

func reportTodayUnavailable(cmd *cobra.Command, runtime interface {
	SourceDescription() string
}, err error) error {
	if report, ok := explainCatalogFailure(runtime, err); ok {
		fmt.Fprint(cmd.OutOrStdout(), report)
		return &reportedError{code: ExitFailure}
	}
	return err
}

func printToday(cmd *cobra.Command, theme ui.Theme, date string, entry catalog.Entry) {
	out := cmd.OutOrStdout()

	fmt.Fprintf(out, "%s  %s\n\n", theme.Heading("today"), theme.Muted(date))
	fmt.Fprintf(out, "%s  %s\n", theme.Accent(entry.ID), theme.Muted(entry.Version))
	if entry.Title != "" && entry.Title != entry.ID {
		fmt.Fprintln(out, theme.Body(entry.Title))
	}
	if entry.Description != "" {
		fmt.Fprintln(out, theme.Body(ui.Wrap(entry.Description, 88)))
	}

	meta := []string{entry.Category, entry.Difficulty, entry.DisplayTime(),
		strings.Join(entry.Languages, ", ")}
	fmt.Fprintln(out, theme.Muted(strings.Join(meta, "   ")))

	fmt.Fprintf(out, "\n%s  %s\n",
		theme.Accent("pantheon start "+entry.ID), theme.Muted("create your workspace"))
}

func emptyTodayReport(cat *catalog.Catalog) string {
	var b strings.Builder
	b.WriteString("The cached catalog has no challenge to suggest today.\n\n")

	if hidden := len(cat.UnsupportedEntries()); hidden > 0 {
		fmt.Fprintf(&b, "%d challenge version(s) require a newer Pantheon than this build.\n\n", hidden)
	}

	b.WriteString("Run `pantheon sync` to refresh the catalog, or point `challenge.source`\n")
	b.WriteString("at a catalog.json that offers a challenge this build can run.\n")
	return b.String()
}
