package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func catalogJSON(entries string) string {
	return `{
  "schema_version": "1.0",
  "catalog_version": "0.1.0",
  "generated_at": "2026-11-27T00:00:00Z",
  "publisher": {"name": "Pantheon"},
  "challenges": [` + entries + `]
}`
}

func entryJSON(id, version, specVersion string) string {
	return `{
    "id": "` + id + `",
    "version": "` + version + `",
    "spec_version": "` + specVersion + `",
    "title": "A challenge",
    "description": "A description that is long enough to satisfy the schema.",
    "category": "algorithms",
    "difficulty": "beginner",
    "languages": ["go"],
    "tags": [],
    "estimated_time": 60,
    "package": {
      "url": "challenges/` + id + `/` + version + `.tar.gz",
      "format": "tar.gz",
      "size": 1024,
      "sha256": "` + strings.Repeat("a", 64) + `"
    }
  }`
}

func TestLoadAcceptsAValidCatalog(t *testing.T) {
	cat, err := Load([]byte(catalogJSON(entryJSON("a-challenge", "1.0.0", "1.0"))))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cat.SchemaVersion != "1.0" || len(cat.Challenges) != 1 {
		t.Fatalf("catalog = %+v", cat)
	}
	if cat.Challenges[0].ID != "a-challenge" {
		t.Errorf("entry = %+v", cat.Challenges[0])
	}
}

func TestLoadRejectsSchemaViolations(t *testing.T) {
	cases := map[string]string{
		"unknown field": strings.Replace(catalogJSON(entryJSON("a-challenge", "1.0.0", "1.0")),
			`"publisher"`, `"onion": true, "publisher"`, 1),
		"missing publisher": `{"schema_version":"1.0","catalog_version":"0.1.0",
			"generated_at":"2026-11-27T00:00:00Z","challenges":[]}`,
		"bad sha": strings.Replace(catalogJSON(entryJSON("a-challenge", "1.0.0", "1.0")),
			strings.Repeat("a", 64), "nothex", 1),
		"bad version":  catalogJSON(entryJSON("a-challenge", "1.0", "1.0")),
		"unknown lang": strings.Replace(catalogJSON(entryJSON("a-challenge", "1.0.0", "1.0")), `["go"]`, `["cobol"]`, 1),
		"not json":     `{`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load([]byte(body)); err == nil {
				t.Fatalf("%q must be rejected", name)
			}
		})
	}
}

func TestLatestKeepsOneEntryPerChallenge(t *testing.T) {
	cat, err := Load([]byte(catalogJSON(
		entryJSON("a-challenge", "1.0.0", "1.0") + "," +
			entryJSON("a-challenge", "2.1.0", "1.0") + "," +
			entryJSON("b-challenge", "1.0.0", "1.0"))))
	if err != nil {
		t.Fatal(err)
	}

	latest := cat.Latest()
	if len(latest) != 2 {
		t.Fatalf("latest = %d entries, want 2", len(latest))
	}
	if latest[0].ID != "a-challenge" || latest[0].Version != "2.1.0" {
		t.Errorf("first = %+v, want a-challenge 2.1.0", latest[0])
	}
	if latest[1].ID != "b-challenge" {
		t.Errorf("second = %+v", latest[1])
	}
}

func TestLatestIgnoresUnsupportedSpecVersions(t *testing.T) {
	cat, err := Load([]byte(catalogJSON(
		entryJSON("a-challenge", "1.0.0", "1.0") + "," +
			entryJSON("future-challenge", "1.0.0", "9.0"))))
	if err != nil {
		t.Fatal(err)
	}

	if got := len(cat.SupportedEntries()); got != 1 {
		t.Errorf("supported = %d, want 1", got)
	}
	hidden := cat.UnsupportedEntries()
	if len(hidden) != 1 || hidden[0].ID != "future-challenge" {
		t.Errorf("hidden = %+v", hidden)
	}
	if got := len(cat.Latest()); got != 1 {
		t.Errorf("latest = %d, want 1", got)
	}
}

func TestLoadSourceExplainsWhatIsMissing(t *testing.T) {
	if _, err := LoadSource(""); !errors.Is(err, ErrNoSource) {
		t.Errorf("err = %v, want ErrNoSource", err)
	}
	if _, err := LoadSource("https://example.org/catalog.json"); !errors.Is(err, ErrRemoteSource) {
		t.Errorf("err = %v, want ErrRemoteSource", err)
	}
}

func TestLoadFileReadsFromDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(path, []byte(catalogJSON(entryJSON("a-challenge", "1.0.0", "1.0"))), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadFileReportsMissingFile(t *testing.T) {
	if _, err := LoadFile(filepath.Join(t.TempDir(), "absent.json")); err == nil {
		t.Fatal("a missing file must be reported")
	}
}

func TestDisplayTime(t *testing.T) {
	minutes := 90
	cases := []struct {
		entry Entry
		want  string
	}{
		{Entry{}, "-"},
		{Entry{EstimatedTime: &minutes}, "1h30m"},
		{Entry{EstimatedTime: intPtr(45)}, "45m"},
		{Entry{EstimatedTime: intPtr(120)}, "2h"},
	}
	for _, c := range cases {
		if got := c.entry.DisplayTime(); got != c.want {
			t.Errorf("DisplayTime = %q, want %q", got, c.want)
		}
	}
}

func intPtr(v int) *int { return &v }
