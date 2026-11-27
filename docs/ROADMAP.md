# Pantheon Roadmap

Each milestone is independently shippable and independently testable. No milestone introduces a feature it does not need, and no milestone is a prerequisite for a later one unless stated.

**Two rules of sequencing:**

1. **Content before consumption.** The specification is validated by hand-authoring a real challenge *before* Core parses it. A spec that has never produced a working artifact documents imagination.
2. **The security seam before the second runner.** `exec.Executor` exists at M4, when exactly one runner uses it. Adding it after five runners exist is the expensive mistake.

| Milestone | Theme | Ships |
| --- | --- | --- |
| M0 | Foundation | Repo skeleton, tooling, CI |
| M1 | Contract | Spec 1.0 + one hand-authored reference challenge |
| M2 | Distribution | Catalog + package verification + safe extraction |
| M3 | State | SQLite store + workspace lifecycle |
| M4 | Execution | Runner interface + `exec` seam + Go runner |
| M5 | First complete loop | `explore`, `start`, `test` (plain text) |
| M6 | Breadth | C, Python, Rust, JavaScript runners |
| M7 | Identity | TUI browser + theme system |
| M8 | Progress | attempts, completion state, `history` |
| M9 | Delivery | `sync`, consent flow, GoReleaser |

---

## M0 — Foundation

**Scope.** Establish the repository as a buildable, reviewable project. No product behaviour.

**Packages/files.** `go.mod`, `Makefile`, `.golangci.yml`, `.github/workflows/ci.yml`, `cmd/pantheon/main.go` (prints version, exits), `internal/buildinfo/`.

**Expected behaviour.** `make build` produces a binary; `pantheon --version` prints version, commit, and Go version. CI runs build, vet, lint, test.

**Dependencies.** None. Blocked only by the module path decision (UD-01) and the Bubble Tea major version decision (UD-02) — neither affects M0 beyond `go.mod`.

**Tests.** `buildinfo` unit test; CI green on a trivial test.

**Acceptance.** Fresh clone → `make build` → working binary; CI passes on Linux, macOS, Windows.

**Risks.** Low. Main risk is over-tooling — no `golangci-lint` rule set beyond `errcheck`, `govet`, `staticcheck`, plus the dependency rule from D2.

---

## M1 — Challenge Specification 1.0 and reference challenge

**Scope.** Write the contract, then prove it by hand. **This is the highest-leverage milestone and it produces no Go code.**

Deliverables, in `pantheon-challenges`:

- `schemas/challenge.schema.json` and `schemas/catalog.schema.json` (JSON Schema 2020-12).
- `challenges/build-your-own-grep/1.0.0/` fully authored for **Go only**: `challenge.yaml`, `README.md`, `hints.md`, `starter/go/`, `tests/go/`.
- A `make verify` in that repo that validates every manifest against the schema.

Deliverables, in `pantheon`:

- The two schema files copied verbatim, plus a test asserting they match a pinned SHA-256.

**Expected behaviour.** `cd tests/go && go test ./...` fails against the unmodified starter and passes against the reference solution. No Pantheon binary involved.

**Dependencies.** None.

**Tests.** Schema validation of the manifest; `go test` red on starter; `go test` green on reference solution (kept outside the package as a fixture).

**Acceptance.** A second person can author a challenge by reading `CONTRIBUTING.md` alone, without asking a question. The schema rejects: unknown keys, a `languages` entry without tests, an absolute path, and a `..` path.

**Risks.** **The spec will be wrong in ways not visible until M4.** Mitigation: keep `spec_version` `1.0` narrow and expect a `1.1`; do not let Core depend on optional fields. Second risk: temptation to write the C version too — resist; one language proves the contract, five prove nothing more.

---

## M2 — Catalog and package pipeline

**Scope.** Read a catalog, verify a package, extract it safely. **No network.** Input is local files.

**Packages.** `internal/catalog`, `internal/package`, `internal/challenge` (model + validation only).

**Expected behaviour.** Given a local `catalog.json` and a `.tar.gz`, Core validates the catalog, matches the SHA-256, extracts to a temp dir, validates the manifest, and reports the result. Extraction rejects absolute paths, `..`, symlinks, and oversized entries.

