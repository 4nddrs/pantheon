package challenge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// manifestText renders a valid manifest for a challenge id.
func manifestText(id, version string) string {
	return `spec_version: "1.0"
id: ` + id + `
version: ` + version + `
title: A test challenge
subtitle: Short line
description: A description long enough to satisfy the schema minimum length.
category: algorithms
difficulty: beginner
authors:
  - Tester
license: MIT
estimated_time: 30
tags:
  - testing
requirements:
  - Go must be installed.
instructions: README.md
hints: hints.md
languages:
  - id: go
    name: Go
    runner: go
    starter: starter/go
    tests: tests/go
validation:
  timeout_seconds: 30
`
}

// newPackage lays out a valid package and returns its directory.
func newPackage(t *testing.T, id string, manifest string) string {
	t.Helper()

	root := t.TempDir()
	dir := filepath.Join(root, id, "1.0.0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"challenge.yaml":        manifest,
		"README.md":             "# Test challenge\n\nDo the thing.\n",
		"hints.md":              "# Hints\n\nTry harder.\n",
		"starter/go/main.go":    "package main\n\nfunc main() {}\n",
		"tests/go/main_test.go": "package main\n\nimport \"testing\"\n\nfunc TestNothing(t *testing.T) {}\n",
	}
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func problemsOf(t *testing.T, err error) []Problem {
	t.Helper()
	if err == nil {
		return nil
	}
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a ValidationError, got %T: %v", err, err)
	}
	return ve.Problems
}

func TestLoadFromDirAcceptsAValidPackage(t *testing.T) {
	dir := newPackage(t, "a-test-challenge", manifestText("a-test-challenge", "1.0.0"))

	m, err := LoadFromDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.ID != "a-test-challenge" || m.Version != "1.0.0" {
		t.Errorf("identity = %s@%s", m.ID, m.Version)
	}
	if len(m.Languages) != 1 || m.Languages[0].Runner != "go" {
		t.Errorf("languages = %+v", m.Languages)
	}
}

func TestParseRejectsUnknownField(t *testing.T) {
	body := strings.Replace(manifestText("a-test-challenge", "1.0.0"),
		"validation:", "test_command: ./run.sh\nvalidation:", 1)

	_, err := Parse([]byte(body))
	problems := problemsOf(t, err)
	if len(problems) == 0 {
		t.Fatal("an unknown field must be rejected: the manifest is declarative")
	}
	if !strings.Contains(err.Error(), "test_command") {
		t.Errorf("the message should name the offending field, got: %v", err)
	}
}

func TestParseRejectsCommandInsideLanguage(t *testing.T) {
	body := strings.Replace(manifestText("a-test-challenge", "1.0.0"),
		"    tests: tests/go", "    tests: tests/go\n    build: \"go build ./...\"", 1)

	_, err := Parse([]byte(body))
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("a language entry carrying a command must be rejected")
	}
}

func TestParseRejectsMissingRequiredField(t *testing.T) {
	body := strings.Replace(manifestText("a-test-challenge", "1.0.0"),
		"license: MIT\n", "", 1)

	_, err := Parse([]byte(body))
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("a missing required field must be rejected")
	}
}

func TestParseRejectsUnknownCategory(t *testing.T) {
	body := strings.Replace(manifestText("a-test-challenge", "1.0.0"),
		"category: algorithms", "category: underwater-basket-weaving", 1)

	_, err := Parse([]byte(body))
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("an unknown category must be rejected")
	}
}

func TestParseRejectsNonMappingDocument(t *testing.T) {
	_, err := Parse([]byte("- just\n- a\n- list\n"))
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("a manifest must be a YAML mapping")
	}
}

func TestValidateRejectsIDMismatch(t *testing.T) {
	m, err := Parse([]byte(manifestText("declared-id", "1.0.0")))
	if err != nil {
		t.Fatal(err)
	}

	err = Validate(m, Options{ExpectedID: "actual-id"})
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("an id that disagrees with its directory must be rejected")
	}
	if !strings.Contains(err.Error(), "does not match") {
		t.Errorf("message = %v", err)
	}
}

func TestValidateRejectsRunnerMismatch(t *testing.T) {
	body := strings.Replace(manifestText("a-test-challenge", "1.0.0"),
		"    runner: go", "    runner: python", 1)
	m, err := Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}

	err = Validate(m, Options{})
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("runner must equal the language id in spec 1.0")
	}
}

func TestValidateRejectsUnsupportedSpecVersion(t *testing.T) {
	m, err := Parse([]byte(manifestText("a-test-challenge", "1.0.0")))
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a manifest from a future specification that still passed the
	// schema, to prove the build refuses rather than guesses.
	m.SpecVersion = "9.9"

	err = Validate(m, Options{})
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("an unsupported spec version must be rejected")
	}
}

