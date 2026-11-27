package ui

import (
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestColorEnabledHonoursTheConventions(t *testing.T) {
	cases := []struct {
		name     string
		env      map[string]string
		isTTY    bool
		expected bool
	}{
		{"interactive terminal", map[string]string{}, true, true},
		{"piped output", map[string]string{}, false, false},
		{"NO_COLOR wins over a terminal", map[string]string{"NO_COLOR": "1"}, true, false},
		{"dumb terminal", map[string]string{"TERM": "dumb"}, true, false},
		{"CLICOLOR_FORCE overrides a pipe", map[string]string{"CLICOLOR_FORCE": "1"}, false, true},
		{"CLICOLOR_FORCE=0 is not force", map[string]string{"CLICOLOR_FORCE": "0"}, false, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ColorEnabled(env(c.env), c.isTTY); got != c.expected {
				t.Errorf("ColorEnabled = %v, want %v", got, c.expected)
			}
		})
	}
}

func TestThemeWithoutColorReturnsTextUnchanged(t *testing.T) {
	theme := NewTheme("default", false)

	for name, render := range map[string]func(string) string{
		"accent":  theme.Accent,
		"strong":  theme.Strong,
		"muted":   theme.Muted,
		"success": theme.Success,
		"failure": theme.Failure,
		"warning": theme.Warning,
		"heading": theme.Heading,
	} {
		if got := render("plain"); got != "plain" {
			t.Errorf("%s rendered %q, want the input unchanged", name, got)
		}
	}
}

func TestThemeWithColorEmitsEscapeSequences(t *testing.T) {
	theme := NewTheme("default", true)
	got := theme.Accent("styled")
	if got == "styled" {
		t.Fatal("a coloured theme must style its output")
	}
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("output has no escape sequence: %q", got)
	}
}

func TestUnknownThemeFallsBackAndSaysSo(t *testing.T) {
	theme := NewTheme("solarized-something", false)
	if theme.Name != "nocturne" {
		t.Errorf("name = %q, want nocturne", theme.Name)
	}
	if !theme.Fallback {
		t.Error("an unknown theme must be reported as a fallback rather than silently substituted")
	}
}

func TestKnownThemesDoNotReportFallback(t *testing.T) {
	for _, name := range ThemeNames() {
		theme := NewTheme(name, false)
		if theme.Fallback {
			t.Errorf("%q reported a fallback", name)
		}
		if theme.Name != name {
			t.Errorf("name = %q, want %q", theme.Name, name)
		}
	}
}

// TestAliasesKeepOldConfigurationsWorking: themes are content, not contract, so a
// configuration written against an earlier name must still load.
func TestAliasesKeepOldConfigurationsWorking(t *testing.T) {
	aliases := map[string]string{
		"default":    "nocturne",
		"nord":       "frost",
		"catppuccin": "nocturne",
		"gruvbox":    "earth",
	}
	for name, want := range aliases {
		theme := NewTheme(name, false)
		if theme.Name != want {
			t.Errorf("%q resolved to %q, want %q", name, theme.Name, want)
		}
		if theme.Fallback {
			t.Errorf("%q is an alias, not an unknown theme", name)
		}
	}
}

// TestProfileDetection covers the capability ladder in the order terminals
// actually advertise it.
func TestProfileDetection(t *testing.T) {
	cases := []struct {
		name  string
		env   map[string]string
		isTTY bool
		want  Profile
	}{
		{"pipe has no colour", nil, false, ProfileAscii},
		{"NO_COLOR wins", map[string]string{"NO_COLOR": "1"}, true, ProfileAscii},
		{"true colour announced", map[string]string{"COLORTERM": "truecolor", "TERM": "xterm-256color"}, true, ProfileTrueColor},
		{"256 colours", map[string]string{"TERM": "screen-256color"}, true, ProfileANSI256},
		{"16 colours", map[string]string{"TERM": "xterm-color"}, true, ProfileANSI16},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DetectProfile(env(c.env), c.isTTY); got != c.want {
				t.Errorf("DetectProfile = %v, want %v", got, c.want)
			}
		})
	}
}

// TestASCIIDoesNotPaintSurfaces: the terminal-native and no-colour paths must not
// emit background escapes that fight the user's scheme.
func TestASCIIDoesNotPaintSurfaces(t *testing.T) {
	theme := NewThemeProfile("nocturne", ProfileAscii)
	bar := theme.StatusBar(40,
		[]StatusSegment{{Text: "normal", Tone: StatusMode}},
		[]StatusSegment{{Text: "? help", Tone: StatusInfo}})
	if strings.Contains(bar, "[") {
		t.Errorf("an ASCII status bar emitted escapes: %q", bar)
	}
	if !strings.Contains(bar, "NORMAL") || !strings.Contains(bar, "? HELP") {
		t.Errorf("status bar lost its content: %q", bar)
	}
}
