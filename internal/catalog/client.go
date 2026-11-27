package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// OfficialSource is the canonical catalog. It is a constant rather than a
// hardcoded lookup scattered through the code: every command obtains its source
// from configuration, and this is only the default when none is set.
const OfficialSource = "https://raw.githubusercontent.com/4nddrs/pantheon-challenges/main/dist/catalog.json"

// DefaultMaxBytes bounds a catalog download. A catalog is an index; anything
// larger is not one.
const DefaultMaxBytes = 8 << 20

// Meta is the sidecar describing the cached catalog's provenance.
type Meta struct {
	Source         string    `json:"source"`
	ETag           string    `json:"etag,omitempty"`
	FetchedAt      time.Time `json:"fetched_at"`
	CatalogVersion string    `json:"catalog_version"`
	SchemaVersion  string    `json:"schema_version"`
}

// ErrNotModified means the remote catalog is identical to the cached one.
var ErrNotModified = errors.New("catalog not modified")

// FetchResult is one client operation.
type FetchResult struct {
	Catalog     *Catalog
	Raw         []byte
	ETag        string
	NotModified bool
	FetchedAt   time.Time
}

// Client fetches catalogs and maintains the last known good copy.
type Client struct {
	// CachePath is the on-disk copy used when the network is unavailable.
	CachePath string
	HTTP      *http.Client
	MaxBytes  int64
}

// NewClient returns a client caching at cachePath.
func NewClient(cachePath string) *Client {
	return &Client{
		CachePath: cachePath,
		HTTP:      &http.Client{Timeout: 20 * time.Second},
		MaxBytes:  DefaultMaxBytes,
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (c *Client) maxBytes() int64 {
	if c.MaxBytes > 0 {
		return c.MaxBytes
	}
	return DefaultMaxBytes
}

// Fetch reads a catalog from a local path or an https URL.
//
// When conditional is true and a cached ETag exists, a 304 returns
// ErrNotModified-carrying result instead of re-downloading. The cached copy is
// only replaced after validation succeeds, so a corrupt response can never
// destroy a usable offline catalog.
func (c *Client) Fetch(ctx context.Context, source string, conditional bool) (*FetchResult, error) {
	if source == "" {
		return nil, ErrNoSource
	}

	if !isRemote(source) {
		data, err := os.ReadFile(source)
		if err != nil {
			return nil, fmt.Errorf("reading catalog %s: %w", source, err)
		}
		cat, err := Load(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", source, err)
		}
		return &FetchResult{Catalog: cat, Raw: data, FetchedAt: time.Now().UTC()}, nil
	}

	if !strings.HasPrefix(source, "https://") {
		// Same reason as packages: an unauthenticated catalog can be rewritten,
		// including the digests that are supposed to protect the content.
		return nil, fmt.Errorf("refusing to fetch a catalog over an insecure scheme: %s", source)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	meta, _ := c.readMeta()
	if conditional && meta != nil && meta.ETag != "" && meta.Source == source {
		req.Header.Set("If-None-Match", meta.ETag)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching catalog %s: %w", source, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		cat, err := c.Cached()
		if err != nil {
			return nil, err
		}
		return &FetchResult{Catalog: cat, NotModified: true, FetchedAt: time.Now().UTC()}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching catalog %s: unexpected status %s", source, resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes()))
	if err != nil {
		return nil, fmt.Errorf("reading catalog: %w", err)
	}
	if int64(len(data)) >= c.maxBytes() {
		return nil, fmt.Errorf("catalog exceeds the %d byte limit", c.maxBytes())
	}

	cat, err := Load(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}

	return &FetchResult{
		Catalog:   cat,
		Raw:       data,
		ETag:      resp.Header.Get("ETag"),
		FetchedAt: time.Now().UTC(),
	}, nil
}

// Save commits a fetched catalog as the last known good copy.
func (c *Client) Save(source string, result *FetchResult) error {
	if c.CachePath == "" {
		return errors.New("no cache path configured")
	}
	if err := os.MkdirAll(filepath.Dir(c.CachePath), 0o755); err != nil {
		return err
	}
	if err := writeAtomic(c.CachePath, result.Raw); err != nil {
		return err
	}

	meta := Meta{
		Source:         source,
		ETag:           result.ETag,
		FetchedAt:      result.FetchedAt,
		CatalogVersion: result.Catalog.CatalogVersion,
		SchemaVersion:  result.Catalog.SchemaVersion,
	}
	encoded, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(c.CachePath+".meta.json", append(encoded, '\n'))
}

// Cached loads the cached catalog, or returns ErrNoSource when nothing has been
// fetched yet.
func (c *Client) Cached() (*Catalog, error) {
	if c.CachePath == "" {
		return nil, ErrNoSource
	}
	data, err := os.ReadFile(c.CachePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNoSource
		}
		return nil, err
	}
	return Load(data)
}

// CachedMeta returns the sidecar, or nil when absent.
func (c *Client) CachedMeta() *Meta {
	meta, err := c.readMeta()
	if err != nil {
		return nil
	}
	return meta
}

func (c *Client) readMeta() (*Meta, error) {
	data, err := os.ReadFile(c.CachePath + ".meta.json")
	if err != nil {
		return nil, err
	}
	var meta Meta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// BaseURL returns the location that relative package URLs resolve against: the
// catalog's own directory for a local file, or its parent URL for a remote one.
func BaseURL(source string) string {
	if !isRemote(source) {
		return filepath.Dir(source)
	}
	if i := strings.LastIndex(source, "/"); i > 0 {
		// The trailing slash is load-bearing. Without it, url.ResolveReference
		// treats the base as a file and replaces its last segment, so a package
		// URL resolved against ".../main/dist" becomes ".../main/challenges/..."
		// — one directory too high. Caught by an end-to-end run against the real
		// published tree, not by unit tests with a hand-built base.
		return source[:i] + "/"
	}
	return ""
}

func writeAtomic(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, target)
}
