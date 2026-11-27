# ADR-013: Daily challenge selection

**Status:** Accepted
**Date:** 2026-11-27

## Context

`pantheon today` and the home screen needed a rule for "which challenge is today's"
before either could be honest. The command shipped as a named gap (`exit 3`) exactly
because any plausible-looking pick would have been a lie about a rule nobody had
agreed on.

The brief fixes the constraints:

- It must work from the **cached** catalog: no network, no account, no server.
- It must be **stable within a day** and **change the next day**.
- It must not become gamification. No streaks, no counters, no "come back tomorrow
  or lose your progress", nothing stored.

That leaves one real design question: how a date maps to a challenge, and what the
rule promises when the catalog changes, when it is empty, or when the machine's
timezone is not UTC.

## Decision

**The pick is a rotation over the catalog's id order, indexed by the local calendar
date.**

```
entries = the newest supported version of every challenge, sorted by id
index   = (days since 1970-01-01, of the local date) mod len(entries)
today   = entries[index]
```

The implementation is `internal/today/today.go`; the whole rule is one modulo.

### Why a rotation instead of a hash

Hashing the date (`sha256(date) mod n`) is the obvious first idea, and it fails the
one promise users actually notice: two consecutive days can collide, so "a different
challenge tomorrow" is true only by luck. With a rotation the index advances by
exactly one per day, which gives three properties for free:

1. **Tomorrow is a different challenge** whenever the catalog holds more than one.
2. **Full coverage before any repeat**: every challenge appears once per cycle, so
   the rotation is fair without a server tracking who saw what.
3. **The rule is auditable by hand**: a reader can point at a date and know which
   index it lands on.

What it gives up: adding or removing a challenge reshuffles which challenge falls on
which day. That is acceptable because the catalog only changes through an explicit
`pantheon sync`, and it is stated rather than hidden.

### Calendar dates, not instants

The rule's input is a calendar date in the user's own location, so "today" ends at
their local midnight rather than at UTC midnight. The date components are rebuilt at
midnight UTC before the day count, so a daylight-saving transition cannot add or
subtract a day, and the arithmetic is identical on every platform.

Two machines in different timezones can therefore disagree about today's challenge
for a few hours. That is correct: it is not one global day, it is *their* day.
Nothing is stored, so there is no disagreement to reconcile.

### What the rule refuses to do

- **No network.** `today` reads the cached catalog only. A front door that silently
  fetches is a front door that hangs on a train, and it would make the answer depend
  on a fetch instead of a date.
- **No history.** The rule is a pure function of (catalog, date). It cannot know what
  you did yesterday, so it cannot reward you for coming back. A streak counter would
  need storage and a reason to make you feel bad.
- **No personalisation.** Every user with the same catalog and the same date sees the
  same challenge. There is no account to personalise against, and inventing a local
  "profile" would be gamification wearing a different hat.
- **No pretending with an empty catalog.** When nothing in the catalog can be run by
  this build, the command explains why and exits `1`. It does not pick a challenge it
  cannot install, and it does not print a cheerful nothing.

## Alternatives considered

**A random pick seeded by the date.** Rejected: it needs a seed source and it does
not give the "different tomorrow" guarantee that a rotation gives for free.

**A hash of the date, as sketched in `ROADMAP.md`.** Rejected for the collision
reason above. Recorded here because the roadmap named it first; this ADR supersedes
that line.

**Hash of `date + challenge id`, taking the minimum.** This is the most stable under
catalog edits — adding a challenge only changes the answer if the new entry wins — but
consecutive days can repeat, and the guarantee users notice is "something new today".

**Personal history (weighted toward what you have not done).** Rejected: it needs
storage, it makes the answer depend on the machine rather than the date, and it turns
a suggestion into a progress system.

**Selection on the home screen only.** Rejected: a non-interactive `pantheon today`
is what makes the rule scriptable, testable, and usable from a shell prompt. The TUI
then reuses the same function rather than growing a second rule.

## Consequences

- `pantheon today` works offline, in a pipe, with no configuration beyond one sync.
- The home screen leads with the same suggestion, one keystroke (`t`) from the
  challenge screen, and everything that was there before stays.
- Tests can pin the date, because the rule takes the clock as an argument and the TUI
  takes an injectable clock. `internal/today` has no I/O to fake.
- A catalog with one challenge is a rotation of one: the same challenge every day,
  which is the honest answer rather than a fake one.
- The rule is content-sensitive: after a `sync` that changes the catalog's ids, the
  same date may name a different challenge. Documented in `docs/CLI.md`.

## Status

Accepted. Implemented in `internal/today`, used by `internal/cli/today.go` and the
home screen in `internal/tui/home.go`.
