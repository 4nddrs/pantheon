# Development

Everything you need to build, test, and reason about Pantheon Core locally.

---

## 1. Requirements

| Tool | Version | Why |
| --- | --- | --- |
| Go | 1.24 or newer | `go.mod` declares `go 1.24` |
| make | any | Convenience targets; every command works without it |
| golangci-lint | optional | `make lint` falls back to `go vet` when absent |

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

### Dogfooding against real challenge content

Point the configuration at the checked-out content repository:

```bash
mkdir -p .tmp/config
cat > .tmp/config/config.yaml <<EOF
challenge:
  source: $PWD/../pantheon-challenges/catalog.json
EOF

go run ./cmd/pantheon explore
```

`explore` reads the catalog directly; it does not need storage or a download.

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
| `internal/runner` | runner contract (no implementations yet) |
| `internal/ui` | themes and capability detection |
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

## 7. Inspecting the database

The file is plain SQLite, and timestamps are RFC 3339 text so it stays readable:

```bash
sqlite3 "$PANTHEON_DATA_HOME/pantheon.db" '.tables'
sqlite3 "$PANTHEON_DATA_HOME/pantheon.db" 'select * from schema_migrations'
```

Timestamps use a fixed nine-digit fraction. That is not cosmetic: `RFC3339Nano`
trims trailing zeros, which makes `ORDER BY` disagree with chronology. See the
comment on `timeLayout` in `internal/store/store.go`.

---

## 8. Conventions

- **Errors are user-facing.** If a message cannot tell the user what to do next,
  it is not finished.
- **Never claim a feature that is absent.** Commands without an implementation
  return exit code 3 and name what is missing. Do not replace that with a
  plausible-looking placeholder.
- **No colour outside `internal/ui`.** Views ask for semantic styles.
- **No `os/exec` outside the execution seam.** When `runner/exec` lands, a
  `depguard` rule will enforce it; until then it is a review rule.
- **Conventional Commits**, no AI attribution, tests and docs in the same commit
  as the behaviour they describe.
