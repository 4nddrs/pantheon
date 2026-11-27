package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/4nddrs/pantheon/internal/app"
	"github.com/4nddrs/pantheon/internal/config"
	"github.com/4nddrs/pantheon/internal/ui"
)

// installation isolates the whole CLI: every directory Pantheon touches lives
// under a temporary root, so a test can never read or write the developer's real
// configuration.
type installation struct {
	ctx  *Context
	out  *bytes.Buffer
	errb *bytes.Buffer
	root string
}

func newInstallation(t *testing.T) *installation {
	t.Helper()

	root := t.TempDir()
	t.Setenv("PANTHEON_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("PANTHEON_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("PANTHEON_CACHE_HOME", filepath.Join(root, "cache"))
	// Keep the environment deterministic regardless of the developer's shell.
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	t.Setenv("NO_COLOR", "1")

	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	return &installation{
		ctx: &Context{
			Out:        out,
			Err:        errb,
			In:         strings.NewReader(""),
			Getenv:     os.Getenv,
			LookPath:   exec.LookPath,
			NewApp:     app.New,
			IsTerminal: false,
		},
		out:  out,
		errb: errb,
		root: root,
	}
}

func (i *installation) run(args ...string) (int, string, string) {
	i.out.Reset()
	i.errb.Reset()
	code := Execute(args, i.ctx)
	return code, i.out.String(), i.errb.String()
}

func (i *installation) writeConfig(t *testing.T, body string) string {
	t.Helper()
	dir := filepath.Join(i.root, "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeCatalog places a minimal valid catalog and returns its path.
func (i *installation) writeCatalog(t *testing.T) string {
	t.Helper()
	body := `{
  "schema_version": "1.0",
  "catalog_version": "0.1.0",
  "generated_at": "2026-11-27T00:00:00Z",
  "publisher": {"name": "Test"},
  "challenges": [
    {
      "id": "build-your-own-grep",
      "version": "1.0.0",
      "spec_version": "1.0",
      "title": "Build your own grep",
      "description": "Implement the matching core of grep.",
      "category": "low-level",
      "difficulty": "intermediate",
      "languages": ["go"],
      "tags": [],
      "estimated_time": 120,
      "package": {
        "url": "challenges/build-your-own-grep/1.0.0.tar.gz",
        "format": "tar.gz",
        "size": 10,
        "sha256": "` + strings.Repeat("a", 64) + `"
      }
    },
    {
      "id": "implement-a-hashmap",
      "version": "1.0.0",
      "spec_version": "1.0",
      "title": "Implement a hash map",
      "description": "Build a hash map from scratch.",
      "category": "data-structures",
      "difficulty": "beginner",
      "languages": ["go"],
      "tags": [],
      "estimated_time": 90,
      "package": {
        "url": "challenges/implement-a-hashmap/1.0.0.tar.gz",
        "format": "tar.gz",
        "size": 10,
        "sha256": "` + strings.Repeat("b", 64) + `"
      }
    }
  ]
}
`
	dir := filepath.Join(i.root, "catalog")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "catalog.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaultContextDetectsTheTerminal(t *testing.T) {
	// The binary decides between the interface and the pipe summary from this
	// flag. It is resolved from stdout, so `pantheon` in a terminal opens the
	// interface; a pipe gets the summary. Before this was wired, the interface was
	// unreachable from the shipped binary.
	out := &bytes.Buffer{}
	in := strings.NewReader("")

	interactive := contextFor(out, out, in, true)
	if !interactive.IsTerminal {
		t.Error("contextFor should keep an interactive flag")
	}
	if interactive.Out != out || interactive.In != in {
		t.Error("contextFor should forward the streams it was given")
	}

	batch := contextFor(out, out, in, false)
	if batch.IsTerminal {
		t.Error("contextFor should keep a non-interactive flag")
	}

	// And the real constructor must agree with the terminal detection it uses.
	if got, want := DefaultContext().IsTerminal, ui.IsTerminal(os.Stdout); got != want {
		t.Errorf("DefaultContext().IsTerminal = %v, want %v (from os.Stdout)", got, want)
	}
}

func TestVersionPrintsBuildInformation(t *testing.T) {
	inst := newInstallation(t)
	code, out, _ := inst.run("version")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out, "pantheon") || !strings.Contains(out, "go1") {
		t.Errorf("output = %q", out)
	}
}

func TestHelpListsEveryDocumentedCommand(t *testing.T) {
	inst := newInstallation(t)
	code, out, _ := inst.run("help")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	for _, command := range []string{
		"version", "config", "explore", "today", "start", "test", "history", "sync",
	} {
		if !strings.Contains(out, command) {
			t.Errorf("help output does not mention %q", command)
		}
	}
}

func TestBareInvocationInitialisesLocalStorage(t *testing.T) {
	inst := newInstallation(t)
	code, out, errOut := inst.run()
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut)
	}
	if !strings.Contains(out, "Code for the love of it") {
		t.Errorf("output = %q", out)
	}

	dbPath := filepath.Join(inst.root, "data", "pantheon.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("the database was not created: %v", err)
	}
	for _, dir := range []string{"data", "config", "cache"} {
		if _, err := os.Stat(filepath.Join(inst.root, dir)); err != nil {
			t.Errorf("directory %q was not created: %v", dir, err)
		}
	}
}

