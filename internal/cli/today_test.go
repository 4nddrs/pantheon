package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/4nddrs/pantheon/internal/app"
	"github.com/4nddrs/pantheon/internal/catalog"
	"github.com/4nddrs/pantheon/internal/testkit"
	"github.com/4nddrs/pantheon/internal/today"
)

// withClock pins the runtime clock. The daily rule is date-dependent by design, so
// a test that could not choose the date could not test it.
func (i *installation) withClock(t *testing.T, at time.Time) *installation {
	t.Helper()
	base := i.ctx.NewApp
	i.ctx.NewApp = func() (*app.App, error) {
		runtime, err := base()
		if err != nil {
			return nil, err
		}
		runtime.Now = func() time.Time { return at }
		return runtime, nil
	}
	return i
}

// publishTwo writes a catalog with two challenges and syncs it, returning the
// catalog path.
func publishTwo(t *testing.T, inst *installation) string {
	t.Helper()
	root := t.TempDir()

	catalogPath, err := testkit.Publish(root,
		testkit.GoScriptChallenge("alpha-challenge", "1.0.0"),
		testkit.GoScriptChallenge("beta-challenge", "1.0.0"),
	)
	if err != nil {
		t.Fatal(err)
	}
	inst.writeConfig(t, "challenge:\n  source: "+catalogPath+"\n")

	if code, _, errOut := inst.run("sync"); code != ExitOK {
		t.Fatalf("sync exit = %d, stderr = %q", code, errOut)
	}
	return catalogPath
}

// expectedToday is the id the documented rule names, computed from the catalog
// file itself rather than from the command's output.
func expectedToday(t *testing.T, catalogPath string, at time.Time) string {
	t.Helper()

	cat, err := catalog.LoadFile(catalogPath)
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := today.Pick(cat, at)
	if !ok {
		t.Fatal("the fixture catalog has no challenge")
	}
	return entry.ID
}

func TestTodayIsStableWithinTheDay(t *testing.T) {
	inst := newInstallation(t)
	catalogPath := publishTwo(t, inst)
	inst.withClock(t, time.Date(2026, time.November, 27, 7, 30, 0, 0, time.UTC))

	code, morning, errOut := inst.run("today")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut)
	}

	want := expectedToday(t, catalogPath, time.Date(2026, time.November, 27, 7, 30, 0, 0, time.UTC))
	if !strings.Contains(morning, want) {
		t.Errorf("today should name %q:\n%s", want, morning)
	}
	if !strings.Contains(morning, "2026-11-27") {
		t.Errorf("today should show its date:\n%s", morning)
	}
	if !strings.Contains(morning, "pantheon start "+want) {
		t.Errorf("today should say how to start it:\n%s", morning)
	}

	// Late in the same local day is still the same day.
	inst.withClock(t, time.Date(2026, time.November, 27, 23, 45, 0, 0, time.UTC))
	code, evening, _ := inst.run("today")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if evening != morning {
		t.Errorf("the same date rendered differently:\n--- morning ---\n%s\n--- evening ---\n%s", morning, evening)
	}
}

func TestTodayRotatesOnTheNextDay(t *testing.T) {
	inst := newInstallation(t)
	catalogPath := publishTwo(t, inst)

	first := time.Date(2026, time.November, 27, 9, 0, 0, 0, time.UTC)
	second := time.Date(2026, time.November, 28, 9, 0, 0, 0, time.UTC)

	inst.withClock(t, first)
	code, todayOut, errOut := inst.run("today")
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, errOut)
	}

	inst.withClock(t, second)
	code, tomorrowOut, _ := inst.run("today")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}

	if todayOut == tomorrowOut {
		t.Fatalf("two consecutive days picked the same challenge:\n%s", todayOut)
	}
	if !strings.Contains(todayOut, expectedToday(t, catalogPath, first)) {
		t.Errorf("day one should name %q:\n%s", expectedToday(t, catalogPath, first), todayOut)
	}
	if !strings.Contains(tomorrowOut, expectedToday(t, catalogPath, second)) {
		t.Errorf("day two should name %q:\n%s", expectedToday(t, catalogPath, second), tomorrowOut)
	}
}

// TestTodayWorksOffline is the front-door promise: after one sync, the cached
// catalog is enough. The configured source is broken on purpose.
func TestTodayWorksOffline(t *testing.T) {
	inst := newInstallation(t)
	catalogPath := publishTwo(t, inst)

	inst.writeConfig(t, "challenge:\n  source: "+filepath.Join(t.TempDir(), "gone", "catalog.json")+"\n")

	at := time.Date(2026, time.November, 27, 9, 0, 0, 0, time.UTC)
	inst.withClock(t, at)

	code, out, errOut := inst.run("today")
	if code != ExitOK {
		t.Fatalf("today should work from the cache, exit = %d, stderr = %q", code, errOut)
	}
	want := expectedToday(t, catalogPath, at)
	if !strings.Contains(out, want) {
		t.Errorf("offline today should still name %q:\n%s", want, out)
	}
}

// TestTodayWithoutACatalogExplainsWhatToDo proves the command never invents a
// challenge: with nothing cached it says how to get a catalog.
func TestTodayWithoutACatalogExplainsWhatToDo(t *testing.T) {
	inst := newInstallation(t)

	code, out, _ := inst.run("today")
	if code != ExitFailure {
		t.Fatalf("exit = %d, want %d", code, ExitFailure)
	}
	if !strings.Contains(out, "pantheon sync") {
		t.Errorf("the message should point at sync:\n%s", out)
	}
}

// TestTodayWithAnEmptyCatalogDegrades covers the honest empty state: a catalog
// exists, but nothing in it can be suggested.
func TestTodayWithAnEmptyCatalogDegrades(t *testing.T) {
	inst := newInstallation(t)

	empty := filepath.Join(inst.root, "catalog", "catalog.json")
	if err := os.MkdirAll(filepath.Dir(empty), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{
  "schema_version": "1.0",
  "catalog_version": "0.1.0",
  "generated_at": "2026-11-27T00:00:00Z",
  "publisher": {"name": "Test"},
  "challenges": [
    {
      "id": "from-the-future",
      "version": "1.0.0",
      "spec_version": "99.0",
      "title": "From the future",
      "description": "A challenge this build cannot interpret.",
      "category": "algorithms",
      "difficulty": "beginner",
      "languages": ["go"],
      "tags": [],
      "estimated_time": 30,
      "package": {"url": "x.tar.gz", "format": "tar.gz", "size": 1, "sha256": "` + strings.Repeat("a", 64) + `"}
    }
  ]
}
`
	if err := os.WriteFile(empty, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	inst.writeConfig(t, "challenge:\n  source: "+empty+"\n")
	if code, _, errOut := inst.run("sync"); code != ExitOK {
		t.Fatalf("sync exit = %d, stderr = %q", code, errOut)
	}

	code, out, _ := inst.run("today")
	if code != ExitFailure {
		t.Fatalf("exit = %d, want %d", code, ExitFailure)
	}
	if !strings.Contains(out, "no challenge to suggest today") {
		t.Errorf("the empty state should say so:\n%s", out)
	}
	if !strings.Contains(out, "newer Pantheon") {
		t.Errorf("the empty state should name the cause:\n%s", out)
	}
}
