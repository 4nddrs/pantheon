package today

import (
	"testing"
	"time"

	"github.com/4nddrs/pantheon/internal/catalog"
)

// catalogOf builds a catalog from ids in the given order. Deliberately unsorted:
// the rule must not depend on the order a catalog happens to be written in.
func catalogOf(ids ...string) *catalog.Catalog {
	entries := make([]catalog.Entry, 0, len(ids))
	for _, id := range ids {
		entries = append(entries, catalog.Entry{
			ID: id, Version: "1.0.0", SpecVersion: "1.0",
			Title: id, Description: id, Category: "algorithms", Difficulty: "beginner",
			Languages: []string{"go"},
		})
	}
	return &catalog.Catalog{SchemaVersion: "1.0", CatalogVersion: "0.1.0", Challenges: entries}
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 9, 30, 0, 0, time.UTC)
}

func TestSameDatePicksTheSameChallenge(t *testing.T) {
	cat := catalogOf("implement-a-hashmap", "build-your-own-grep", "build-your-own-shell")

	first, ok := Pick(cat, date(2026, time.November, 27))
	if !ok {
		t.Fatal("a populated catalog should have a pick")
	}

	// The catalog is rebuilt in a different order, as a sync would: the answer
	// must not move.
	reordered := catalogOf("build-your-own-shell", "implement-a-hashmap", "build-your-own-grep")
	second, ok := Pick(reordered, date(2026, time.November, 27))
	if !ok || first.ID != second.ID {
		t.Fatalf("same date picked %q then %q", first.ID, second.ID)
	}

	// A different instant on the same local day is still the same day.
	evening := time.Date(2026, time.November, 27, 23, 59, 0, 0, time.UTC)
	third, _ := Pick(cat, evening)
	if third.ID != first.ID {
		t.Errorf("the same calendar date picked %q in the morning and %q at night", first.ID, third.ID)
	}
}

func TestThePickRotatesAndCoversEveryChallengeBeforeRepeating(t *testing.T) {
	cat := catalogOf("c", "a", "b")
	start := date(2026, time.November, 27)
	order := Order(cat)

	// The rule, restated as an oracle: day n's challenge is the (day + n)th id in
	// the catalog's id order. This catches an off-by-one or a shifted phase.
	for offset := 0; offset < 3; offset++ {
		entry, ok := Pick(cat, start.AddDate(0, 0, offset))
		if !ok {
			t.Fatalf("day +%d had no pick", offset)
		}
		want := order[(DayNumber(start)+offset)%len(order)].ID
		if entry.ID != want {
			t.Errorf("day +%d picked %q, want %q", offset, entry.ID, want)
		}
	}

	seen := map[string]bool{}
	for offset := 0; offset < 3; offset++ {
		entry, _ := Pick(cat, start.AddDate(0, 0, offset))
		if seen[entry.ID] {
			t.Fatalf("a challenge repeated before the rotation completed at +%d", offset)
		}
		seen[entry.ID] = true
	}

	first, _ := Pick(cat, start)
	next, _ := Pick(cat, start.AddDate(0, 0, 3))
	if next.ID != first.ID {
		t.Errorf("after a full rotation the pick should return to %q, got %q", first.ID, next.ID)
	}

	// Consecutive days are always different while more than one challenge exists.
	previous := ""
	for offset := 0; offset < 30; offset++ {
		entry, _ := Pick(cat, start.AddDate(0, 0, offset))
		if entry.ID == previous {
			t.Fatalf("day +%d repeated %q", offset, entry.ID)
		}
		previous = entry.ID
	}
}

func TestASingleChallengeIsTheWholeCatalog(t *testing.T) {
	cat := catalogOf("only-one")
	for offset := 0; offset < 3; offset++ {
		entry, ok := Pick(cat, date(2026, time.November, 27).AddDate(0, 0, offset))
		if !ok || entry.ID != "only-one" {
			t.Fatalf("offset %d = %q, %v", offset, entry.ID, ok)
		}
	}
}