func TestConfigReportsResolutionAndStorage(t *testing.T) {
	inst := newInstallation(t)
	code, out, errOut := inst.run("config")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut)
	}
	for _, want := range []string{"configuration", "editor", "paths", "storage", "schema version"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestConfigInitWritesAFileThatConfigThenLoads(t *testing.T) {
	inst := newInstallation(t)

	code, out, _ := inst.run("config", "--init")
	if code != ExitOK || !strings.Contains(out, "wrote") {
		t.Fatalf("exit = %d, out = %q", code, out)
	}

	// A second --init must refuse rather than clobber a file the user may edit.
	code, _, errOut := inst.run("config", "--init")
	if code == ExitOK {
		t.Fatal("--init must refuse to overwrite an existing configuration")
	}
	if !strings.Contains(errOut, "already exists") {
		t.Errorf("stderr = %q", errOut)
	}

	code, out, _ = inst.run("config")
	if code != ExitOK {
		t.Fatalf("generated configuration is not loadable: exit = %d", code)
	}
	if !strings.Contains(out, "loaded") {
		t.Errorf("config should report the file as loaded:\n%s", out)
	}
}

func TestConfigJSONIsMachineReadable(t *testing.T) {
	inst := newInstallation(t)
	code, out, _ := inst.run("config", "--json")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}

	var report configReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if report.Theme != config.DefaultTheme {
		t.Errorf("theme = %q, want %q", report.Theme, config.DefaultTheme)
	}
	if report.Paths["storage"] == "" {
		t.Error("the storage path should be reported")
	}
	if report.Storage.SchemaVersion < 1 {
		t.Errorf("schema version = %d", report.Storage.SchemaVersion)
	}
}

func TestExploreWithoutSourceExplainsWhatToDo(t *testing.T) {
	inst := newInstallation(t)
	code, out, _ := inst.run("explore")
	if code != ExitFailure {
		t.Fatalf("exit = %d, want %d", code, ExitFailure)
	}
	if !strings.Contains(out, "challenge.source") {
		t.Errorf("the message must name the setting to change:\n%s", out)
	}
}

func TestExploreListsTheCatalog(t *testing.T) {
	inst := newInstallation(t)
	catalogPath := inst.writeCatalog(t)
	inst.writeConfig(t, "challenge:\n  source: "+catalogPath+"\n")

	code, out, errOut := inst.run("explore")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut)
	}
	if !strings.Contains(out, "build-your-own-grep") || !strings.Contains(out, "implement-a-hashmap") {
		t.Errorf("output = %q", out)
	}
	if !strings.Contains(out, "2h") {
		t.Errorf("estimated time not rendered:\n%s", out)
	}
}

func TestExploreFilters(t *testing.T) {
	inst := newInstallation(t)
	catalogPath := inst.writeCatalog(t)
	inst.writeConfig(t, "challenge:\n  source: "+catalogPath+"\n")

	code, out, _ := inst.run("explore", "--difficulty", "beginner")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if strings.Contains(out, "build-your-own-grep") {
		t.Error("the filter should have removed the intermediate challenge")
	}
	if !strings.Contains(out, "implement-a-hashmap") {
		t.Errorf("output = %q", out)
	}
}

func TestExploreEmitsJSON(t *testing.T) {
	inst := newInstallation(t)
	catalogPath := inst.writeCatalog(t)
	inst.writeConfig(t, "challenge:\n  source: "+catalogPath+"\n")

	code, out, _ := inst.run("explore", "--json")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("output is not a JSON array: %v\n%s", err, out)
	}
	if len(entries) != 2 {
		t.Errorf("entries = %d, want 2", len(entries))
	}
}

func TestExploreRejectsABrokenCatalog(t *testing.T) {
	inst := newInstallation(t)
	broken := filepath.Join(inst.root, "catalog", "catalog.json")
	if err := os.MkdirAll(filepath.Dir(broken), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(broken, []byte(`{"schema_version":"1.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	inst.writeConfig(t, "challenge:\n  source: "+broken+"\n")

	code, _, errOut := inst.run("explore")
	if code != ExitFailure {
		t.Fatalf("exit = %d, want %d", code, ExitFailure)
	}
	if !strings.Contains(errOut, "schema") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestHistoryIsEmptyButHonest(t *testing.T) {
	inst := newInstallation(t)
	code, out, errOut := inst.run("history")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut)
	}
	if !strings.Contains(out, "Nothing recorded yet") {
		t.Errorf("output = %q", out)
	}
}

func TestHistoryJSONShape(t *testing.T) {
	inst := newInstallation(t)
	code, out, _ := inst.run("history", "--json")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	var payload struct {
		Workspaces []any `json:"workspaces"`
		Sessions   int   `json:"session_count"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if payload.Workspaces == nil {
		t.Error("workspaces should be an empty array, not null")
	}
}

func TestTestOutsideAWorkspaceExplainsItself(t *testing.T) {
	inst := newInstallation(t)
	code, _, errOut := inst.run("test", "--workspace", t.TempDir())
	if code != ExitFailure {
		t.Fatalf("exit = %d, want %d", code, ExitFailure)
	}
	if !strings.Contains(errOut, "not inside a Pantheon workspace") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestRemoteSourceNeedsSyncFirst(t *testing.T) {
	inst := newInstallation(t)
	inst.writeConfig(t, "challenge:\n  source: https://example.org/catalog.json\n")

	code, out, _ := inst.run("explore")
	if code != ExitFailure {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out, "pantheon sync") {
		t.Errorf("the message should point at sync:\n%s", out)
	}
}

func TestExploreWithoutAnyCatalogSuggestsSync(t *testing.T) {
	inst := newInstallation(t)
	code, out, _ := inst.run("explore")
	if code != ExitFailure {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out, "pantheon sync") {
		t.Errorf("the message should point at sync:\n%s", out)
	}
}
