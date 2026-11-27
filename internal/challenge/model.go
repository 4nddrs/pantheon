// Package challenge implements the Challenge Specification 1.0 on the consuming
// side: parsing, schema validation, and the semantic rules the JSON Schema
// cannot express.
//
// The manifest is the only shape that is parsed from disk. Challenge and Version
// are projections of it, so persistence and listings never grow a second
// definition of the same content.
package challenge

import (
	"fmt"
	"strings"
)

// SupportedSpecVersions lists the manifest specification versions this build can
// interpret. A manifest outside this set is skipped with an explanation, never
// treated as fatal — an old binary must still browse a newer catalog.
var SupportedSpecVersions = []string{"1.0"}

// Categories is the closed vocabulary from spec 1.0.
var Categories = []string{
	"algorithms", "data-structures", "systems", "operating-systems",
	"networking", "compilers", "databases", "low-level", "creative-coding",
}

// Difficulties is the closed vocabulary from spec 1.0.
var Difficulties = []string{"beginner", "intermediate", "advanced", "expert"}

// Runners is the closed vocabulary of runner identifiers from spec 1.0.
var Runners = []string{"go", "c", "rust", "python", "javascript"}

// Manifest is a parsed challenge.yaml. Its field names mirror the specification;
// JSON tags are used because the same value is validated as JSON.
type Manifest struct {
	SpecVersion   string     `yaml:"spec_version" json:"spec_version"`
	ID            string     `yaml:"id" json:"id"`
	Version       string     `yaml:"version" json:"version"`
	Title         string     `yaml:"title" json:"title"`
	Subtitle      string     `yaml:"subtitle" json:"subtitle,omitempty"`
	Description   string     `yaml:"description" json:"description"`
	Category      string     `yaml:"category" json:"category"`
	Difficulty    string     `yaml:"difficulty" json:"difficulty"`
	Authors       []string   `yaml:"authors" json:"authors"`
	License       string     `yaml:"license" json:"license"`
	EstimatedTime *int       `yaml:"estimated_time" json:"estimated_time,omitempty"`
	Tags          []string   `yaml:"tags" json:"tags,omitempty"`
	Requirements  []string   `yaml:"requirements" json:"requirements,omitempty"`
	Instructions  string     `yaml:"instructions" json:"instructions"`
	Hints         string     `yaml:"hints" json:"hints,omitempty"`
	Languages     []Language `yaml:"languages" json:"languages"`
	Validation    Limits     `yaml:"validation" json:"validation"`
}

// Language binds a language identifier to the runner and the directories that
// implement it. The manifest never carries a command.
type Language struct {
	ID      string `yaml:"id" json:"id"`
	Name    string `yaml:"name" json:"name"`
	Runner  string `yaml:"runner" json:"runner"`
	Starter string `yaml:"starter" json:"starter"`
	Tests   string `yaml:"tests" json:"tests"`
}

// Limits bounds a test run.
type Limits struct {
	TimeoutSeconds int  `yaml:"timeout_seconds" json:"timeout_seconds"`
	MaxOutputBytes *int `yaml:"max_output_bytes" json:"max_output_bytes,omitempty"`
}

// Challenge is the version-independent identity and presentation metadata. This
// is what listings and the database store.
type Challenge struct {
	ID            string
	Title         string
	Subtitle      string
	Description   string
	Category      string
	Difficulty    string
	EstimatedTime *int
	Tags          []string
	Authors       []string
	License       string
}

// Version is the version-specific projection: what Core needs in order to offer
// and later execute one version of a challenge.
type Version struct {
	ChallengeID string
	Version     string
	SpecVersion string
	Languages   []Language
	Limits      Limits
}

// Challenge projects the manifest onto its version-independent identity.
func (m *Manifest) Challenge() Challenge {
	return Challenge{
		ID:            m.ID,
		Title:         m.Title,
		Subtitle:      m.Subtitle,
		Description:   m.Description,
		Category:      m.Category,
		Difficulty:    m.Difficulty,
		EstimatedTime: m.EstimatedTime,
		Tags:          append([]string(nil), m.Tags...),
		Authors:       append([]string(nil), m.Authors...),
		License:       m.License,
	}
}

// ChallengeVersion projects the manifest onto its version-specific data.
func (m *Manifest) ChallengeVersion() Version {
	return Version{
		ChallengeID: m.ID,
		Version:     m.Version,
		SpecVersion: m.SpecVersion,
		Languages:   append([]Language(nil), m.Languages...),
		Limits:      m.Validation,
	}
}

// LanguageByID returns the declared language, if any.
func (m *Manifest) LanguageByID(id string) (Language, bool) {
	for _, lang := range m.Languages {
		if lang.ID == id {
			return lang, true
		}
	}
	return Language{}, false
}

// LanguageIDs returns the declared language identifiers in declaration order.
func (m *Manifest) LanguageIDs() []string {
	ids := make([]string, len(m.Languages))
	for i, lang := range m.Languages {
		ids[i] = lang.ID
	}
	return ids
}

// IsSupportedSpec reports whether this build can interpret a spec version.
func IsSupportedSpec(specVersion string) bool {
	for _, supported := range SupportedSpecVersions {
		if specVersion == supported {
			return true
		}
	}
	return false
}

// SpecSupportList renders the supported versions for an error message.
func SpecSupportList() string { return strings.Join(SupportedSpecVersions, ", ") }

// Problem is one validation finding, addressed to a manifest field.
type Problem struct {
	Field   string
	Message string
}

func (p Problem) String() string {
	if p.Field == "" {
		return p.Message
	}
	return fmt.Sprintf("%s: %s", p.Field, p.Message)
}

// ValidationError aggregates every problem found in one manifest, so a user fixes
// a file once instead of once per mistake.
type ValidationError struct {
	Path     string
	Problems []Problem
}

func (e *ValidationError) Error() string {
	if len(e.Problems) == 0 {
		return e.Path + ": invalid"
	}
	lines := make([]string, 0, len(e.Problems)+1)
	lines = append(lines, fmt.Sprintf("%s: %d problem(s)", e.Path, len(e.Problems)))
	for _, p := range e.Problems {
		lines = append(lines, "  "+p.String())
	}
	return strings.Join(lines, "\n")
}
