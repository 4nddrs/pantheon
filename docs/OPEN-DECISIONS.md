# Unresolved Architectural Decisions

Decisions that Phase 01 cannot settle because they depend on information outside the documents: product intent, hosting, or a choice the maintainer must make.

Each entry states what it blocks, so nothing is silently decided by default. When resolved, it becomes an ADR.

---

## UD-01 — Go module path and hosting

**Status: resolved** — [ADR-015](adr/ADR-015-repository-identity.md): the path stays
`github.com/4nddrs/pantheon` for v1, and is revisited only before a tag or a first
third-party import.

**Blocks:** M0 (`go.mod` cannot be written honestly without it).

**Question.** What is the canonical import path, and where does each repository live?

**Options.**

| Option | Trade-off |
| --- | --- |
| `github.com/<user>/pantheon` | Immediate; couples the module path to a personal account, painful to move later |
| `github.com/pantheon-code/pantheon` | Organization-shaped from day one; requires creating the org first |
| A vanity domain (`pantheon.dev/pantheon`) | Best long-term stability, adds DNS and a `go-import` endpoint to maintain |

**Recommendation.** Decide before the first commit; module paths are the single hardest thing to change in a Go project. If an organization is planned at all, create it now — a path change later breaks every downstream import and every `go install` instruction in the docs.

> **Provisional resolution (Phase 03).** `github.com/4nddrs/pantheon` was used to unblock implementation. Nothing external consumes it yet and there is no published release, so it remains cheap to change — but every later change costs more. Settle this before the first tag.

---

## UD-02 — Bubble Tea v1 or v2

**Blocks:** M0 (`go.mod`), M7.

**Question.** Pin the stable v1 line, or adopt v2?

**Consideration.** v2 brings a cleaner API and better rendering internals; v1 has a larger body of examples and stable `teatest` support. Adopting v2 early is cheaper than migrating later, *if* its testing story is adequate — `teatest` parity is the deciding factor, not the API aesthetics.

**Recommendation.** Verify `teatest` support for the chosen major **before** writing any view code. Choose the version whose golden-file testing story is complete; testing quality outranks API modernity for a UI that is the product's face.

---

## UD-03 — What does `submit` mean without a backend?

**Status: resolved as option D** — there is no `submit` verb. `pantheon test` records
the attempt, and a clean pass moves the workspace to `completed`; `pantheon history`
is the record. The boundary between "trying" and "finished" lives in the recorded
state, not in a second verb that would run the same suite under a different label. If
a deliberate "I'm done" moment is ever wanted, option A is additive: a verb that runs
the same suite and marks completion explicitly, with no change to what is stored now.

**Blocks:** M8. **This was the most important product decision still open.**

**Question.** Given no server, no account, and no leaderboard, does `submit` differ from `test`?

**Options.**

| Option | Consequence |
| --- | --- |
| **A. `submit` = full suite + mark complete locally** | Honest, simple, ships. `test` becomes "quick iteration", `submit` becomes "commit to the record". |
| **B. `submit` = export a verifiable artifact** (signed result, shareable) | Gives the user something to keep or show, which answers "what closes the loop". Adds a signing/verification design. |
| **C. `submit` = prepare a PR to a showcase gallery** | Social, contradicts "no social features", needs hosting. |
| **D. Remove `submit`; `test` records everything** | Simplest CLI. Loses the psychological boundary between trying and finishing. |

**Recommendation.** A for v1, with the result record designed so B is additive later. The distinction between "I'm trying" and "I'm done" is worth a verb; a fabricated remote submit is not.

---

## UD-04 — One language or several per challenge in Spec 1.0?

