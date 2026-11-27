package catalog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func body(entries string) string {
	return `{"schema_version":"1.0","catalog_version":"0.1.0",
	"generated_at":"2026-11-27T00:00:00Z","publisher":{"name":"T"},"challenges":[` + entries + `]}`
}

func entry(id string) string {
	return `{"id":"` + id + `","version":"1.0.0","spec_version":"1.0","title":"Fixture",
	"description":"A description long enough for the schema.","category":"algorithms",
	"difficulty":"beginner","languages":["go"],"tags":[],"estimated_time":30,
	"package":{"url":"challenges/` + id + `/1.0.0.tar.gz","format":"tar.gz","size":1,
	"sha256":"` + strings.Repeat("a", 64) + `"}}`
}

func TestFetchFromLocalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(path, []byte(body(entry("a"))), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := NewClient("").Fetch(context.Background(), path, false)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(result.Catalog.Challenges) != 1 {
		t.Fatalf("entries = %d", len(result.Catalog.Challenges))
	}
}

func TestFetchRemoteAndCache(t *testing.T) {
	const etag = `"v1"`
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		w.Write([]byte(body(entry("a"))))
	}))
	defer server.Close()

	cachePath := filepath.Join(t.TempDir(), "catalog.json")
	client := NewClient(cachePath)
	client.HTTP = server.Client()

	first, err := client.Fetch(context.Background(), server.URL+"/catalog.json", true)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if first.NotModified {
		t.Error("the first fetch cannot be not-modified")
	}
	if err := client.Save(server.URL+"/catalog.json", first); err != nil {
		t.Fatalf("Save: %v", err)
	}

	cached, err := client.Cached()
	if err != nil {
		t.Fatalf("Cached: %v", err)
	}
	if cached.CatalogVersion != "0.1.0" {
		t.Errorf("cached version = %q", cached.CatalogVersion)
	}

	// The second conditional fetch must be a 304 and reuse the cache.
	second, err := client.Fetch(context.Background(), server.URL+"/catalog.json", true)
	if err != nil {
		t.Fatalf("second Fetch: %v", err)
	}
	if !second.NotModified {
		t.Error("expected 304 to be reported as NotModified")
	}
	if requests != 2 {
		t.Errorf("requests = %d, want 2", requests)
	}
}

func TestFetchErrorsDoNotDestroyTheCache(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cachePath := filepath.Join(t.TempDir(), "catalog.json")
	client := NewClient(cachePath)
	client.HTTP = server.Client()

	good := &FetchResult{
		Catalog:   mustLoad(t, body(entry("a"))),
		Raw:       []byte(body(entry("a"))),
		FetchedAt: nowUTC(),
	}
	if err := client.Save("source", good); err != nil {
		t.Fatal(err)
	}

	if _, err := client.Fetch(context.Background(), server.URL+"/catalog.json", false); err == nil {
		t.Fatal("a 500 must be an error")
	}
	if _, err := client.Cached(); err != nil {
		t.Fatalf("the cached catalog must survive a failed fetch: %v", err)
	}
}

func TestFetchRejectsInvalidSchemaWithoutCaching(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"schema_version":"1.0"}`))
	}))
	defer server.Close()

	cachePath := filepath.Join(t.TempDir(), "catalog.json")
	client := NewClient(cachePath)
	client.HTTP = server.Client()

	if _, err := client.Fetch(context.Background(), server.URL+"/catalog.json", false); err == nil {
		t.Fatal("an invalid catalog must be rejected")
	}
	if _, err := client.Cached(); !errors.Is(err, ErrNoSource) {
		t.Fatalf("nothing should have been cached, got %v", err)
	}
}

func TestFetchRejectsOversizedBody(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", 4096)))
	}))
	defer server.Close()

	client := NewClient(filepath.Join(t.TempDir(), "catalog.json"))
	client.HTTP = server.Client()
	client.MaxBytes = 1024

	if _, err := client.Fetch(context.Background(), server.URL+"/catalog.json", false); err == nil {
		t.Fatal("an oversized catalog must be rejected")
	}
}

func TestBaseURL(t *testing.T) {
	if got := filepath.ToSlash(BaseURL("/data/content/catalog.json")); got != "/data/content" {
		t.Errorf("local base = %q", got)
	}
	// A remote base keeps its trailing slash so relative references resolve inside
	// the directory rather than beside it.
	if got := BaseURL("https://example.org/repo/catalog.json"); got != "https://example.org/repo/" {
		t.Errorf("remote base = %q", got)
	}
}

func TestNoSource(t *testing.T) {
	if _, err := NewClient("").Fetch(context.Background(), "", false); !errors.Is(err, ErrNoSource) {
		t.Fatalf("err = %v, want ErrNoSource", err)
	}
}

func mustLoad(t *testing.T, document string) *Catalog {
	t.Helper()
	cat, err := Load([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func nowUTC() time.Time { return time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC) }

func TestFetchRefusesPlaintextRemote(t *testing.T) {
	client := NewClient(filepath.Join(t.TempDir(), "catalog.json"))
	if _, err := client.Fetch(context.Background(), "http://example.org/catalog.json", false); err == nil {
		t.Fatal("http catalogs must be refused")
	}
}

func TestBaseURLResolvesPackagesRelativeToTheCatalogDirectory(t *testing.T) {
	base := BaseURL("https://example.org/repo/main/dist/catalog.json")
	if !strings.HasSuffix(base, "/") {
		t.Fatalf("base %q must end with a slash, or ResolveReference drops its last segment", base)
	}

	// The property that matters: resolving a package URL must stay under dist/,
	// which is exactly what the installer does with ResolveReference.
	resolved, err := neturl.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := neturl.Parse("challenges/x/1.0.0.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if got := resolved.ResolveReference(ref).String(); got != "https://example.org/repo/main/dist/challenges/x/1.0.0.tar.gz" {
		t.Errorf("resolved = %q", got)
	}
}
