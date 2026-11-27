// Package catalog models the distribution index and loads it from a configured
// source.
//
// Only local sources are implemented in this phase. A remote source is recognised
// and refused with a precise message rather than silently treated as unavailable:
// the user should not have to guess whether their configuration is wrong or the
// feature is missing.
package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/4nddrs/pantheon/assets"
	"github.com/4nddrs/pantheon/internal/challenge"
)

// SchemaVersion is the catalog format this build understands.
const SchemaVersion = "1.0"

// Catalog is the discovery index.
type Catalog struct {
	SchemaVersion  string    `json:"schema_version"`
	CatalogVersion string    `json:"catalog_version"`
	GeneratedAt    time.Time `json:"generated_at"`
	Publisher      Publisher `json:"publisher"`
	Challenges     []Entry   `json:"challenges"`
}

// Publisher identifies who produced the catalog.
type Publisher struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

// Entry is one (challenge id, version) pair.
type Entry struct {
	ID            string   `json:"id"`
	Version       string   `json:"version"`
	SpecVersion   string   `json:"spec_version"`
	Title         string   `json:"title"`
	Subtitle      string   `json:"subtitle,omitempty"`
	Description   string   `json:"description"`
	Category      string   `json:"category"`
	Difficulty    string   `json:"difficulty"`
	Languages     []string `json:"languages"`
	Tags          []string `json:"tags"`
	EstimatedTime *int     `json:"estimated_time"`
	Package       Package  `json:"package"`
}

// Package is the artefact metadata needed to download and verify one entry.
type Package struct {
	URL    string `json:"url"`
	Format string `json:"format"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Supported reports whether this build can interpret the entry's specification
// version. An entry that is not supported is hidden, not fatal.
func (e Entry) Supported() bool { return challenge.IsSupportedSpec(e.SpecVersion) }

// DisplayTime renders the estimated time for humans, or a dash when unknown.
func (e Entry) DisplayTime() string {
	if e.EstimatedTime == nil {
		return "-"
	}
	minutes := *e.EstimatedTime
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}
	hours := minutes / 60
	rest := minutes % 60
	if rest == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh%02dm", hours, rest)
}

// ErrRemoteSource is returned when a source needs network access, which this
// phase does not implement.
var ErrRemoteSource = errors.New("remote catalogs are not implemented yet")

// ErrNoSource is returned when no source is configured.
var ErrNoSource = errors.New("no challenge source configured")

// LoadSource loads a catalog from a configured source. source is an absolute
// filesystem path or an http(s) URL.
func LoadSource(source string) (*Catalog, error) {
	if source == "" {
		return nil, ErrNoSource
	}
	if isRemote(source) {
		return nil, fmt.Errorf("%w (source: %s)", ErrRemoteSource, source)
	}
	return LoadFile(source)
}

// LoadFile reads and validates a catalog from disk.
func LoadFile(path string) (*Catalog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading catalog %s: %w", path, err)
	}
	cat, err := Load(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cat, nil
}

// Load validates and decodes catalog bytes.
func Load(data []byte) (*Catalog, error) {
	schema, err := CatalogSchema()
	if err != nil {
		return nil, fmt.Errorf("compiling the catalog schema: %w", err)
	}

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if err := schema.Validate(doc); err != nil {
		return nil, fmt.Errorf("catalog does not match schema %s: %w", SchemaVersion, err)
	}

	var cat Catalog
	if err := json.Unmarshal(data, &cat); err != nil {
		return nil, fmt.Errorf("decoding catalog: %w", err)
	}
	return &cat, nil
}

// SupportedEntries returns the entries this build can interpret, preserving the
// catalog's order.
func (c *Catalog) SupportedEntries() []Entry {
	out := make([]Entry, 0, len(c.Challenges))
	for _, entry := range c.Challenges {
		if entry.Supported() {
			out = append(out, entry)
		}
	}
	return out
}

// UnsupportedEntries returns the entries hidden from this build, so the CLI can
// explain that a newer Pantheon is required.
func (c *Catalog) UnsupportedEntries() []Entry {
	var out []Entry
	for _, entry := range c.Challenges {
		if !entry.Supported() {
			out = append(out, entry)
		}
	}
	return out
}

// Latest returns the newest supported version of every challenge, keyed by id.
func (c *Catalog) Latest() []Entry {
	best := make(map[string]Entry)
	for _, entry := range c.SupportedEntries() {
		current, ok := best[entry.ID]
		if !ok || newerVersion(entry.Version, current.Version) {
			best[entry.ID] = entry
		}
	}

	out := make([]Entry, 0, len(best))
	for _, entry := range best {
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// newerVersion compares two SemVer strings without pulling in a dependency.
// Invalid versions compare as equal, which keeps ordering stable rather than
// panicking; the schema already rejected malformed versions.
func newerVersion(a, b string) bool {
	av, aok := parseVersion(a)
	bv, bok := parseVersion(b)
	if !aok || !bok {
		return a > b
	}
	for i := range av {
		if av[i] != bv[i] {
			return av[i] > bv[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	part := 0
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c == '.':
			part++
			if part > 2 {
				return out, false
			}
		case c >= '0' && c <= '9':
			out[part] = out[part]*10 + int(c-'0')
		default:
			// prerelease or build metadata: ignore the rest
			return out, true
		}
	}
	return out, true
}

var (
	catalogSchemaOnce sync.Once
	catalogSchema     *jsonschema.Schema
	catalogSchemaErr  error
)

// CatalogSchema returns the compiled catalog schema.
func CatalogSchema() (*jsonschema.Schema, error) {
	catalogSchemaOnce.Do(func() {
		data, err := assets.CatalogSchema()
		if err != nil {
			catalogSchemaErr = err
			return
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			catalogSchemaErr = err
			return
		}
		c := jsonschema.NewCompiler()
		c.AssertFormat()
		const name = "catalog.schema.json"
		if err := c.AddResource(name, doc); err != nil {
			catalogSchemaErr = err
			return
		}
		catalogSchema, catalogSchemaErr = c.Compile(name)
	})
	return catalogSchema, catalogSchemaErr
}

func isRemote(source string) bool {
	return strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://")
}
