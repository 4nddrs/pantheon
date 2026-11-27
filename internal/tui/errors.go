package tui

import "errors"

// errNoEditor is reported rather than guessed around: Pantheon never picks an
// editor the user did not configure or export.
var errNoEditor = errors.New("no editor configured — set `editor` in config.yaml, $VISUAL, or $EDITOR")
