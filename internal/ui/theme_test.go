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
	if theme.Name != "default" {
		t.Errorf("name = %q, want default", theme.Name)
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