**Blocks:** M1 (the reference challenge's shape).

**Question.** Does the reference challenge declare only Go, or Go + C?

**Consideration.** The brief requires "one or more supported languages", which permits one. Declaring one validates the contract with a fifth of the authoring cost.

**Recommendation.** One. The schema already supports many; the *content policy* should start at one and grow per challenge on demonstrated demand. This is the single cheapest way to avoid risk R2.

---

## UD-05 — Workspace upgrade policy

**Blocks:** M3 (the state model), M9 (the flow).

**Question.** A new challenge version exists; the user has an old pinned workspace. What happens?

**Options.** (a) Nothing until the user asks; (b) prompt on `pantheon`, creating `workspaces/<id>@<version>/`; (c) show a diff of starter changes; (d) auto-migrate with a backup.

**Recommendation.** (a) + (b), never (d). Pin the upgrade flow's *existence* in the state model at M3 even if the UI ships later — adding a version field afterwards requires a migration and a backfill.

---

## UD-06 — Isolation backend for v1

**Blocks:** M9 (what the consent notice promises).

**Question.** Ship `none` with honest wording, or `none` plus a best-effort `sandbox-exec`/`bubblewrap` where available?

**Consideration.** Best-effort isolation creates two behaviours to test and document, and a false sense of safety when it silently degrades. Honest `none` is simpler and matches ADR-008's posture.

**Recommendation.** `none` for v1, with the `Isolation` interface present and unused. Add backends when there is a mechanism to verify they are active and a way to *say so* in the UI.

---

## UD-07 — License

**Status: resolved** — [ADR-015](adr/ADR-015-repository-identity.md): MIT for the code
and for the challenge content, matching the manifests that already declare it. Both
repositories carry `LICENSE`.

**Blocks:** any public release, and the content repository's per-challenge `license` field (which references it).

**Question.** Code license and content license, chosen separately. Code and challenge content almost always want different licenses — content often wants prose/data terms, not a software license.

**Recommendation.** Decide both before publishing anything. A challenge manifest declaring `license: MIT` while the repository has no LICENSE file is a contradiction users will notice.

---

## UD-08 — Package signing

**Blocks:** nothing in v1; recorded so it is not forgotten.

**Question.** Is SHA-256 from a mutable catalog sufficient, or should packages be signed (minisign / Sigstore) so integrity survives a compromised origin?

**Consideration.** SHA-256 protects against corrupted transfers and accidental mutation. It does not protect against a compromised catalog. Signing does, at the cost of a key-management story.

**Recommendation.** Defer, but design the catalog so a `signature` field is additive.

---

## UD-09 — Granularity of content versioning

**Blocks:** M1.

**Question.** Does a typo in `hints.md` require a new challenge version?

**Consideration.** Immutability is a security property for *tests* and *starters* (they affect what runs). Instructions and hints do not execute. Making everything immutable makes every typo a version bump; making everything mutable breaks the integrity story.

**Recommendation.** Split the version: immutable *executable* content (manifest, starter, tests) and independently versioned *prose* (README, hints) fetched as optional extras. If that is too much for v1, keep one version and accept that typo fixes cost a version bump — but decide deliberately rather than by omission.

---

## UD-10 — Challenge ID namespace for future multi-source catalogs

**Blocks:** nothing in v1; recorded for schema foresight.

**Question.** With one source, IDs are flat (`build-your-own-shell`). With N sources, collisions are inevitable.

**Recommendation.** Reserve the possibility now: document that IDs are opaque strings and that a future source qualifier would live in the catalog, not in the ID. Do not implement namespacing in v1.

---

## UD-11 — How a challenge is executed and judged

**Status: resolved** — [ADR-011](adr/ADR-011-challenge-execution-model.md): both the
suite and the script model are supported, and the manifest declares which one a
challenge uses. Recorded here so the reasoning below is not reopened by accident.

**Blocks:** Phase 04 (runner implementation). **This was the most important open
technical decision of that phase.**

**Question.** Does Core judge a challenge by running the author's test suite
against the user's code, or by executing the user's program as a black box and
comparing its output?

**Context.** The Phase 02 challenges use the first model: Go test files are
copied into the user's module and run with `go test`. That works, gives per-test
detail, and is already implemented as content. But the stated content direction
(from the Phase 03 brief) is self-contained scripts and small logic problems —
"a calculator, but full scripts". That shape fits the second model much better:

| | Test-suite model | Black-box script model |
| --- | --- | --- |
| Author writes | per-language test files | input/expected-output cases |
| Language support | one runner + test framework per language | one runner per language, no test framework |
| Per-test detail | native (Go JSON, TAP) | one case per assertion, free |
| Fits "full scripts" | partially | exactly |
| Multi-language cost | high (a suite per language) | low (a program per language) |
| Teaching value | tests as specification | the program *is* the deliverable |

**Recommendation.** Support black-box execution as the primary model for the
initial collection, keeping the test-suite model available because two existing
challenges use it. That means the runner interface needs an explicit *mode*
rather than a convention buried in each implementation — which is cheaper to
decide now than after five runners encode the wrong assumption.

**Consequence if deferred.** Every runner written before this decision encodes an
implicit answer, and the second decision becomes a refactor of all of them.

## Decided by default (recorded so they are not reopened casually)

| Decision | Value | Rationale |
| --- | --- | --- |
| Telemetry | **None** | Contradicts the product's posture; no backend. |
| Analytics | **None** | Same. |
| AI features in Core | **None** | Brief; also brand-incoherent. |
| Package format | `.tar.gz` | Brief; universally extractable. |
| Manifest format | YAML | Brief; comment-friendly for authors. |
| Local database | SQLite, pure-Go driver | ADR-006. |
| macOS path convention | XDG-style `~/.local/share` | ADR-006; developer-audience appropriate. |
| Partial test detail reported | **Never** | ADR-009; a partial list under-reports failures. |
