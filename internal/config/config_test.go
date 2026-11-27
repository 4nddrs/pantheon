package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMissingFileYieldsDefaults(t *testing.T) {
	loaded, err := Load(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatalf("a missing file must not be an error: %v", err)
	}
	if loaded.Existed {
		t.Error("Existed should be false when the file is absent")
	}
	if loaded.Config.Theme != DefaultTheme {
		t.Errorf("theme = %q, want %q", loaded.Config.Theme, DefaultTheme)
	}
	if loaded.Config.Challenge.Source != "" {
		t.Errorf("source = %q, want empty", loaded.Config.Challenge.Source)
	}
}

func TestLoadAppliesValues(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", `
theme: nord
editor: "code --wait"
challenge:
  source: /tmp/catalog.json
cache:
  prune_after_days: 14
languages:
  - go
  - python
`)
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Existed {
		t.Error("Existed should be true")
	}
	if loaded.Config.Theme != "nord" {
		t.Errorf("theme = %q", loaded.Config.Theme)
	}
	if loaded.Config.Editor != "code --wait" {
		t.Errorf("editor = %q", loaded.Config.Editor)
	}
	if loaded.Config.Challenge.Source != "/tmp/catalog.json" {
		t.Errorf("source = %q", loaded.Config.Challenge.Source)
	}
	if loaded.Config.Cache.PruneAfterDays != 14 {
		t.Errorf("prune_after_days = %d", loaded.Config.Cache.PruneAfterDays)
	}
	if len(loaded.Config.Languages) != 2 || loaded.Config.Languages[0] != "go" {
		t.Errorf("languages = %v", loaded.Config.Languages)
	}
}

func TestUnknownKeyIsRejected(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", "theme: nord\nedyor: vim\n")

	_, err := Load(path)
	if err == nil {
		t.Fatal("a misspelled key must be an error, not a silently ignored preference")
	}
	if !strings.Contains(err.Error(), "edyor") {
		t.Errorf("error should name the offending key, got: %v", err)
	}
}

func TestEmptyFileIsValid(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", "")

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("an empty file should fall back to defaults: %v", err)
	}
	if loaded.Config.Theme != DefaultTheme {
		t.Errorf("theme = %q", loaded.Config.Theme)
	}
}

func TestInvalidValuesAreRejected(t *testing.T) {
	cases := map[string]string{
		"relative source":  "challenge:\n  source: catalog.json\n",
		"unknown language": "languages:\n  - cobol\n",
		"negative prune":   "cache:\n  prune_after_days: -1\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeFile(t, dir, "config.yaml", body)
			if _, err := Load(path); err == nil {
				t.Fatalf("expected %q to be rejected", name)
			}
		})
	}
}

func TestURLSourceIsAccepted(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", "challenge:\n  source: https://example.org/catalog.json\n")
	if _, err := Load(path); err != nil {
		t.Fatalf("an https source must be accepted: %v", err)
	}
}

func TestResolveEditorPrecedence(t *testing.T) {
	present := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	absent := func(string) (string, error) { return "", os.ErrNotExist }

	t.Run("config wins over environment", func(t *testing.T) {
		choice := ResolveEditor(Config{Editor: "emacs"}, func(key string) string {
			if key == "EDITOR" {
				return "nano"
			}
			return ""
		}, present)
		if choice.Command != "emacs" || choice.Source != "config" {
			t.Errorf("choice = %+v", choice)
		}
	})

	t.Run("VISUAL beats EDITOR", func(t *testing.T) {
		choice := ResolveEditor(Config{}, func(key string) string {
			switch key {
			case "VISUAL":
				return "code"
			case "EDITOR":
				return "nano"
			}
			return ""
		}, present)
		if choice.Command != "code" || choice.Source != "$VISUAL" {
			t.Errorf("choice = %+v", choice)
		}
	})

	t.Run("EDITOR when VISUAL is empty", func(t *testing.T) {
		choice := ResolveEditor(Config{}, func(key string) string {
			if key == "EDITOR" {
				return "nano"
			}
			return ""
		}, present)
		if choice.Command != "nano" || choice.Source != "$EDITOR" {
			t.Errorf("choice = %+v", choice)
		}
	})

	t.Run("falls back to the first editor on PATH", func(t *testing.T) {
		choice := ResolveEditor(Config{}, func(string) string { return "" }, func(name string) (string, error) {
			if name == "vim" {
				return "/usr/bin/vim", nil
			}
			return "", os.ErrNotExist
		})
		if choice.Command != "vim" {
			t.Errorf("choice = %+v", choice)
		}
	})

	t.Run("reports nothing rather than guessing", func(t *testing.T) {
		choice := ResolveEditor(Config{}, func(string) string { return "" }, absent)
		if choice.Command != "" {
			t.Errorf("choice = %+v, want an empty command", choice)
		}
	})
}

func TestWriteDefaultRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if _, err := WriteDefault(path); err != nil {
		t.Fatalf("first write should succeed: %v", err)
	}
	if _, err := WriteDefault(path); err == nil {
		t.Fatal("a second write must be refused: the user's file is not ours to replace")
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("the generated file must be loadable by Load: %v", err)
	}
	if loaded.Config.Theme != DefaultTheme {
		t.Errorf("theme = %q", loaded.Config.Theme)
	}
}

func TestPlaintextHTTPSourceIsRejected(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", "challenge:\n  source: http://example.org/catalog.json\n")

	_, err := Load(path)
	if err == nil {
		t.Fatal("a plaintext catalog source must be rejected: the digests it carries are unauthenticated")
	}
	if !strings.Contains(err.Error(), "https") {
		t.Errorf("the error should name the requirement, got %v", err)
	}
}
