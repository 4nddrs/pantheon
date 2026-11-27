package packages

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/4nddrs/pantheon/internal/testkit"
)

// publish installs a fixture powering the tests and returns an Artifact plus the
// catalog directory serving as the base URL.
func publish(t *testing.T) (Artifact, string) {
	t.Helper()

	root := t.TempDir()
	catalogPath, err := testkit.Publish(root, testkit.GoScriptChallenge("fixture-challenge", "1.0.0"))
	if err != nil {
		t.Fatal(err)
	}

	// Read the digest from the published catalogue so the artifact matches it.
	artifact := Artifact{
		ID:      "fixture-challenge",
		Version: "1.0.0",
		URL:     "challenges/fixture-challenge/1.0.0.tar.gz",
		BaseURL: filepath.Dir(catalogPath),
	}
	data, err := os.ReadFile(filepath.Join(artifact.BaseURL, filepath.FromSlash(artifact.URL)))
	if err != nil {
		t.Fatal(err)
	}
	artifact.SHA256 = testkit.Digest(data)
	artifact.Size = int64(len(data))
	return artifact, artifact.BaseURL
}

func newInstaller(t *testing.T) *Installer {
	t.Helper()
	return NewInstaller(filepath.Join(t.TempDir(), "challenges"), DefaultLimits())
}

func TestEnsureInstallsAndReuses(t *testing.T) {
	artifact, _ := publish(t)
	installer := newInstaller(t)

	dir, err := installer.Ensure(context.Background(), artifact)
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "challenge.yaml")); err != nil {
		t.Fatalf("manifest not installed: %v", err)
	}
	if _, ok := installer.Cached(artifact.ID, artifact.Version); !ok {
		t.Fatal("Cached should report the installed version")
	}

	// A second Ensure must not re-download: point the URL at nothing and confirm
	// it still succeeds from cache.
	artifact.URL = "does/not/exist.tar.gz"
	if _, err := installer.Ensure(context.Background(), artifact); err != nil {
		t.Fatalf("cached install should not touch the source: %v", err)
	}
}

func TestHashMismatchInstallsNothing(t *testing.T) {
	artifact, _ := publish(t)
	artifact.SHA256 = strings.Repeat("0", 64)
	installer := newInstaller(t)

	_, err := installer.Ensure(context.Background(), artifact)
	if !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("err = %v, want ErrHashMismatch", err)
	}
	assertNothingInstalled(t, installer, artifact)
}

func TestSizeMismatchInstallsNothing(t *testing.T) {
	artifact, _ := publish(t)
	artifact.Size = artifact.Size + 100
	installer := newInstaller(t)

	_, err := installer.Ensure(context.Background(), artifact)
	if !errors.Is(err, ErrSizeMismatch) {
		t.Fatalf("err = %v, want ErrSizeMismatch", err)
	}
	assertNothingInstalled(t, installer, artifact)
}

func assertNothingInstalled(t *testing.T, installer *Installer, artifact Artifact) {
	t.Helper()
	if _, ok := installer.Cached(artifact.ID, artifact.Version); ok {
		t.Fatal("a rejected package must not be visible in the cache")
	}
	entries, err := os.ReadDir(filepath.Join(installer.CacheDir, ".incoming"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for _, entry := range entries {
		t.Errorf("temporary directory left behind: %s", entry.Name())
	}
}

func TestRejectsPathTraversal(t *testing.T) {
	cases := map[string]string{
		"parent":   "../escape.txt",
		"absolute": "/etc/passwd",
		"nested":   "starter/../../escape.txt",
	}
	for name, entry := range cases {
		t.Run(name, func(t *testing.T) {
			data := archive(t, tarEntry{name: entry, body: "x"})

			if err := extractTarGz(bytes.NewReader(data), t.TempDir(), DefaultLimits()); err == nil {
				t.Fatal("a traversal entry must be rejected")
			}
		})
	}
}

func TestRejectsSymlink(t *testing.T) {
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd", Mode: 0o777,
	}); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()

	if err := extractTarGz(bytes.NewReader(buffer.Bytes()), t.TempDir(), DefaultLimits()); err == nil {
		t.Fatal("a symlink entry must be rejected")
	}
}

func TestRejectsDuplicateEntries(t *testing.T) {
	data := archive(t,
		tarEntry{name: "challenge.yaml", body: "first"},
		tarEntry{name: "challenge.yaml", body: "second"},
	)

	if err := extractTarGz(bytes.NewReader(data), t.TempDir(), DefaultLimits()); err == nil {
		t.Fatal("duplicate entries must be rejected: they are how a file is smuggled past a scanner")
	}
}

func TestRejectsOversizedArchive(t *testing.T) {
	limits := Limits{MaxPackageBytes: 1 << 20, MaxExtractedBytes: 64, MaxFiles: 10}
	data := archive(t, tarEntry{name: "big.txt", body: strings.Repeat("x", 4096)})

	if err := extractTarGz(bytes.NewReader(data), t.TempDir(), limits); err == nil {
		t.Fatal("an archive expanding past the limit must be rejected")
	}
}

func TestRejectsTooManyFiles(t *testing.T) {
	limits := Limits{MaxPackageBytes: 1 << 20, MaxExtractedBytes: 1 << 20, MaxFiles: 2}
	entries := []tarEntry{
		{name: "a.txt", body: "a"},
		{name: "b.txt", body: "b"},
		{name: "c.txt", body: "c"},
	}
	if err := extractTarGz(bytes.NewReader(archive(t, entries...)), t.TempDir(), limits); err == nil {
		t.Fatal("an archive with too many entries must be rejected")
	}
}

func TestInvalidManifestIsNotInstalled(t *testing.T) {
	// A package whose manifest disagrees with the catalog must never become
	// visible: the cache is a promise about what is inside.
	data := archive(t,
		tarEntry{name: "challenge.yaml", body: "spec_version: \"1.0\"\nid: other-challenge\n"},
	)
	installer := newInstaller(t)
	artifact := Artifact{ID: "fixture-challenge", Version: "1.0.0", SHA256: testkit.Digest(data), Size: int64(len(data))}

	if _, err := installer.install(data, artifact); err == nil {
		t.Fatal("a package with an invalid manifest must be rejected")
	}
	if _, ok := installer.Cached(artifact.ID, artifact.Version); ok {
		t.Fatal("the rejected package must not be visible")
	}
}

func TestHTTPRejectsPlaintext(t *testing.T) {
	installer := newInstaller(t)
	artifact := Artifact{
		ID:      "fixture-challenge",
		Version: "1.0.0",
		URL:     "http://example.org/pkg.tar.gz",
	}
	if _, err := installer.Ensure(context.Background(), artifact); err == nil {
		t.Fatal("http must be refused for remote packages")
	} else if !strings.Contains(err.Error(), "https") {
		t.Errorf("error should explain the https requirement: %v", err)
	}
}

func TestArtifactIDCannotEscapeTheCache(t *testing.T) {
	installer := newInstaller(t)
	for _, id := range []string{"../escape", "/absolute", "a/b"} {
		_, err := installer.Ensure(context.Background(), Artifact{ID: id, Version: "1.0.0"})
		if err == nil {
			t.Errorf("challenge id %q must be rejected", id)
		}
	}
}

// --- archive helpers -------------------------------------------------------

type tarEntry struct {
	name string
	body string
}

func archive(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)

	for _, entry := range entries {
		if err := tw.WriteHeader(&tar.Header{
			Name: entry.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(entry.body)),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
