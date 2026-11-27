// Package config loads and validates the user configuration.
//
// The configuration file is optional. Missing values fall back to documented
// defaults, and no command ever rewrites the file without being asked.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultTheme is used when the configuration does not name one.
const DefaultTheme = "catppuccin"

// KnownLanguages is the closed vocabulary of language identifiers accepted by
// Challenge Specification 1.0. Keeping it here means a typo in the
// configuration is an error rather than a preference that never matches.
var KnownLanguages = []string{"go", "c", "rust", "python", "javascript"}

// Config is the user configuration. Field names map to config.yaml keys.
type Config struct {
	// Theme selects the colour palette. Unknown values fall back to default at
	// render time; the string is not validated against a list here because
	// themes are content, not contract.
	Theme string `yaml:"theme"`
	// Editor is an explicit editor command. Empty means "resolve from the
	// environment", then from a known fallback.
	Editor string `yaml:"editor"`
	// Challenge configures where challenge content comes from.
	Challenge Challenge `yaml:"challenge"`
	// Cache configures disposable downloaded content.
	Cache Cache `yaml:"cache"`
	// Languages expresses preference order when a challenge offers several.
	Languages []string `yaml:"languages"`
}

// Challenge configures the content source.
type Challenge struct {
	// Source is a catalog location: an absolute or relative filesystem path, or
	// an http(s) URL. Empty means no source is configured.
	Source string `yaml:"source"`
}

// Cache configures downloaded content retention.
type Cache struct {
	// PruneAfterDays removes cached packages untouched for this many days.
	// Zero disables pruning.
	PruneAfterDays int `yaml:"prune_after_days"`
}

// Default returns the configuration used when no file exists.
func Default() Config {
	return Config{
		Theme:     DefaultTheme,
		Editor:    "",
		Challenge: Challenge{Source: ""},
		Cache:     Cache{PruneAfterDays: 0},
		Languages: nil,
	}
}

// Loaded is a configuration together with its provenance, so `pantheon config`
// can explain where each value came from instead of just showing a blob.
type Loaded struct {
	Config  Config
	Path    string
	Existed bool
}

// Load reads the configuration at path. A missing file is not an error: it means
// the defaults apply.
func Load(path string) (*Loaded, error) {
	cfg := Default()
	loaded := &Loaded{Config: cfg, Path: path}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return loaded, nil
		}
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	loaded.Existed = true

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // a misspelled key is a bug, not a preference

	var parsed Config
	if err := dec.Decode(&parsed); err != nil {
		if errors.Is(err, io.EOF) {
			return loaded, nil // an empty file is valid: defaults apply
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	merged := Default()
	merged.Theme = firstNonEmpty(parsed.Theme, merged.Theme)
	merged.Editor = parsed.Editor
	merged.Challenge = parsed.Challenge
	merged.Cache = parsed.Cache
	merged.Languages = parsed.Languages

	if err := merged.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	loaded.Config = merged
	return loaded, nil
}

// Validate rejects values that no downstream code could sensibly act on.
func (c Config) Validate() error {
	if strings.ContainsAny(c.Theme, "\n\r\t") {
		return fmt.Errorf("theme must be a single line")
	}
	if strings.ContainsAny(c.Editor, "\n\r") {
		return fmt.Errorf("editor must be a single line")
	}
	if c.Cache.PruneAfterDays < 0 {
		return fmt.Errorf("cache.prune_after_days must not be negative")
	}
	if err := ValidateSource(c.Challenge.Source); err != nil {
		return err
	}
	for _, lang := range c.Languages {
		if !IsKnownLanguage(lang) {
			return fmt.Errorf("languages: %q is not a known language (%s)",
				lang, strings.Join(KnownLanguages, ", "))
		}
	}
	return nil
}

// ValidateSource checks a catalog source designation.
func ValidateSource(source string) error {
	if source == "" {
		return nil
	}
	if IsURL(source) {
		// A plaintext catalog is a man-in-the-middle vector for the SHA-256
		// values themselves, which would defeat package verification.
		if !strings.HasPrefix(source, "https://") {
			return fmt.Errorf("challenge.source %q must use https", source)
		}
		return nil
	}
	if !strings.HasPrefix(source, "/") && !filepath.IsAbs(source) {
		return fmt.Errorf("challenge.source %q must be an absolute path or an https URL", source)
	}
	if strings.ContainsAny(source, "\n\r") {
		return fmt.Errorf("challenge.source must be a single line")
	}
	return nil
}

// IsURL reports whether the source is a remote catalog.
func IsURL(source string) bool {
	return strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://")
}

// IsKnownLanguage reports whether lang is a spec 1.0 language identifier.
func IsKnownLanguage(lang string) bool {
	for _, known := range KnownLanguages {
		if lang == known {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// EditorChoice is a resolved editor plus the reason it was chosen. The reason is
// surfaced by `pantheon config`, so a user can always answer "why did it open
// that?".
type EditorChoice struct {
	Command string
	Source  string
}

// FallbackEditors is the documented probe order used when neither the
// configuration nor the environment names an editor.
var FallbackEditors = []string{"nvim", "vim", "vi", "nano"}

// ResolveEditor applies the documented precedence:
//
//  1. the explicit `editor` setting,
//  2. $VISUAL,
//  3. $EDITOR,
//  4. the first available editor in FallbackEditors,
//  5. nothing, which callers must report rather than guess.
//
// lookPath is injected so the fallback probe is testable.
func ResolveEditor(cfg Config, getenv func(string) string, lookPath func(string) (string, error)) EditorChoice {
	if editor := strings.TrimSpace(cfg.Editor); editor != "" {
		return EditorChoice{Command: editor, Source: "config"}
	}
	if visual := strings.TrimSpace(getenv("VISUAL")); visual != "" {
		return EditorChoice{Command: visual, Source: "$VISUAL"}
	}
	if editor := strings.TrimSpace(getenv("EDITOR")); editor != "" {
		return EditorChoice{Command: editor, Source: "$EDITOR"}
	}
	for _, candidate := range FallbackEditors {
		if _, err := lookPath(candidate); err == nil {
			return EditorChoice{Command: candidate, Source: "fallback (found on PATH)"}
		}
	}
	return EditorChoice{Command: "", Source: "unset"}
}

// DefaultFileContents renders a commented configuration file for `config --init`.
func DefaultFileContents() string {
	return `# Pantheon configuration.
# Every key is optional; the values below are the defaults.

# Colour palette: catppuccin, nocturne, frost, earth, mono, terminal.
# Unknown values fall back to catppuccin.
theme: catppuccin

# Editor command used by ` + "`pantheon start`" + `.
# Leave empty to use $VISUAL, then $EDITOR, then the first of
# nvim, vim, vi, nano found on PATH.
editor: ""

challenge:
  # Where the challenge catalog comes from: an absolute path to a catalog.json
  # file, or an http(s) URL. Empty means no source is configured.
  #
  # Local development against the content repository:
  #   source: /absolute/path/to/pantheon-challenges/catalog.json
  source: ""

cache:
  # Remove cached packages untouched for this many days. 0 disables pruning.
  prune_after_days: 0

# Preferred language order when a challenge offers more than one.
# Known values: go, c, rust, python, javascript
languages: []
`
}

// WriteDefault creates a configuration file, refusing to overwrite an existing
// one. It returns the path written.
func WriteDefault(path string) (string, error) {
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("%s already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(DefaultFileContents()), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

var whitespaceOnly = regexp.MustCompile(`^\s+$`)

// IsBlank reports whether a configuration value carries no information.
func IsBlank(s string) bool { return s == "" || whitespaceOnly.MatchString(s) }
