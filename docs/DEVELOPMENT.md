# Development

Everything you need to build, test, and reason about Pantheon Core locally.

---

## 1. Requirements

| Tool | Version | Why |
| --- | --- | --- |
| Go | 1.24 or newer | `go.mod` declares `go 1.24` |
| make | any | Convenience targets; every command works without it |
| golangci-lint | optional | `make lint` falls back to `go vet` when absent |
| GoReleaser | v2, optional | release snapshots only (§10) |

No C toolchain is needed. SQLite is the pure-Go `modernc.org/sqlite` driver, so
`go build` and GoReleaser cross-compilation work without cgo (ADR-001).

Optional, only to dogfood challenge content:

| Tool | Why |
| --- | --- |
| Go 1.21+ | to run the Go challenge suites |
| C compiler | to run the C runner once it exists |

---

## 2. Build and run

```bash
make build            # bin/pantheon, stamped with version/commit/date
make run              # go run ./cmd/pantheon
make install          # go install into GOBIN
```

Version stamping uses `-ldflags`:

```bash
make build VERSION=0.1.0
./bin/pantheon version
# pantheon 0.1.0 (commit 1bd4e33, built 2026-11-27T04:29:13Z, go1.27.4, darwin/arm64)
```

A plain `go build` still works and reports `dev`, because the injected defaults
are honest rather than empty.

---

## 3. Test and check

```bash
make test       # go test ./...
make cover      # coverage summary
make vet        # go vet ./...
make fmt-check  # fail if anything is unformatted
make check      # fmt-check + vet + test — what CI runs
```

Rules that the suite enforces, so you do not have to remember them:

- **No test may touch the real installation.** Every CLI test redirects
  `PANTHEON_DATA_HOME`, `PANTHEON_CONFIG_HOME` and `PANTHEON_CACHE_HOME` into a
  temporary directory.
- **Schema digests are pinned.** `assets/assets_test.go` fails if the embedded
  copies drift from `pantheon-challenges`. Updating them is a deliberate,
  two-repository change.
- **Migrations are idempotent.** A test re-migrates three times and asserts the
  version and row count do not move.

---

## 4. An isolated installation

Never develop against your real data directory. Override the three roots:

```bash
export PANTHEON_DATA_HOME=$PWD/.tmp/data
export PANTHEON_CONFIG_HOME=$PWD/.tmp/config
export PANTHEON_CACHE_HOME=$PWD/.tmp/cache
rm -rf .tmp && go run ./cmd/pantheon
```

`.tmp/` is gitignored. `pantheon config` prints every resolved path, which is the
quickest way to confirm the override took effect.

### Running the full loop against real content

Build the content and point Pantheon at the generated catalog:

```bash
(cd ../pantheon-challenges && make catalog)   # regenerates dist/ + catalog.json

mkdir -p .tmp/config
cat > .tmp/config/config.yaml <<EOF
challenge:
  source: $PWD/../pantheon-challenges/dist/catalog.json
EOF

go run ./cmd/pantheon sync
go run ./cmd/pantheon explore
go run ./cmd/pantheon start build-your-own-grep --no-editor
cd .tmp/data/workspaces/build-your-own-grep && go run ../../../../.../cmd/pantheon test
```

**Use `dist/catalog.json`, not the repository-root `catalog.json`.** Package URLs
are relative to the catalog's own location, and the published packages live under
`dist/challenges/…`. Pointing at the root copy resolves to paths that only exist
on the published origin.

### Complete offline run

Nothing after `start` needs the network:

```bash
PANTHEON_DATA_HOME=... pantheon start build-your-own-grep --no-editor
cd <workspace> && pantheon test
```

`sync` also degrades gracefully: if the source is unreachable, the last valid
catalog is used and the command says so.

---

## 5. Layout of the code

| Package | One-line purpose |
| --- | --- |
| `cmd/pantheon` | entry point |
| `internal/app` | runtime wiring |
| `internal/cli` | commands and output |
| `internal/config` | load and validate `config.yaml` |
| `internal/paths` | per-platform directories |
| `internal/challenge` | Specification 1.0 manifest handling |
| `internal/catalog` | distribution index |
| `internal/store` | SQLite and migrations |
| `internal/workspace` | workspace state file |
| `internal/security` | path containment |
| `internal/runner` | runner contract, case model, registry |
| `internal/runner/exec` | the only place a challenge process is started |
| `internal/runner/golang` | Go, suite and script modes |
| `internal/runner/crunner` | C, suite (TAP) and script modes |
| `internal/packages` | download, verify, extract, install |
| `internal/today` | the daily challenge rule (ADR-013) |
| `internal/editor` | launching the user's editor |
| `internal/testkit` | fixture challenges used by the tests |
| `internal/ui` | themes, glyph sets, spacing, components |
| `internal/tui` | the interactive interface (Bubble Tea) |
| `assets` | embedded schemas |

Dependency rules live in [`ARCHITECTURE.md`](ARCHITECTURE.md) §4. The one worth
repeating here: **`internal/challenge` must never import `internal/runner`.** The
specification is a data contract; if it knows about runners, no third party can
implement it.

---

## 6. Adding a migration