**Dependencies.** M1 (the schemas and a real package to test against).

**Tests.** Table-driven tests for each rejection case, built from crafted archives: path traversal, symlink escape, absolute path, decompression bomb, missing manifest, wrong SHA-256, truncated stream. Fuzz the extractor. Golden-file test for a valid package.

**Acceptance.** 100% of the rejection table covered; extractor survives `go test -fuzz` for 60s without a panic; a valid package round-trips byte-identically.

**Risks.** **Highest-density bug surface in the project.** Archive extraction is a classic CVE source. Mitigation: one implementation, exhaustive table tests, fuzzing, and no "lenient mode".

---

## M3 — Store and workspace lifecycle

**Scope.** SQLite with migrations; workspace creation and inspection. **No execution.**

**Packages.** `internal/store`, `internal/workspace`, `internal/paths`, `internal/config`.

**Expected behaviour.** `workspace.Create` copies a starter into `workspaces/<id>/`, writes `.pantheon-state.json`, and records a row. `paths` resolves XDG per platform. Migrations run on open and refuse a newer schema.

**Dependencies.** M2 (needs an extracted package).

**Tests.** Migration up/down; create twice is idempotent-or-refuses; a workspace directory that already exists is **never** overwritten (test asserts file contents unchanged); divergence between JSON and DB is surfaced, not resolved; path resolution table test per platform via `runtime.GOOS` injection.

**Acceptance.** Deleting `pantheon.db` and re-opening does not delete or alter any workspace. Creating a workspace over an existing unrelated directory fails loudly and touches nothing.

**Risks.** Medium. The "never overwrite" guarantee must be enforced by tests, not by discipline — this is the product's core promise.

---

## M4 — Runner interface, execution seam, Go runner

**Scope.** The `Runner` contract, the sole `os/exec` caller, and one real implementation.

**Packages.** `internal/runner`, `internal/runner/exec`, `internal/runner/golang`.

**Expected behaviour.** `exec.Run` enforces timeout, process-group kill, output cap, and an allowlisted environment. The Go runner probes for `go`, builds a plan, runs `go test -json` against cached tests with the workspace as the working directory, and returns a `Result` per ADR-009.

**Dependencies.** M3.

**Tests.** `exec`: timeout kills the whole group (a child that ignores SIGTERM is still killed); output cap truncates at exactly N bytes and reports it; env allowlist excludes `AWS_SECRET_ACCESS_KEY` from the fixture environment; non-zero exit is a `Result`, not an `error`. Go runner: fake `Executor` for plan construction; one real end-to-end run against M1's challenge — red on starter, green on reference solution.

**Acceptance.** A test named `TestExecutorDoesNotLeakEnv` passes. A `depguard` rule fails CI if any package other than `internal/runner/exec` imports `os/exec`.

**Risks.** **Interface will be slightly wrong.** Mitigation: build the C runner next (M6) before declaring the interface stable. Do not publish the interface as stable until two implementations exist.

---

## M5 — First complete loop

**Scope.** `pantheon explore`, `pantheon start <id>`, `pantheon test` — plain text, no TUI.

**Packages.** `internal/cli`, wired only to M2–M4.

**Expected behaviour.**

```
$ pantheon explore
build-your-own-grep   low-level   intermediate   go

$ pantheon start build-your-own-grep
Created workspace at ~/.local/share/pantheon/workspaces/build-your-own-grep
Open it with your editor, then run: pantheon test

$ pantheon test
✗ TestCharClass  expected 3 matches, got 0
✗ TestAnchors    ...
2 failed, 4 passed (0.8s)
```

Output is pipe-safe, degrades without color, and respects `NO_COLOR`.

**Dependencies.** M4.

**Tests.** Golden files for each command's output; `--json` emits the `Result` struct; `test` outside a workspace fails with a clear message and exit code 2; `test` with a missing toolchain prints the probe hint, not a build error.

**Acceptance.** The full documented loop — explore, start, edit, test — works on a machine with Go, with no network, using a hand-placed catalog. **This is the first milestone a user could conceivably try.**

**Risks.** Scope creep into the TUI. Hard rule: no Bubble Tea import in this milestone.