func TestAnEmptyCatalogDegradesInsteadOfPanicking(t *testing.T) {
	cases := map[string]*catalog.Catalog{
		"nil":       nil,
		"no entry":  catalogOf(),
		"no length": {SchemaVersion: "1.0", CatalogVersion: "0.1.0"},
	}

	for name, cat := range cases {
		t.Run(name, func(t *testing.T) {
			if entry, ok := Pick(cat, date(2026, time.November, 27)); ok {
				t.Fatalf("expected no pick, got %q", entry.ID)
			}
		})
	}
}

func TestUnsupportedSpecificationsAreNotPickable(t *testing.T) {
	cat := catalogOf("supported")
	cat.Challenges = append(cat.Challenges, catalog.Entry{
		ID: "from-the-future", Version: "1.0.0", SpecVersion: "99.0",
		Title: "from-the-future", Category: "algorithms", Difficulty: "beginner",
		Languages: []string{"go"},
	})

	for offset := 0; offset < 4; offset++ {
		entry, ok := Pick(cat, date(2026, time.November, 27).AddDate(0, 0, offset))
		if !ok || entry.ID != "supported" {
			t.Fatalf("offset %d picked %q, want the only supported challenge", offset, entry.ID)
		}
	}
}

func TestTheNewestVersionIsTheOnePicked(t *testing.T) {
	cat := &catalog.Catalog{
		SchemaVersion: "1.0", CatalogVersion: "0.1.0",
		Challenges: []catalog.Entry{
			{ID: "a", Version: "1.0.0", SpecVersion: "1.0", Languages: []string{"go"}},
			{ID: "a", Version: "1.2.0", SpecVersion: "1.0", Languages: []string{"go"}},
			{ID: "a", Version: "1.1.0", SpecVersion: "1.0", Languages: []string{"go"}},
		},
	}

	entry, ok := Pick(cat, date(2026, time.November, 27))
	if !ok || entry.Version != "1.2.0" {
		t.Fatalf("picked version %q, want 1.2.0", entry.Version)
	}
}

func TestDayNumberCountsCalendarDaysNotInstants(t *testing.T) {
	if got := DayNumber(time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC)); got != 0 {
		t.Errorf("1970-01-01 = %d, want 0", got)
	}
	if got := DayNumber(time.Date(1970, time.January, 2, 0, 0, 0, 0, time.UTC)); got != 1 {
		t.Errorf("1970-01-02 = %d, want 1", got)
	}
	if got := DayNumber(time.Date(2026, time.November, 27, 0, 0, 0, 0, time.UTC)); got != 20784 {
		t.Errorf("2026-11-27 = %d, want 20784", got)
	}

	// One second before and one second after local midnight are different days.
	location := time.FixedZone("test", -5*60*60)
	before := time.Date(2026, time.November, 27, 23, 59, 59, 0, location)
	after := time.Date(2026, time.November, 28, 0, 0, 1, 0, location)
	if DayNumber(after)-DayNumber(before) != 1 {
		t.Errorf("midnight should advance exactly one day, got %d", DayNumber(after)-DayNumber(before))
	}

	// Daylight saving in the user's zone must not lose or add a day.
	next := time.Date(2026, time.March, 30, 12, 0, 0, 0, time.FixedZone("cet", 2*60*60))
	previous := time.Date(2026, time.March, 29, 12, 0, 0, 0, time.FixedZone("cet", 1*60*60))
	if DayNumber(next)-DayNumber(previous) != 1 {
		t.Errorf("a DST change moved the day number by %d", DayNumber(next)-DayNumber(previous))
	}
}

func TestDateIsTheLocalCalendarDate(t *testing.T) {
	at := time.Date(2026, time.November, 27, 0, 30, 0, 0, time.UTC)
	if got := Date(at); got != "2026-11-27" {
		t.Errorf("Date = %q", got)
	}
}
