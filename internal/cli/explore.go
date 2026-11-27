package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/4nddrs/pantheon/internal/catalog"
)

func newExploreCommand(ctx *Context) *cobra.Command {
	var category string
	var difficulty string
	var language string
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "explore",
		Short: "List available challenges",
		Long: `List the challenges described by the configured catalog.

Only versions this build can interpret are shown. A challenge that requires a
newer specification is hidden and reported separately, rather than failing the
listing.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			// Cached first: browsing must work offline and must not depend on a
			// configured source once a catalog has been synchronised.
			cat, err := runtime.LoadCachedCatalog()
			if err != nil {
				cat, err = runtime.LoadCatalog()
			}
			if err != nil {
				if report, ok := explainCatalogFailure(runtime, err); ok {
					fmt.Fprint(cmd.OutOrStdout(), report)
					return &reportedError{code: ExitFailure}
				}
				return err
			}

			theme := runtime.Theme
			entries := filterEntries(cat.Latest(), filter{category, difficulty, language})

			if asJSON {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				return encoder.Encode(entries)
			}

			out := cmd.OutOrStdout()
			if len(entries) == 0 {
				fmt.Fprintln(out, theme.Muted("No challenges match your filters."))
				return nil
			}

			w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
				theme.Muted("ID"), theme.Muted("CATEGORY"), theme.Muted("DIFFICULTY"),
				theme.Muted("TIME"), theme.Muted("LANGUAGES"))
			for _, entry := range entries {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
					theme.Accent(entry.ID), entry.Category, entry.Difficulty,
					entry.DisplayTime(), strings.Join(entry.Languages, ","))
			}
			w.Flush()

			if hidden := cat.UnsupportedEntries(); len(hidden) > 0 {
				names := make([]string, 0, len(hidden))
				for _, entry := range hidden {
					names = append(names, entry.ID+"@"+entry.Version)
				}
				fmt.Fprintln(out)
				fmt.Fprintln(out, theme.Warning(fmt.Sprintf(
					"%d challenge version(s) require a newer Pantheon: %s",
					len(hidden), strings.Join(names, ", "))))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&category, "category", "", "only challenges in this category")
	cmd.Flags().StringVar(&difficulty, "difficulty", "", "only challenges at this difficulty")
	cmd.Flags().StringVar(&language, "language", "", "only challenges offered in this language")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the listing as JSON")
	return cmd
}

type filter struct {
	category   string
	difficulty string
	language   string
}

func filterEntries(entries []catalog.Entry, f filter) []catalog.Entry {
	out := make([]catalog.Entry, 0, len(entries))
	for _, entry := range entries {
		if f.category != "" && !strings.EqualFold(entry.Category, f.category) {
			continue
		}
		if f.difficulty != "" && !strings.EqualFold(entry.Difficulty, f.difficulty) {
			continue
		}
		if f.language != "" && !containsFold(entry.Languages, f.language) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func containsFold(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(value, needle) {
			return true
		}
	}
	return false
}

// explainCatalogFailure turns each distinct way a catalog can be unavailable into
// a message that says what to do next. Returning ok=false means the error is
// something else and should be reported normally.
func explainCatalogFailure(runtime interface {
	SourceDescription() string
}, err error) (string, bool) {
	switch {
	case errors.Is(err, catalog.ErrNoSource):
		var b strings.Builder
		b.WriteString("No challenge catalog is available yet.\n\n")
		b.WriteString("Run `pantheon sync` to fetch the official catalog:\n")
		b.WriteString("  " + catalog.OfficialSource + "\n\n")
		b.WriteString("Or point `challenge.source` at a local catalog.json file:\n")
		b.WriteString("  challenge:\n")
		b.WriteString("    source: /absolute/path/to/pantheon-challenges/dist/catalog.json\n\n")
		b.WriteString("Run `pantheon config` to see the configuration file path.\n")
		return b.String(), true

	case errors.Is(err, catalog.ErrRemoteSource):
		// Reachable when a remote source is configured but nothing has been
		// synchronised yet: browsing reads the cache, it does not download.
		return "The catalog at " + runtime.SourceDescription() +
			" has not been fetched yet.\n\nRun `pantheon sync` first.\n", true
	}
	return "", false
}