---

## M6 — Remaining runners

**Scope.** C, Python, Rust, JavaScript. One at a time, in that order.

**Packages.** `internal/runner/{c,python,rust,javascript}`.

**Expected behaviour.** Each runner implements `Probe`, `Prepare`, `Run`; each serves the `test_framework` values it can parse; the C and JS starters ship a reference TAP harness.

**Dependencies.** M4, M5. Each runner requires its toolchain locally to verify.

**Tests.** Per runner: probe-present and probe-absent; plan construction with a fake executor; one real end-to-end run against a fixture challenge; timeout and cap behaviour.

**Acceptance.** `pantheon test` produces a consistent verdict across all five languages for equivalent failures.

**Risks.** **C consumes the most effort** (no standard harness; platform linkers). **Rust is slowest** (compile times make the test suite slow; consider a build cache later). **This milestone is where the content cost multiplies** — see R2; do not author five-language challenges to prove the runners, author one fixture each.

---

## M7 — TUI and visual identity

**Scope.** `pantheon` with no arguments opens the challenge browser. Theme system.

**Packages.** `internal/tui`, `internal/ui/theme`.

**Expected behaviour.** Keyboard-driven browse by category and difficulty; selection opens the challenge; `esc` exits cleanly and restores the terminal. Styling is semantic and comes from the theme. Non-TTY invocation falls back to the M5 text output.

**Dependencies.** M5 (data loading is already done).

**Tests.** `teatest` golden files for key flows; theme unit tests for `NO_COLOR`, `TERM=dumb`, truecolor detection, and Unicode width; a panic-recovery test asserting terminal restoration.

**Acceptance.** Usable with the user's own color scheme, at 80×24, with no color support, and looks intentional in each case. No hardcoded escape sequences outside `theme`.

**Risks.** **This is where polish becomes unbounded.** Mitigation: fix the visual scope — one list, one detail view, one keybinding set. Anything dashboard-shaped is out.

---

## M8 — Progress: attempts, completion, and `history`

**Scope.** Record attempts; move progress on a clean pass; render history.

**Packages.** `internal/app` (progress rules), `internal/cli/history.go`, `internal/store` queries.

**Expected behaviour.** `test` records an attempt, failures included. A clean pass moves the workspace to `completed`; anything else leaves it `attempted`. `history` lists workspaces with their state and recent sessions, with honest "unknown" counts where detail was unavailable.

**Dependencies.** M5. UD-03 was resolved as option D: there is no `submit` verb, so the
state transition lives in `test` (see `OPEN-DECISIONS.md`).

**Tests.** Attempts are recorded on failure; a partial pass does not mark complete; `history` renders `unknown` for null counts; timezone handling in timestamps.

**Acceptance.** The local record is sufficient to answer "what did I do last month" offline, with no account.

**Risks.** A second verb that only re-runs the suite would be ceremony. If an explicit "I'm done" moment is ever wanted, add it as an additive command rather than a remote submit.

---

## M9 — Sync, consent, and distribution

**Scope.** Network catalog fetch, package download, consent flow, release automation.

**Packages.** `internal/catalog` (fetch), `internal/package` (download), `internal/cli/sync.go`, consent gate in `runner`.

**Expected behaviour.** Conditional GET; diff; download only what's missing; consent on first execution of a downloaded challenge naming the challenge and author; graceful offline degradation.

**Dependencies.** M2, M6, and a published content repository with a real catalog.

**Tests.** `httptest` server for ETag/304, partial failure, SHA mismatch, offline; consent is required once per challenge version and persisted.

**Acceptance.** A user with an older binary can browse a newer catalog, sees newer-spec challenges hidden with an explanation, and can still run everything cached.

**Risks.** Externally blocked on hosting decisions and on the content repository being real. Do not start before M1–M8 are stable.

---

## Explicitly deferred

Not built, not designed, not promised:

- ~~`pantheon today`~~ — built; the selection rule is ADR-013.
- Multiple challenge sources.
- Accounts, profiles, statistics, recommendation.
- Remote evaluation.
- Cache pruning policy.
- Strong isolation backends.
- Windows-specific resource limits beyond what `os` provides.
