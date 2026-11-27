// Package testkit builds fixture challenges for tests.
//
// It lives in the production tree rather than in a _test file because three
// packages need the same fixtures: the installer, the runners, and the CLI
// integration test. Duplicating a tar writer three times would mean three chances
// to drift from the real package format.
package testkit

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/4nddrs/pantheon/internal/catalog"
)

// Spec describes a fixture challenge.
type Spec struct {
	ID         string
	Version    string
	Title      string
	Category   string
	Difficulty string
	Language   string
	// Starter holds workspace files: relative path to content.
	Starter map[string]string
	// Tests holds the test tree: relative path to content.
	Tests map[string]string
}

// Manifest renders a spec-1.0 manifest for the spec.
func (s Spec) Manifest() string {
	if s.Title == "" {
		s.Title = "Fixture challenge"
	}
	if s.Category == "" {
		s.Category = "algorithms"
	}
	if s.Difficulty == "" {
		s.Difficulty = "beginner"
	}
	if s.Language == "" {
		s.Language = "go"
	}
	return fmt.Sprintf(`spec_version: "1.0"
id: %s
version: %s
title: %s
description: A fixture challenge used by the automated tests of Pantheon Core.
category: %s
difficulty: %s
authors:
  - Testkit
license: MIT
estimated_time: 30
instructions: README.md
languages:
  - id: %s
    name: %s
    runner: %s
    starter: starter/%s
    tests: tests/%s
validation:
  timeout_seconds: 60
`, s.ID, s.Version, s.Title, s.Category, s.Difficulty,
		s.Language, s.Language, s.Language, s.Language, s.Language)
}

// WriteDir materialises the challenge package under root/<id>/<version> and
// returns that directory.
func (s Spec) WriteDir(root string) (string, error) {
	dir := filepath.Join(root, s.ID, s.Version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	files := map[string]string{
		"challenge.yaml": s.Manifest(),
		"README.md":      "# " + s.Title + "\n\nSolve the fixture.\n",
	}
	for path, body := range s.Starter {
		files["starter/"+s.Language+"/"+path] = body
	}
	for path, body := range s.Tests {
		files["tests/"+s.Language+"/"+path] = body
	}

	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// Tarball builds a deterministic .tar.gz of dir, matching the packaging rules
// used by the content repository.
func Tarball(dir string) ([]byte, error) {
	var entries []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		entries = append(entries, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(entries)

	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	modTime := time.Unix(0, 0).UTC()

	for _, rel := range entries {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil {
			return nil, err
		}

		header := &tar.Header{Name: rel, ModTime: modTime, Uid: 0, Gid: 0}
		if info.IsDir() {
			header.Typeflag = tar.TypeDir
			header.Name = rel + "/"
			header.Mode = 0o755
			if err := tw.WriteHeader(header); err != nil {
				return nil, err
			}
			continue
		}

		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		header.Typeflag = tar.TypeReg
		header.Mode = 0o644
		header.Size = int64(len(data))
		if err := tw.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := tw.Write(data); err != nil {
			return nil, err
		}
	}

	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// Digest returns the lowercase hex SHA-256 of data.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Publish writes a package plus a catalog into a fresh directory and returns the
// catalog path. The layout matches the published model: the catalog sits beside a
// `challenges/` tree, so relative package URLs resolve.
func Publish(root string, specs ...Spec) (catalogPath string, err error) {
	catalogDir := filepath.Join(root, "catalog")
	if err := os.MkdirAll(filepath.Join(catalogDir, "challenges"), 0o755); err != nil {
		return "", err
	}

	var entries []catalog.Entry
	now := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)

	for _, spec := range specs {
		src, err := spec.WriteDir(filepath.Join(root, "src"))
		if err != nil {
			return "", err
		}
		data, err := Tarball(src)
		if err != nil {
			return "", err
		}

		rel := filepath.ToSlash(filepath.Join("challenges", spec.ID, spec.Version+".tar.gz"))
		target := filepath.Join(catalogDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return "", err
		}

		minutes := 30
		entries = append(entries, catalog.Entry{
			ID:            spec.ID,
			Version:       spec.Version,
			SpecVersion:   "1.0",
			Title:         spec.Title,
			Description:   "A fixture challenge used by the automated tests of Pantheon Core.",
			Category:      spec.Category,
			Difficulty:    spec.Difficulty,
			Languages:     []string{spec.Language},
			Tags:          []string{},
			EstimatedTime: &minutes,
			Package: catalog.Package{
				URL:    rel,
				Format: "tar.gz",
				Size:   int64(len(data)),
				SHA256: Digest(data),
			},
		})
	}

	doc := map[string]any{
		"schema_version":  "1.0",
		"catalog_version": "0.1.0",
		"generated_at":    now.Format(time.RFC3339),
		"publisher":       map[string]any{"name": "Testkit"},
		"challenges":      entries,
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}

	catalogPath = filepath.Join(catalogDir, "catalog.json")
	if err := os.WriteFile(catalogPath, append(encoded, '\n'), 0o644); err != nil {
		return "", err
	}
	return catalogPath, nil
}

// GoScriptChallenge is a script-mode Go fixture whose starter echoes its input
// uppercased only if the user implements it; the starter returns an empty line so
// the shipped suite fails.
func GoScriptChallenge(id, version string) Spec {
	starter := `package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		fmt.Println(process(in.Text()))
	}
}

// process must return the line uppercased.
func process(line string) string {
	_ = strings.ToUpper
	// TODO: implement
	return ""
}
`
	cases := `{
  "cases": [
    {"name": "single word", "stdin": "hello\n", "expected_stdout": "HELLO\n"},
    {"name": "keeps spacing", "stdin": "a b\n", "expected_stdout": "A B\n"},
    {"name": "multiple lines", "stdin": "one\ntwo\n", "expected_stdout": "ONE\nTWO\n"}
  ]
}
`
	return Spec{
		ID: id, Version: version, Title: "Uppercase lines", Category: "algorithms",
		Difficulty: "beginner", Language: "go",
		Starter: map[string]string{
			"go.mod":  "module challenge\n\ngo 1.21\n",
			"main.go": starter,
		},
		Tests: map[string]string{"cases.json": cases},
	}
}

// SolutionGoScript is a correct implementation of GoScriptChallenge.
const SolutionGoScript = `package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		fmt.Println(process(in.Text()))
	}
}

func process(line string) string {
	return strings.ToUpper(line)
}
`

// GoSuiteChallenge is a suite-mode Go fixture: the starter returns a wrong answer
// so the shipped suite fails.
func GoSuiteChallenge(id, version string) Spec {
	starter := `package main

func Double(n int) int {
	// TODO: implement
	return n
}

func main() {}
`
	suite := `package main

import "testing"

func TestDouble(t *testing.T) {
	if got := Double(3); got != 6 {
		t.Fatalf("Double(3) = %d, want 6", got)
	}
	if got := Double(0); got != 0 {
		t.Fatalf("Double(0) = %d, want 0", got)
	}
}
`
	return Spec{
		ID: id, Version: version, Title: "Double a number", Category: "algorithms",
		Difficulty: "beginner", Language: "go",
		Starter: map[string]string{
			"go.mod":  "module challenge\n\ngo 1.21\n",
			"main.go": starter,
		},
		Tests: map[string]string{"double_test.go": suite},
	}
}

// SolutionGoSuite is a correct implementation of GoSuiteChallenge.
const SolutionGoSuite = `package main

func Double(n int) int {
	return n * 2
}

func main() {}
`