func TestValidateRejectsMissingTestTree(t *testing.T) {
	dir := newPackage(t, "a-test-challenge", manifestText("a-test-challenge", "1.0.0"))
	if err := os.RemoveAll(filepath.Join(dir, "tests")); err != nil {
		t.Fatal(err)
	}

	_, err := LoadFromDir(dir)
	problems := problemsOf(t, err)
	if len(problems) == 0 {
		t.Fatal("a language without a test tree must be rejected")
	}
	if !strings.Contains(err.Error(), "does not exist or contains no files") {
		t.Errorf("message = %v", err)
	}
}

func TestValidateRejectsEmptyInstructions(t *testing.T) {
	dir := newPackage(t, "a-test-challenge", manifestText("a-test-challenge", "1.0.0"))
	if err := os.WriteFile(filepath.Join(dir, "README.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadFromDir(dir)
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("an empty instructions file must be rejected")
	}
}

func TestValidateRejectsPathTraversal(t *testing.T) {
	body := strings.Replace(manifestText("a-test-challenge", "1.0.0"),
		"    starter: starter/go", "    starter: ../../../etc", 1)
	m, err := Parse([]byte(body))
	if err != nil {
		// Rejection at the schema layer is equally correct: assert only that the
		// traversal never reaches the filesystem.
		if problems := problemsOf(t, err); len(problems) == 0 {
			t.Fatalf("expected a rejection, got %v", err)
		}
		return
	}
	if err := Validate(m, Options{}); err == nil {
		t.Fatal("parent traversal must be rejected")
	}
}

func TestValidateRejectsSymlink(t *testing.T) {
	dir := newPackage(t, "a-test-challenge", manifestText("a-test-challenge", "1.0.0"))

	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "starter", "go", "link.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := LoadFromDir(dir)
	problems := problemsOf(t, err)
	if len(problems) == 0 {
		t.Fatal("a symlink inside a package must be rejected")
	}
	if !strings.Contains(err.Error(), "symlink") {
		t.Errorf("message = %v", err)
	}
}

func TestValidateRejectsUnexpectedTopLevelEntry(t *testing.T) {
	dir := newPackage(t, "a-test-challenge", manifestText("a-test-challenge", "1.0.0"))
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte("all:\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadFromDir(dir)
	if problems := problemsOf(t, err); len(problems) == 0 {
		t.Fatal("an entry outside the package contract must be rejected")
	}
}

func TestValidateIgnoresDeveloperNoise(t *testing.T) {
	dir := newPackage(t, "a-test-challenge", manifestText("a-test-challenge", "1.0.0"))
	if err := os.WriteFile(filepath.Join(dir, ".DS_Store"), []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadFromDir(dir); err != nil {
		t.Fatalf(".DS_Store must not fail validation: %v", err)
	}
}

func TestProjectionsCarryTheRightFields(t *testing.T) {
	m, err := Parse([]byte(manifestText("a-test-challenge", "1.2.3")))
	if err != nil {
		t.Fatal(err)
	}

	identity := m.Challenge()
	if identity.ID != "a-test-challenge" || identity.Title != "A test challenge" {
		t.Errorf("Challenge projection = %+v", identity)
	}
	if identity.EstimatedTime == nil || *identity.EstimatedTime != 30 {
		t.Errorf("estimated time not projected: %+v", identity.EstimatedTime)
	}

	version := m.ChallengeVersion()
	if version.Version != "1.2.3" || version.SpecVersion != "1.0" {
		t.Errorf("Version projection = %+v", version)
	}
	if len(version.Languages) != 1 || version.Limits.TimeoutSeconds != 30 {
		t.Errorf("Version projection = %+v", version)
	}
}

func TestLanguageLookup(t *testing.T) {
	m, err := Parse([]byte(manifestText("a-test-challenge", "1.0.0")))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.LanguageByID("go"); !ok {
		t.Error("go should be declared")
	}
	if _, ok := m.LanguageByID("cobol"); ok {
		t.Error("cobol is not declared")
	}
	if ids := m.LanguageIDs(); len(ids) != 1 || ids[0] != "go" {
		t.Errorf("LanguageIDs = %v", ids)
	}
}

func TestMissingManifestIsReportedClearly(t *testing.T) {
	dir := t.TempDir()
	_, err := LoadFromDir(dir)
	if err == nil {
		t.Fatal("a directory without challenge.yaml must fail")
	}
	if !strings.Contains(err.Error(), "missing challenge.yaml") {
		t.Errorf("message = %v", err)
	}
}
