package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/4nddrs/pantheon/internal/app"
	"github.com/4nddrs/pantheon/internal/config"
	"github.com/4nddrs/pantheon/internal/ui"
)

func newConfigCommand(ctx *Context) *cobra.Command {
	var writeDefault bool
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show the effective configuration, or write a default one",
		Long: `Show every configuration value alongside the reason it has that value, the
resolved directories, and the storage state.

With --init, write a commented default configuration file. An existing file is
never overwritten.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := ctx.NewApp()
			if err != nil {
				return err
			}
			defer runtime.Close()

			if writeDefault {
				path, err := config.WriteDefault(runtime.Conf.Path)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", path)
				return nil
			}

			report := buildConfigReport(cmd.Context(), runtime)

			if asJSON {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				return encoder.Encode(report)
			}
			report.print(cmd, runtime.Theme)
			return nil
		},
	}

	cmd.Flags().BoolVar(&writeDefault, "init", false, "write a commented default configuration file")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the report as JSON")
	return cmd
}

// configReport is the machine-readable shape of `pantheon config`.
type configReport struct {
	ConfigFile string            `json:"config_file"`
	FileExists bool              `json:"config_file_exists"`
	Theme      string            `json:"theme"`
	ThemeNote  string            `json:"theme_note,omitempty"`
	Editor     editorReport      `json:"editor"`
	Source     string            `json:"challenge_source"`
	Languages  []string          `json:"language_preference"`
	Cache      cacheReport       `json:"cache"`
	Paths      map[string]string `json:"paths"`
	Storage    storageReport     `json:"storage"`
}

type editorReport struct {
	Command string `json:"command"`
	Reason  string `json:"reason"`
}

type cacheReport struct {
	PruneAfterDays int `json:"prune_after_days"`
}

type storageReport struct {
	SchemaVersion int            `json:"schema_version"`
	Rows          map[string]int `json:"rows,omitempty"`
	Error         string         `json:"error,omitempty"`
}

func buildConfigReport(ctx context.Context, runtime *app.App) configReport {
	editor := runtime.EditorChoice()

	report := configReport{
		ConfigFile: runtime.Conf.Path,
		FileExists: runtime.Conf.Existed,
		Theme:      runtime.Conf.Config.Theme,
		Editor:     editorReport{Command: editor.Command, Reason: editor.Source},
		Source:     runtime.SourceDescription(),
		Languages:  runtime.Conf.Config.Languages,
		Cache:      cacheReport{PruneAfterDays: runtime.Conf.Config.Cache.PruneAfterDays},
		Paths: map[string]string{
			"data":       runtime.Paths.Data,
			"config":     runtime.Paths.Config,
			"cache":      runtime.Paths.Cache,
			"workspaces": runtime.Paths.WorkspacesDir(),
			"storage":    runtime.Paths.DatabaseFile(),
		},
	}

	if runtime.Theme.Fallback {
		report.ThemeNote = "unknown theme, using default"
	}

	if version, err := runtime.SchemaVersion(ctx); err != nil {
		report.Storage.Error = err.Error()
		return report
	} else {
		report.Storage.SchemaVersion = version
	}

	rows, err := runtime.RowCounts(ctx)
	if err != nil {
		report.Storage.Error = err.Error()
		return report
	}
	report.Storage.Rows = rows
	return report
}

func (r configReport) print(cmd *cobra.Command, theme ui.Theme) {
	out := cmd.OutOrStdout()

	row := func(label, value string) {
		fmt.Fprintf(out, "  %-16s %s\n", theme.Muted(label), value)
	}

	fmt.Fprintln(out, theme.Heading("configuration"))
	fileNote := "loaded"
	if !r.FileExists {
		fileNote = "not present, using defaults"
	}
	row("file", r.ConfigFile+"  "+theme.Muted("("+fileNote+")"))

	themeValue := r.Theme
	if r.ThemeNote != "" {
		themeValue += "  " + theme.Muted("("+r.ThemeNote+")")
	}
	row("theme", themeValue)
	row("source", r.Source)

	if len(r.Languages) == 0 {
		row("languages", theme.Muted("no preference"))
	} else {
		row("languages", strings.Join(r.Languages, ", "))
	}
	if r.Cache.PruneAfterDays == 0 {
		row("cache prune", theme.Muted("disabled"))
	} else {
		row("cache prune", fmt.Sprintf("after %d day(s)", r.Cache.PruneAfterDays))
	}

	fmt.Fprintln(out, "\n"+theme.Heading("editor"))
	command := r.Editor.Command
	if command == "" {
		command = theme.Muted("(none)")
	}
	row("command", command)
	row("resolved from", r.Editor.Reason)
	if r.Editor.Command == "" {
		fmt.Fprintf(out, "  %s\n", theme.Warning(
			"Set `editor` in the configuration file, $VISUAL, or $EDITOR."))
	}

	fmt.Fprintln(out, "\n"+theme.Heading("paths"))
	for _, key := range []string{"data", "config", "cache", "workspaces", "storage"} {
		row(key, r.Paths[key])
	}

	fmt.Fprintln(out, "\n"+theme.Heading("storage"))
	if r.Storage.Error != "" {
		fmt.Fprintf(out, "  %s\n", theme.Failure(r.Storage.Error))
		return
	}
	row("schema version", fmt.Sprintf("%d", r.Storage.SchemaVersion))
	parts := make([]string, 0, 5)
	for _, table := range []string{"challenges", "challenge_versions", "workspaces", "sessions", "attempts"} {
		parts = append(parts, fmt.Sprintf("%s=%d", table, r.Storage.Rows[table]))
	}
	row("rows", strings.Join(parts, "  "))
}
