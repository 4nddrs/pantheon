package cli

import (
	"github.com/spf13/cobra"
)

// The commands below are part of the product surface but depend on components
// that do not exist yet. They deliberately fail with a distinct exit code and a
// message that names what is missing, rather than printing a plausible-looking
// result. A convincing lie is worse than an honest gap: the user cannot tell the
// difference until it costs them an afternoon.

func newTodayCommand(ctx *Context) *cobra.Command {
	return &cobra.Command{
		Use:   "today",
		Short: "Show a challenge selected for today",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return notImplemented("today",
				"a documented daily-selection rule and catalog synchronisation")
		},
	}
}

func newStartCommand(ctx *Context) *cobra.Command {
	return &cobra.Command{
		Use:   "start <challenge>",
		Short: "Create a workspace for a challenge",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return notImplemented("start",
				"package download, verification and workspace creation")
		},
	}
}

func newTestCommand(ctx *Context) *cobra.Command {
	return &cobra.Command{
		Use:   "test",
		Short: "Run the tests of the current workspace",
		Long: `Run the challenge's test suite against your code, using your own toolchain.

The suite comes from the cached package, not from your workspace, so editing test
files cannot weaken the result.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return notImplemented("test",
				"a language runner implementation and the execution seam")
		},
	}
}

func newSyncCommand(ctx *Context) *cobra.Command {
	return &cobra.Command{
		Use:   "sync",
		Short: "Refresh the challenge catalog and download new packages",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return notImplemented("sync",
				"catalog fetching and package download")
		},
	}
}
