package ui

import (
	"strings"
)

// Backdrop paints the theme's background across the whole terminal and pads the
// frame to its full size. It is what turns a bordered layout floating on the
// user's terminal into a full-screen environment.
//
// The hard part of painting a screen is that any nested style ends with a reset,
// which would punch a hole in the fill. Every reset is followed by the background
// again, so the surface survives until the end of the line. Lines are padded to the
// terminal width and the frame to its height, so the screen is solid rather than
// text on a transparent canvas.
//
// When the terminal cannot take colour — no colour requested, a pipe, or the
// terminal-native theme — the frame is returned untouched.
func (t Theme) Backdrop(width, height int, frame string) string {
	background := t.backgroundSequence()
	if background == "" || width <= 0 || height <= 0 {
		return frame
	}

	const reset = "\x1b[0m"
	blank := background + strings.Repeat(" ", width) + reset

	lines := strings.Split(frame, "\n")
	for i, line := range lines {
		line = Truncate(line, width, "")
		if pad := width - visibleRunes(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		// Re-apply the fill after every inner reset, then wrap the line.
		line = strings.ReplaceAll(line, reset, reset+background)
		lines[i] = background + line + reset
	}

	for len(lines) < height {
		lines = append(lines, blank)
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// backgroundSequence is the SGR sequence that fills the theme's page colour, or
// empty when there is nothing honest to paint.
func (t Theme) backgroundSequence() string {
	if !t.Color || t.Native || t.palette.Background == "" {
		return ""
	}
	return t.sequenceFor(t.palette.Background)
}

// sequenceFor converts a palette colour into a background SGR sequence for the
// detected profile, so a 256-colour terminal never receives a 24-bit escape.
func (t Theme) sequenceFor(hex string) string {
	if !t.Color || hex == "" {
		return ""
	}
	color := t.Profile.termenv().Color(hex)
	if color == nil {
		return ""
	}
	sequence := color.Sequence(true)
	if sequence == "" {
		return ""
	}
	return "\x1b[" + sequence + "m"
}
