// Package packages downloads, verifies and installs challenge packages.
//
// Three rules hold here and nowhere else:
//
//   - Nothing is extracted before its size and SHA-256 match the catalog.
//   - No archive path is trusted: absolute paths, parent traversal, symlinks,
//     hardlinks and device nodes are rejected, not sanitised.
//   - Installation is atomic. A package becomes visible only after extraction and
//     manifest validation succeed, so an interrupted download can never be
//     mistaken for a usable challenge.
package packages

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/4nddrs/pantheon/internal/challenge"
	"github.com/4nddrs/pantheon/internal/security"
)

// Limits bounds what an archive may cost. Configurable via configuration; these
// defaults are generous for text content and small for anything hostile.
type Limits struct {
	MaxPackageBytes   int64
	MaxExtractedBytes int64
	MaxFiles          int
}

// DefaultLimits returns the shipped limits.
func DefaultLimits() Limits {
	return Limits{
		MaxPackageBytes:   32 << 20,  // 32 MiB compressed
		MaxExtractedBytes: 256 << 20, // 256 MiB extracted
		MaxFiles:          2000,
	}
}

// Artifact is one package to install. It is deliberately not a catalog.Entry so
// this package has no dependency on the catalog's shape.
type Artifact struct {
	ID      string
	Version string
	// URL is the package location: relative to BaseURL, or absolute.
	URL string
	// BaseURL is the catalog's own location: a directory or an https URL.
	BaseURL string
	SHA256  string
	Size    int64
}

// Installer manages the local package cache.
type Installer struct {
	// CacheDir is the immutable package root, e.g. <data>/challenges.
	CacheDir string
	Limits   Limits
	// HTTP is used for remote artifacts. Never nil after NewInstaller.
	HTTP *http.Client
}

