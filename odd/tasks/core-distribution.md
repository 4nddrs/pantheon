# Content distribution and runner engine

**Objective.** Phase 04: Core consumes challenges independently of its own release cycle — catalog client, sync, package installation, cache, workspaces, and a runner engine for Go and C.

**Repository.** `/Users/4nddrs/appsWeb/pantheon`.

**Runner.** `go test ./...`; gate is `make check`.

## Specs

- **S1** — A catalog can be fetched over HTTPS or read from a local file, validated against the schema, and cached as the last known good copy. Browsing works afterwards with no network.
- **S2** — `pantheon sync` fetches, validates, compares versions, records metadata, and reports what changed. It never downloads packages and never touches workspaces. `--force` ignores the cached copy.
- **S3** — Packages are downloaded on demand over HTTPS only, verified by size and SHA-256, extracted with every path rule enforced, validated, and installed atomically. Nothing becomes visible on failure.
- **S4** — `pantheon cache list` and `cache clean` exist; cleaning never removes a version any workspace is pinned to.
- **S5** — `pantheon start <id> [--language]` resolves the version, ensures the package, selects the language, copies the starter, writes state, registers the workspace, and never overwrites.
- **S6** — Go and C runners, each supporting suite mode and script mode (ADR-011). No runner is advertised before its tests pass.
- **S7** — Execution enforces timeout, process-group kill, output cap, pinned cwd, environment allowlist, no elevation, and says plainly that it is not a sandbox.
- **S8** — Results normalise verdict, per-test detail, duration, exit code, stdout, and stderr; detail is all-or-nothing.
- **S9** — The acceptance loop works end to end and is covered by a test: sync → explore → start → test (fail) → fix → test (pass) → history.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S7 | inline | done — `internal/runner/exec` |
| T2 | S6, S8 | inline | done — `golang`, `crunner` |
| T3 | S3 | inline | done — `internal/packages` |
| T4 | S1, S2 | inline | done — `catalog.Client`, `app.Sync` |
| T5 | S4 | inline | done — `app.CacheList/CacheClean` |
| T6 | S5 | inline | done — `workspace.Create`, `app.Start` |
| T7 | S9 | inline | done — `internal/cli/e2e_test.go` |

## Evidence

| Check | Result |
| --- | --- |
| `make check` | format, vet, and all tests pass |
| `TestEndToEnd` | full loop: fail on starter, pass on solution, history records completion |
| `TestOfflineSyncUsesTheCachedCatalog` | sync degrades to the cached catalog, explore still works |
| `TestCorruptPackageIsNotInstalled` | tampered package rejected; no cache entry, no workspace |
| process-group kill | a shell that ignores `SIGTERM` and forks is killed in <5s |
| environment allowlist | `PANTHEON_TEST_SECRET` and `AWS_SECRET_ACCESS_KEY` absent in the child |
| extraction | traversal, symlink, duplicate entry, oversize, and too-many-files all rejected |
| real content | three challenges synced from `pantheon-challenges/dist/catalog.json`; grep suite red then green |

## Log

**L1** — Phase 04 brief. Verbatim constraints: *"Do not claim that subprocess execution is a secure sandbox."* / *"Do not claim support for a runner before its tests pass on supported platforms."*

**L2** — The open question from Phase 03 was answered by the maintainer: choose whichever execution model adapts best and gives the best results. Recorded as **ADR-011**: dual mode, detected from the test tree, no specification bump. Rationale: the content direction is self-contained scripts, which script mode serves directly and language-neutrally, while three published challenges already use suite mode.

**L3** — Runner interface revised. ADR-007's `Prepare → Run(plan)` assumed one process per run; suite mode needs copy-merge-build-run and script mode needs build-then-N-runs. `Run` now owns its sequence.

**L4** — Deviations and decisions:

- `internal/editor` is the second package allowed to import `os/exec`, enforced by depguard with an explicit exemption. The editor is trusted, interactive, and inherits the user's environment; challenge execution is the opposite.
- The official source constant points at a repository that is not published yet. `sync` therefore fails with a real 404 rather than pretending, and the error shows the URL. Documented.
- `explore` reads the cache first and never downloads; a remote source that has never been synchronised says "run `pantheon sync`".
- Rust, Python and JavaScript runners are **not** implemented and their identifiers are refused at run time. Only Go and C were verified here; rustc is not installed in this environment, so claiming Rust support would violate the brief.

**L5** — Defect found: the installer validated extracted packages with `LoadFromDir`, which derives identity from the directory name — always a temporary directory, so every install failed. Added `LoadFromDirAs` with an explicit expected identity taken from the verified catalog entry.
