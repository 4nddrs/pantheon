package security

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateRelativePathAcceptsContainedPaths(t *testing.T) {
	for _, p := range []string{
		"README.md",
		"starter/go/main.go",
		"a/b/c/d.txt",
		".hidden/file",
		"with-hyphen_and.dot/file",
	} {
		if err := ValidateRelativePath(p); err != nil {
			t.Errorf("%q should be accepted: %v", p, err)
		}
	}
}

func TestValidateRelativePathRejectsEscapes(t *testing.T) {
	cases := map[string]string{
		"empty":          "",
		"absolute":       "/etc/passwd",
		"parent":         "../secrets",
		"nested parent":  "starter/../../secrets",
		"backslash":      `starter\go`,
		"drive":          `C:\Windows`,
		"double slash":   "starter//go",
		"trailing slash": "starter/",
		"current dir":    "./starter",
		"null byte":      "starter/go\x00",
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			if err := ValidateRelativePath(p); err == nil {
				t.Fatalf("%q must be rejected", p)
			}
		})
	}
}

func TestJoinWithinStaysInsideRoot(t *testing.T) {
	root := t.TempDir()

	got, err := JoinWithin(root, "starter/go")
	if err != nil {
		t.Fatal(err)
	}
	if !IsContained(root, got) {
		t.Fatalf("%q is not inside %q", got, root)
	}
}

func TestJoinWithinRejectsSiblingPrefix(t *testing.T) {
	// The classic bug: "/data/x-evil" starts with "/data/x" but is not inside it.
	base := t.TempDir()
	root := filepath.Join(base, "x")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := JoinWithin(root, "../x-evil/file"); !errors.Is(err, ErrNotContained) && err == nil {
		t.Fatal("a sibling with a shared prefix must not be accepted")
	}
}

func TestIsContained(t *testing.T) {
	root := "/data/workspaces"
	if !IsContained(root, "/data/workspaces/a") {
		t.Error("a child should be contained")
	}
	if !IsContained(root, root) {
		t.Error("the root should contain itself")
	}
	if IsContained(root, "/data/workspaces-evil/a") {
		t.Error("a shared prefix is not containment")
	}
	if IsContained(root, "/elsewhere") {
		t.Error("an unrelated path is not contained")
	}
}

func TestFindSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "target.txt")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "nested", "link.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	links, err := FindSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0] != "nested/link.txt" {
		t.Fatalf("links = %v", links)
	}
}

func TestFindSymlinksFindsNoneInACleanTree(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	links, err := FindSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 0 {
		t.Errorf("links = %v, want none", links)
	}
}