// NewInstaller returns an installer writing under cacheDir.
func NewInstaller(cacheDir string, limits Limits) *Installer {
	if limits.MaxPackageBytes <= 0 {
		limits = DefaultLimits()
	}
	return &Installer{
		CacheDir: cacheDir,
		Limits:   limits,
		HTTP: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// Dir returns where a specific challenge version lives once installed.
func (i *Installer) Dir(id, version string) string {
	return filepath.Join(i.CacheDir, id, version)
}

// Cached reports whether a version is already installed and looks valid.
func (i *Installer) Cached(id, version string) (string, bool) {
	dir := i.Dir(id, version)
	if _, err := os.Stat(filepath.Join(dir, challenge.ManifestFile)); err != nil {
		return "", false
	}
	return dir, true
}

// ErrHashMismatch is returned when a package does not match the catalog digest.
var ErrHashMismatch = errors.New("package checksum does not match the catalog")

// ErrSizeMismatch is returned when a package is larger or smaller than declared.
var ErrSizeMismatch = errors.New("package size does not match the catalog")

// Ensure installs the artifact if it is not already cached, and returns the
// directory. It never overwrites an installed version.
func (i *Installer) Ensure(ctx context.Context, artifact Artifact) (string, error) {
	if dir, ok := i.Cached(artifact.ID, artifact.Version); ok {
		return dir, nil
	}

	if err := security.ValidateRelativePath(artifact.ID); err != nil {
		return "", fmt.Errorf("invalid challenge id: %w", err)
	}
	if artifact.Version == "" || strings.ContainsAny(artifact.Version, "/\\") {
		return "", fmt.Errorf("invalid version %q", artifact.Version)
	}

	data, err := i.fetch(ctx, artifact)
	if err != nil {
		return "", err
	}

	if artifact.Size > 0 && int64(len(data)) != artifact.Size {
		return "", fmt.Errorf("%w: got %d bytes, catalog says %d", ErrSizeMismatch, len(data), artifact.Size)
	}
	if artifact.SHA256 != "" {
		sum := sha256.Sum256(data)
		got := hex.EncodeToString(sum[:])
		if !strings.EqualFold(got, artifact.SHA256) {
			return "", fmt.Errorf("%w: got %s, catalog says %s", ErrHashMismatch, got, artifact.SHA256)
		}
	}

	return i.install(data, artifact)
}

// install extracts, validates and atomically moves a package into place.
func (i *Installer) install(data []byte, artifact Artifact) (string, error) {
	incoming := filepath.Join(i.CacheDir, ".incoming")
	if err := os.MkdirAll(incoming, 0o755); err != nil {
		return "", err
	}

	tmp, err := os.MkdirTemp(incoming, artifact.ID+"-*")
	if err != nil {
		return "", err
	}
	// The deferred cleanup is a no-op once the directory has been renamed.
	defer os.RemoveAll(tmp)

	if err := extractTarGz(strings.NewReader(string(data)), tmp, i.Limits); err != nil {
		return "", fmt.Errorf("%s@%s: %w", artifact.ID, artifact.Version, err)
	}

	// Validate before the package can be seen: a package that cannot be parsed is
	// not a package.
	if _, err := challenge.LoadFromDirAs(tmp, challenge.Options{
		ExpectedID:      artifact.ID,
		ExpectedVersion: artifact.Version,
	}); err != nil {
		return "", fmt.Errorf("%s@%s: extracted package is invalid: %w", artifact.ID, artifact.Version, err)
	}

	final := i.Dir(artifact.ID, artifact.Version)
	if _, err := os.Stat(final); err == nil {
		// Another process won the race; keep theirs, discard ours.
		return final, nil
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", fmt.Errorf("installing %s@%s: %w", artifact.ID, artifact.Version, err)
	}
	return final, nil
}

// fetch reads the artifact bytes from a local directory or an https URL.
func (i *Installer) fetch(ctx context.Context, artifact Artifact) ([]byte, error) {
	location, err := resolveLocation(artifact.BaseURL, artifact.URL)
	if err != nil {
		return nil, err
	}

	limit := i.Limits.MaxPackageBytes
	if artifact.Size > 0 && artifact.Size < limit {
		limit = artifact.Size + 1 // one extra byte is enough to detect a liar
	}

	if u, err := url.Parse(location); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		if u.Scheme != "https" {
			return nil, fmt.Errorf("refusing to download a package over %s: https is required for remote sources", u.Scheme)
		}
		return i.fetchHTTP(ctx, location, limit)
	}

	if !filepath.IsAbs(location) {
		return nil, fmt.Errorf("package location %q is neither an https URL nor an absolute path", location)
	}
	return readLimitedFile(location, limit)
}

func (i *Installer) fetchHTTP(ctx context.Context, location string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/gzip, application/octet-stream")

	resp, err := i.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", location, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: unexpected status %s", location, resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", location, err)
	}
	if int64(len(body)) >= limit {
		return nil, fmt.Errorf("downloading %s: package exceeds the %d byte limit", location, limit)
	}
	return body, nil
}

func readLimitedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("reading package %s: %w", path, err)
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, limit))
	if err != nil {
		return nil, fmt.Errorf("reading package %s: %w", path, err)
	}
	if int64(len(data)) >= limit {
		return nil, fmt.Errorf("package %s exceeds the %d byte limit", path, limit)
	}
	return data, nil
}

// resolveLocation turns a catalog-relative package URL into something readable.
func resolveLocation(baseURL, packageURL string) (string, error) {
	if packageURL == "" {
		return "", errors.New("package URL is empty")
	}

	if u, err := url.Parse(packageURL); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return packageURL, nil
	}

	if strings.HasPrefix(baseURL, "http://") || strings.HasPrefix(baseURL, "https://") {
		base, err := url.Parse(baseURL)
		if err != nil {
			return "", fmt.Errorf("catalog base URL %q: %w", baseURL, err)
		}
		ref, err := url.Parse(packageURL)
		if err != nil {
			return "", fmt.Errorf("package URL %q: %w", packageURL, err)
		}
		return base.ResolveReference(ref).String(), nil
	}

	if baseURL == "" {
		return "", errors.New("catalog base location is unknown, so a relative package URL cannot be resolved")
	}

	// Local catalog: the base is a directory.
	joined := filepath.Join(baseURL, filepath.FromSlash(path.Clean(packageURL)))
	if !security.IsContained(baseURL, joined) {
		return "", fmt.Errorf("package URL %q escapes the catalog directory", packageURL)
	}
	return joined, nil
}
