package cli

import (
	"github.com/spf13/cobra"
)

// today depends on a product decision that has not been made: what rule selects
// the challenge, and whether it should be personal. It fails with a distinct exit
// code rather than inventing one. A plausible-looking pick would be worse than an
// honest gap.

func newTodayCommand(ctx *Context) *cobra.Command {
	return &cobra.Command{
		Use:   "today",
		Short: "Show a challenge selected for today",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return notImplemented("today",
				"a documented daily-selection rule")
		},
	}
}
