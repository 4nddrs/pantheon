// Package today implements the daily challenge rule: which challenge belongs to
// a local calendar date.
//
// The rule is deliberately small, pure and boring. It reads no clock, performs no
// I/O, keeps no history and never contacts anyone. Given the same catalog and the
// same date it returns the same challenge on every machine, and it cannot count a
// streak because it does not remember yesterday.
//
// See docs/adr/ADR-013-daily-challenge-selection.md.
package today

import (
	"sort"
	"time"

	"github.com/4nddrs/pantheon/internal/catalog"
)

// DateFormat is the calendar date form shown to users.
const DateFormat = "2006-01-02"

// Date returns the calendar date of at in at's own location. The daily rule
// speaks calendar dates, not instants: "today" ends at the user's local midnight,
// not at UTC midnight.
func Date(at time.Time) string { return at.Format(DateFormat) }

// DayNumber is the number of calendar days between 1970-01-01 and the date of at,
// counted in at's own location.
//
// The date components are rebuilt at midnight UTC before converting, so the result
// is the ordinal of the calendar date itself: two instants on the same local day
// map to the same number, and daylight saving cannot add or remove a day.
func DayNumber(at time.Time) int {
	year, month, day := at.Date()
	return int(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// Pick returns the challenge for the date of at.
//
// Entries are the newest supported version of every challenge, ordered by id, so
// the answer depends on the catalog's content and not on the order it happened to
// be written in. The pick is entries[DayNumber(at) mod len(entries)]: consecutive
// days advance by exactly one, so tomorrow is a different challenge whenever the
// catalog holds more than one, and every challenge is shown before any repeats.
//
// The second result is false when the catalog lists no challenge this build can
// run; that is an empty state to explain, not an error.
func Pick(cat *catalog.Catalog, at time.Time) (catalog.Entry, bool) {
	entries := Order(cat)
	if len(entries) == 0 {
		return catalog.Entry{}, false
	}
	return entries[DayNumber(at)%len(entries)], true
}

// Order returns the catalog's pickable entries: one version per challenge, newest
// supported version, sorted by id. It is exported because it is the total order
// the daily rule is defined against, and a reader of the rule should be able to
// see it without reimplementing it.
func Order(cat *catalog.Catalog) []catalog.Entry {
	if cat == nil {
		return nil
	}
	entries := cat.Latest()
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	return entries
}
