package cli

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newHistoryCommand(ctx *Context) *cobra.Command {
	var asJSON bool
	var limit int

	cmd := &cobra.Command{
		Use:   "history",
		Short: "Show workspaces, progress, and recent sessions",
		Long: `Show what you have started and what you have finished, from local storage only.

Pantheon records attempts even when they fail: a history that only remembers
successes is a leaderboard, not a record.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			theme := runtime.Theme
			out := cmd.OutOrStdout()
			context := cmd.Context()

			workspaces, err := runtime.Store.ListWorkspaces(context)
			if err != nil {
				return err
			}
			sessions, err := runtime.Store.ListSessions(context, limit)
			if err != nil {
				return err
			}

			if asJSON {
				type row struct {
					WorkspaceID  int64  `json:"workspace_id"`
					Challenge    string `json:"challenge"`
					Version      string `json:"challenge_version"`
					Language     string `json:"language"`
					Path         string `json:"path"`
					State        string `json:"state"`
					CreatedAt    string `json:"created_at"`
					LastOpenedAt string `json:"last_opened_at,omitempty"`
				}
				rows := make([]row, 0, len(workspaces))
				for _, w := range workspaces {
					state := "unknown"
					if progress, err := runtime.Store.GetProgress(context, w.ID); err == nil {
						state = progress.State
					}
					entry := row{
						WorkspaceID: w.ID,
						Challenge:   w.ChallengeID,
						Version:     w.ChallengeVersion,
						Language:    w.Language,
						Path:        w.Path,
						State:       state,
						CreatedAt:   w.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
					}
					if w.LastOpenedAt != nil {
						entry.LastOpenedAt = w.LastOpenedAt.Format("2006-01-02T15:04:05Z07:00")
					}
					rows = append(rows, entry)
				}
				encoder := json.NewEncoder(out)
				encoder.SetIndent("", "  ")
				return encoder.Encode(struct {
					Workspaces []row `json:"workspaces"`
					Sessions   int   `json:"session_count"`
				}{rows, len(sessions)})
			}

			if len(workspaces) == 0 && len(sessions) == 0 {
				fmt.Fprintln(out, theme.Muted("Nothing recorded yet."))
				fmt.Fprintf(out, "%s\n", theme.Muted("Start a challenge with `pantheon start <challenge>` once it is available."))
				return nil
			}

			if len(workspaces) > 0 {
				fmt.Fprintln(out, theme.Heading("workspaces"))
				w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
					theme.Muted("CHALLENGE"), theme.Muted("VERSION"), theme.Muted("LANG"),
					theme.Muted("STATE"), theme.Muted("CREATED"))
				for _, entry := range workspaces {
					state := theme.Muted("unknown")
					if progress, err := runtime.Store.GetProgress(context, entry.ID); err == nil {
						state = renderState(theme, progress.State)
					}
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
						theme.Accent(entry.ChallengeID), entry.ChallengeVersion, entry.Language,
						state, entry.CreatedAt.Local().Format("2006-01-02 15:04"))
				}
				w.Flush()
			}

			if len(sessions) > 0 {
				fmt.Fprintln(out, "\n"+theme.Heading("recent sessions"))
				for _, session := range sessions {
					ended := "open"
					if session.EndedAt != nil {
						ended = session.EndedAt.Local().Format("15:04")
					}
					fmt.Fprintf(out, "  %s  %s  %s\n",
						session.StartedAt.Local().Format("2006-01-02 15:04"),
						theme.Muted(session.Kind), theme.Muted(ended))
				}
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "emit history as JSON")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of sessions to list")
	return cmd
}

func renderState(theme interface {
	Success(string) string
	Warning(string) string
	Muted(string) string
}, state string) string {
	switch state {
	case "completed":
		return theme.Success(state)
	case "attempted":
		return theme.Warning(state)
	default:
		return theme.Muted(state)
	}
}