1. Create `internal/store/migrations/NNNN_description.sql` with the next number.
2. Never edit an applied migration — users have run it.
3. Add a test to `internal/store/store_test.go` if the change carries a rule that
   could regress.
4. Update the schema description in `docs/ARCHITECTURE.md` §7 if the shape
   changed.

Migrations are embedded, ordered by numeric prefix, applied in one transaction
each, and recorded in `schema_migrations`.

---

## 7. Execution model

A challenge is judged in one of two ways, decided by what its test tree contains
(ADR-011):

| Test tree contains | Model | Core does |
| --- | --- | --- |
| `*_test.go`, `*.c` | suite | merges the tests, builds, runs, parses detail |
| `cases.json` | script | builds the user's program once, runs it per case |

Fixtures for both live in `internal/testkit` and are exercised by the runner
tests. Adding a runner means implementing both modes; neither is optional.

## 8. Inspecting the database

The file is plain SQLite, and timestamps are RFC 3339 text so it stays readable:

```bash
sqlite3 "$PANTHEON_DATA_HOME/pantheon.db" '.tables'
sqlite3 "$PANTHEON_DATA_HOME/pantheon.db" 'select * from schema_migrations'
```

Timestamps use a fixed nine-digit fraction. That is not cosmetic: `RFC3339Nano`
trims trailing zeros, which makes `ORDER BY` disagree with chronology. See the
comment on `timeLayout` in `internal/store/store.go`.

---

## 9. The interface

`pantheon` with no arguments opens the full-screen interface when stdout is a
terminal, and prints the plain summary when it is a pipe. That single condition is
why CI and scripts never see an alternate screen.

```bash
go run ./cmd/pantheon              # full interface
go run ./cmd/pantheon | cat        # plain summary
PANTHEON_ASCII=1      go run ./cmd/pantheon   # force the ASCII glyph set
PANTHEON_NO_ANIMATION=1 go run ./cmd/pantheon # no spinner, no motion
NO_COLOR=1            go run ./cmd/pantheon   # no colour
```

Screens live in `internal/tui` as `func (m *Model) viewX() string` returning a body;
`model.go` owns the shell (header, navigation, status bar), the keys, and the routing.
Shared visual components — `Panel`, `TabBar`, `StatusBar`, `Welcome`, `Progress`,
`Section`, `Badge` — live in `internal/ui`: a screen composes them instead of drawing
borders, rules or fills by hand. Theme tokens are hex values in
`internal/ui/theme.go`; adding a theme is one palette entry. To add a screen:

1. Add a `screen` constant and a `viewX` body.
2. Add its shortcuts to `helpSections()` in `keys.go` — the help overlay is
   generated from the same map, so it cannot go stale.
3. Add the screen to `TestScreensRenderWithinTheTerminalWidth`, which asserts every
   line fits 56, 80, 120 and 200 columns. That test is the layout specification.

The interface performs no I/O: everything goes through `tui.Service`, implemented by
`cli.tuiAdapter`. A handler that blocks freezes the render loop, so new work is a
`tea.Cmd`, never a direct call.

## 10. Release snapshots

`.goreleaser.yaml` builds the five shipping targets — `linux/amd64`, `linux/arm64`,
`darwin/amd64`, `darwin/arm64`, `windows/amd64` — with `CGO_ENABLED=0`, so no cross
toolchain is required. Nothing in the local path publishes, tags, or uploads.

```bash
goreleaser check                     # validate .goreleaser.yaml
goreleaser build --snapshot --clean  # build every target into dist/
```

If GoReleaser is missing:

```bash
go install github.com/goreleaser/goreleaser/v2@latest
```

The snapshot version is derived from git and marked as a snapshot
(`0.0.0-SNAPSHOT-<commit>` in a repository without tags), so a snapshot binary can
never be mistaken for a release.

Binaries land in `dist/<project>_<goos>_<goarch>[_<goarm>]/pantheon` — for example:

```
dist/pantheon_linux_amd64_v1/pantheon
dist/pantheon_linux_arm64_v8.0/pantheon
dist/pantheon_darwin_amd64_v1/pantheon
dist/pantheon_darwin_arm64_v8.0/pantheon
dist/pantheon_windows_amd64_v1/pantheon.exe
```

`dist/` is gitignored. The `linux_amd64_v1` suffix is Go's microarchitecture tag,
not a second build: check with `./dist/pantheon_linux_amd64_v1/pantheon version`.

Publishing is a separate, deliberately manual workflow (`.github/workflows/release.yml`)
that requires typing `release` to confirm. Do not run `goreleaser release` locally:
it uploads.

## 11. Conventions

- **Errors are user-facing.** If a message cannot tell the user what to do next,
  it is not finished.
- **Never claim a feature that is absent.** Commands without an implementation
  return exit code 3 and name what is missing. Do not replace that with a
  plausible-looking placeholder.
- **No colour outside `internal/ui`.** Views ask for semantic styles.
- **No `os/exec` outside the execution seam.** `internal/runner/exec` and
  `internal/editor` are the only exemptions, and a `depguard` rule enforces it.
  The editor is exempt because it launches a trusted binary with the user's real
  environment and no timeout — the opposite of what challenge execution needs.
- **Conventional Commits**, no AI attribution, tests and docs in the same commit
  as the behaviour they describe.
