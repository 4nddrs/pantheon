package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/4nddrs/pantheon/internal/workspace"
)

// TestEndToEnd is the phase's acceptance proof: synchronise a catalog, discover
// a challenge, install it, create a workspace, run the suite, fail it, fix it,
// pass it, and find the record afterwards.
func TestEndToEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows execution is untested; see docs/SECURITY.md §4")
	}
	if testing.Short() {
		t.Skip("end-to-end test builds Go code")
	}

	inst := newInstallation(t)
	root := t.TempDir()
	catalogPath, err := testkitPublish(root)
	if err != nil {
		t.Fatal(err)
	}
	inst.writeConfig(t, "challenge:\n  source: "+catalogPath+"\n")

	// 1. Synchronise.
	code, out, errOut := inst.run("sync")
	if code != ExitOK {
		t.Fatalf("sync exit = %d, stderr = %q", code, errOut)
	}
	if !strings.Contains(out, "fixture-challenge") {
		t.Fatalf("sync should report the added challenge:\n%s", out)
	}

	// 2. Discover.
	code, out, _ = inst.run("explore")
	if code != ExitOK || !strings.Contains(out, "fixture-challenge") {
		t.Fatalf("explore exit = %d, out = %q", code, out)
	}

	// 3. Start a workspace.
	code, out, errOut = inst.run("start", "fixture-challenge", "--no-editor")
	if code != ExitOK {
		t.Fatalf("start exit = %d, stderr = %q", code, errOut)
	}
	if !strings.Contains(out, "downloaded and verified") {
		t.Errorf("start should report that the package was verified:\n%s", out)
	}

	sandboxRoot := filepath.Join(inst.root, "data", "workspaces", "fixture-challenge")
	if _, err := os.Stat(filepath.Join(sandboxRoot, workspace.StateFile)); err != nil {
		t.Fatalf("workspace state file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sandboxRoot, "main.go")); err != nil {
		t.Fatalf("starter not copied: %v", err)
	}

	// 4. The shipped starter must fail its own suite. The first run of a challenge
	// version asks for consent (ADR-014); --yes is the acceptance.
	code, out, _ = inst.run("test", "--workspace", sandboxRoot, "--yes")
	if code != ExitFailure {
		t.Fatalf("test on the starter exit = %d, want %d\n%s", code, ExitFailure, out)
	}
	if !strings.Contains(out, "failed") {
		t.Errorf("output should report a failure:\n%s", out)
	}

	// 5. A correct solution passes. No --yes here: the acceptance above is
	// remembered for this challenge version.
	if err := os.WriteFile(filepath.Join(sandboxRoot, "main.go"), []byte(testkitSolution()), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = inst.run("test", "--workspace", sandboxRoot)
	if code != ExitOK {
		t.Fatalf("test on a solution exit = %d, stderr = %q\n%s", code, errOut, out)
	}
	if !strings.Contains(out, "passed") {
		t.Errorf("output should report success:\n%s", out)
	}

	// 6. The cache knows the package is in use.
	code, out, _ = inst.run("cache", "list")
	if code != ExitOK {
		t.Fatalf("cache list exit = %d", code)
	}
	if !strings.Contains(out, "fixture-challenge") || !strings.Contains(out, "yes") {
		t.Errorf("cache list should mark the package in use:\n%s", out)
	}

	// 7. Cleaning must not remove content a workspace depends on.
	code, out, _ = inst.run("cache", "clean")
	if code != ExitOK {
		t.Fatalf("cache clean exit = %d", code)
	}
	if !strings.Contains(out, "kept") {
		t.Errorf("cache clean should keep the in-use package:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(inst.root, "data", "challenges", "fixture-challenge", "1.0.0")); err != nil {
		t.Fatalf("in-use package was deleted: %v", err)
	}

	// 8. Starting again must refuse rather than overwrite.
	code, out, _ = inst.run("start", "fixture-challenge", "--no-editor")
	if code != ExitFailure {
		t.Fatalf("a second start exit = %d, want %d", code, ExitFailure)
	}
	if !strings.Contains(out, "already exists") {
		t.Errorf("the refusal should be explicit:\n%s", out)
	}

	// 9. The work and the record survived.
	if data, err := os.ReadFile(filepath.Join(sandboxRoot, "main.go")); err != nil {
		t.Fatal(err)
	} else if !strings.Contains(string(data), "ToUpper") {
		t.Error("the user's code was overwritten")
	}

	code, out, _ = inst.run("history")
	if code != ExitOK {
		t.Fatalf("history exit = %d", code)
	}
	if !strings.Contains(out, "completed") {
		t.Errorf("history should show the completed workspace:\n%s", out)
	}
}

// TestOfflineSyncUsesTheCachedCatalog proves offline access survives a broken
// source: the catalog already synchronised keeps working.
func TestOfflineSyncUsesTheCachedCatalog(t *testing.T) {
	inst := newInstallation(t)
	root := t.TempDir()
	catalogPath, err := testkitPublish(root)
	if err != nil {
		t.Fatal(err)
	}
	inst.writeConfig(t, "challenge:\n  source: "+catalogPath+"\n")

	if code, _, errOut := inst.run("sync"); code != ExitOK {
		t.Fatalf("first sync exit = %d, stderr = %q", code, errOut)
	}

	// Point the source at something that does not exist.
	inst.writeConfig(t, "challenge:\n  source: "+filepath.Join(root, "gone", "catalog.json")+"\n")

	code, out, _ := inst.run("sync")
	if code != ExitOK {
		t.Fatalf("offline sync should succeed with a warning, exit = %d", code)
	}
	if !strings.Contains(out, "Offline") {
		t.Errorf("output should say it is offline:\n%s", out)
	}

	code, out, _ = inst.run("explore")
	if code != ExitOK {
		t.Fatalf("explore should work offline, exit = %d", code)
	}
	if !strings.Contains(out, "fixture-challenge") {
		t.Errorf("the cached catalog should still list the challenge:\n%s", out)
	}
}

// TestCorruptPackageIsNotInstalled proves a tampered package never becomes
// visible: the SHA-256 in the catalog is the gate.
func TestCorruptPackageIsNotInstalled(t *testing.T) {
	inst := newInstallation(t)
	root := t.TempDir()
	catalogPath, err := testkitPublish(root)
	if err != nil {
		t.Fatal(err)
	}

	pkg := filepath.Join(filepath.Dir(catalogPath), "challenges", "fixture-challenge", "1.0.0.tar.gz")
	if err := os.WriteFile(pkg, []byte("this is not the package that was published"), 0o644); err != nil {
		t.Fatal(err)
	}
	inst.writeConfig(t, "challenge:\n  source: "+catalogPath+"\n")

	if code, _, errOut := inst.run("sync"); code != ExitOK {
		t.Fatalf("sync exit = %d, stderr = %q", code, errOut)
	}

	code, _, errOut := inst.run("start", "fixture-challenge", "--no-editor")
	if code != ExitFailure {
		t.Fatalf("start with a corrupted package exit = %d, want %d", code, ExitFailure)
	}
	if !strings.Contains(errOut, "checksum") && !strings.Contains(errOut, "size") {
		t.Errorf("the error should name the integrity failure, got %q", errOut)
	}

	if _, err := os.Stat(filepath.Join(inst.root, "data", "challenges", "fixture-challenge")); err == nil {
		t.Fatal("a corrupted package must not appear in the cache")
	}
	if _, err := os.Stat(filepath.Join(inst.root, "data", "workspaces", "fixture-challenge")); err == nil {
		t.Fatal("no workspace should be created from an unverified package")
	}
}
