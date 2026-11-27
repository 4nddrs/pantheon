# Pantheon Architecture

| | |
| --- | --- |
| **Status** | Phase 01 — proposed, pending approval |
| **Scope** | Pantheon Core (`pantheon`), the content contract, and its relationship with `pantheon-challenges` |
| **Spec versions referenced** | Challenge Specification `1.0`, Catalog `1.0` |
| **Related** | [`ROADMAP.md`](ROADMAP.md), [`RISKS.md`](RISKS.md), [`OPEN-DECISIONS.md`](OPEN-DECISIONS.md), [`adr/`](adr/) |

This document describes **what the system is**, not how to build it. Implementation sequencing lives in the roadmap.

---

## 1. Scope and non-goals

Pantheon Core is a **single Go binary** that:

1. Reads a challenge catalog.
2. Downloads and verifies immutable challenge packages.
3. Materializes an editable workspace by copying a starter.
4. Executes a language runner to build and test the user's code.
5. Records progress locally.

It is **not**: an editor, an LSP, a shell replacement, an AI agent, a package manager, a build system, or a hosted service.

Two invariants dominate every other design choice:

- **The user's code is never overwritten.** Not on sync, not on upgrade, not on failure.
- **Untrusted code has exactly one execution path.** Every process Pantheon starts on behalf of a challenge goes through `internal/runner/exec`.

---

## 2. System overview

```
        ┌──────────────────────────────────────────────┐
        │              pantheon (Core)                 │
        │                                              │
        │   CLI + TUI  ──►  domain  ──►  Executor      │
        │                     │            │           │
        │                     ▼            ▼           │
        │                  SQLite      subprocess      │
        └──────────▲───────────────────────────────────┘
                   │ HTTPS (static, no API)
                   │ catalog.json + challenge-*.tar.gz
        ┌──────────┴───────────────────────────────────┐
        │         pantheon-challenges (Content)        │
        │                                              │
        │   catalog.json  │  challenge.yaml  │  tests  │
        └──────────────────────────────────────────────┘
```

There is no server. Distribution is a static HTTPS origin (initially GitHub Releases / repository raw content). The content repository is authored in YAML, Markdown, and per-language test files — **authoring a challenge never requires Go**.

---

## 3. Core package layout

```
pantheon/
├── cmd/
│   └── pantheon/
│       └── main.go              # thin: build info, call internal/cli.Execute
├── internal/
│   ├── cli/                     # Cobra commands, one file per verb
│   ├── tui/                     # Bubble Tea program and views
│   ├── ui/                      # design system
│   │   └── theme/               # palette, capability detection, styles
│   ├── catalog/                 # fetch, parse, validate, reconcile catalog
│   ├── challenge/               # SPEC model: manifest structs + validation
│   ├── package/                 # download, SHA-256, safe tar.gz extraction
│   ├── workspace/               # lifecycle, pinning, file safety
│   ├── runner/                  # registry + Runner interface + Result model
│   │   ├── exec/                # the ONLY os/exec caller
│   │   ├── golang/  c/  rust/  python/  javascript/
│   ├── store/                   # SQLite: schema, migrations, queries
│   ├── config/                  # user configuration resolution
│   └── paths/                   # XDG directory resolution
├── docs/
└── go.mod
```

Rationale for `internal/`: nothing here is a public Go API. Pantheon's public contract is its **CLI, its on-disk formats, and the Challenge Specification** — not importable packages. Keeping everything under `internal/` makes that explicit and preserves freedom to refactor.

### Package responsibilities

| Package | Responsibility | Must not |
| --- | --- | --- |
| `cmd/pantheon` | Process entry, exit codes | Contain logic |
| `cli` | Flag parsing, verb dispatch, human output | Execute processes; own domain rules |
| `tui` | Interactive browsing and session state | Print to stdout outside the Tea program |
| `ui/theme` | Palette, styling, color capability detection | Contain business logic |
| `catalog` | Read/validate catalog, compute what is missing locally | Download packages |
| `challenge` | The manifest model and its validation | Know about runners or SQLite |
| `package` | Fetch, verify, extract archives safely | Decide where a workspace goes |
| `workspace` | Create/pin/inspect workspaces, copy starters | Run tests |
| `runner` | Language abstraction, registry, result model | Own process primitives |
| `runner/exec` | Timeout, output caps, env allowlist, working dir | Know what language it runs |
| `store` | Persistence and migrations | Hold user source code |
| `config`, `paths` | Resolve locations and settings | Depend on anything above them |

---

## 4. Dependency rules

**Direction of dependency is one-way and downward.** A lower layer never imports a higher one.

```
  cmd/pantheon
        │
        ▼
   internal/cli ──────────────────────────────────────────┐
        │                                                 │
        ├──► internal/tui ──► internal/ui/theme           │
        ├──► internal/catalog ──► internal/package ──┐    │
        ├──► internal/workspace ─────────────────────┤    │
        ├──► internal/runner ──► internal/runner/exec│    │
        ├──► internal/store                          │    │
        └──► internal/config ──► internal/paths      │    │
                                 │                   │    │
                                 ▼                   ▼    │
                          internal/challenge ◄────────────┘
                                 │
                                 ▼
                          internal/paths
```

### Hard rules

| # | Rule | Why |
| --- | --- | --- |
| D1 | `internal/challenge` imports nothing from `runner`, `store`, `catalog`, `workspace` | The specification must stay a pure data contract. If the spec knows about runners, it can never be implemented by a third party. |
| D2 | Only `internal/runner/exec` may import `os/exec` | One auditable place for timeouts, limits, and environment control. Enforced by a CI lint check. |
| D3 | `internal/cli` never executes processes directly | CLI verbs describe intent; the runner owns execution. |
| D4 | `internal/tui` is imported only by `cli` | A non-interactive verb (`test`, `submit`, `history`) must never pull in the TUI. |
| D5 | `internal/store` never stores user source code | The database references workspaces by path; the filesystem owns content. |
| D6 | No package except `cli` and `tui` writes to stdout/stderr | Testability and pipe-safe output. |
| D7 | `internal/package` performs all archive extraction | Extraction is the highest-risk parsing surface; centralizing it makes review tractable. |

D2 is mechanically enforceable with a `depguard` rule or a `go vet`-style analyzer; it is the single most valuable automated rule in this codebase.

---

## 5. Repository boundary

### What lives in `pantheon` (Core)

CLI, TUI, catalog client, package verification, workspace management, runner registry and implementations, SQLite persistence, configuration, themes, tests, release infrastructure, the **published JSON Schemas** for cross-repo validation.

### What lives in `pantheon-challenges` (Content)

Manifests, instructions, hints, starter trees, test suites, assets, `catalog.json`, catalog generation scripts, contributor documentation.

### What crosses the boundary

Exactly three artifacts, all declarative:

1. **`catalog.json`** — discovery index: challenge id, title, category, difficulty, languages, versions, package URL, SHA-256, size.
2. **`challenge-<id>-<version>.tar.gz`** — an immutable, versioned content bundle.
3. **JSON Schemas** — the contract both sides validate against.

Nothing else. No Go code, no shell scripts, no generated binaries, no compile-time import.

### Versioning

Three independent version numbers, deliberately decoupled:

| Version | Owner | Changes when | Compatibility rule |
| --- | --- | --- | --- |
| **Challenge Spec** (`1.0`) | Core + Content | Manifest shape changes | Core declares a supported spec range. A manifest outside it is *skipped*, never fatal. |
| **Challenge** (`1.0.0`) | Content | Any published byte changes | Immutable once published. A fix is a new version. |
| **Catalog** (`1.0`) | Content | The index changes | Additive; consumers tolerate unknown fields. |

`catalog.json` carries `spec_version` per challenge so a Core build can filter before downloading.

### Delivery without updating Pantheon

```
pantheon sync
  1. conditional GET catalog.json           (ETag / If-Modified-Since)
  2. validate against catalog schema
  3. diff: remote entries vs local cache index
  4. download only new/changed packages
  5. verify SHA-256          → mismatch: discard, report, continue
  6. extract to a temp dir   → validate manifest → atomic rename
  7. record in SQLite; refresh cache index
```

Content updates therefore reach users on a `sync`, independent of binary releases. Because packages are immutable and keyed by version, `sync` is idempotent and safe to interrupt: a partially downloaded package never becomes visible (temp dir + atomic rename).

### Workspace versus content

Cache and workspaces are separate roots:

- **Cache** (`cache/challenges/<id>/<version>/`) is Pantheon-owned, immutable, and may be garbage-collected.
- **Workspace** (`workspaces/<id>/`) is user-owned. Core **copies** on create, **reads** on test, and **never writes** to it except where the user explicitly asks (e.g. resolving a `.pantheon-keep` conflict, which does not exist in v1).

If a challenge version disappears upstream, the existing workspace keeps working: its starter and tests are already on disk.

---

## 6. Execution flow (`pantheon test`)

```
cli/test
  └─► store: resolve workspace → (challenge id, version, language)
  └─► workspace: verify path, snapshot mutable files list
  └─► catalog/cache: locate cached challenge at the pinned version
  └─► challenge: parse + validate manifest
  └─► runner: registry.Lookup(language)
        └─► Probe()      toolchain present? fail fast with guidance
        └─► Prepare()    build command, working dir, env
        └─► exec.Run()   ctx timeout, output cap, restricted env
        └─► Parse()      native output → Result
  └─► cli: render Result (plain text, pipe-safe)
  └─► store: append attempt record
```

Two properties matter here:

- **Tests come from the cache, not the workspace.** A user cannot accidentally (or deliberately) weaken the test suite by editing files in their workspace. The runner mounts or references the cached test tree read-only. If a challenge requires in-workspace test fixtures, the spec must declare them explicitly.
- **The attempt is recorded even on failure.** `pantheon history` is meaningful only if failures are visible.

---

## 7. On-disk layout

Follows the XDG Base Directory specification, with platform overrides for macOS and Windows.

```
$XDG_DATA_HOME/pantheon/          # default: ~/.local/share/pantheon
├── catalog/
│   └── catalog.json              # last known good, plus ETag sidecar
├── cache/
│   └── challenges/
│       └── <challenge-id>/
│           └── <version>/         # immutable, extracted
├── workspaces/
│   └── <challenge-id>/            # user-owned
│       ├── .pantheon-state.json   # id, version, language, timestamps, progress
│       └── <starter tree>
└── pantheon.db                    # SQLite

$XDG_CONFIG_HOME/pantheon/config.toml   # theme, editor hint, runner prefs
$XDG_CACHE_HOME/pantheon/               # downloads in flight, logs
```

Notes:

- `.pantheon-state.json` inside each workspace is a deliberate duplication of the database row. It makes a workspace **self-describing**: restoring from a backup, or a DB rebuild, still identifies the project. Core treats divergence as an error to surface, never to auto-resolve.
- The database holds an absolute workspace path. Moving the data directory is therefore a supported operation only via re-scan, which is a v2 concern.

### Database schema (v1, initial)

```
workspaces(id, challenge_id, version, language, path, created_at, updated_at, state)
attempts(id, workspace_id, started_at, duration_ms, status, tests_passed, tests_failed, log_path)
catalog_entries(challenge_id, version, spec_version, sha256, size, cached_at)
challenges(id, title, category, difficulty, description, source)   # denormalized for offline display
schema_migrations(version, applied_at)
```

`attempts.status` ∈ `pass | fail | error | timeout | toolchain_missing`.

---

## 8. Terminal UI layer

The TUI is **not** the application. It is one frontend of it.

- **Interactive surface:** `pantheon` (no arguments) opens the browser; `pantheon explore` may too.
- **Non-interactive surface:** `test`, `submit`, `history`, `sync`, `start` emit plain, stable, pipe-safe output and never start a Tea program.

Consequences:

- `internal/tui` must be constructible without touching the network or the filesystem directly — it receives already-loaded domain data and returns user intents.
- Testing strategy per layer: `teatest` for the TUI state machine; plain unit tests plus golden files for CLI output.
- **Capability detection lives in `internal/ui/theme`**: `NO_COLOR`, `TERM=dumb`, `CLICOLOR_FORCE`, truecolor probe, and terminal width. Views ask the theme for styling; they never hardcode escape sequences or colors.
- Non-TTY invocation degrades to a static, human-readable dump — never an error.

---

## 9. Trust boundaries

| Boundary | Untrusted side | Control |
| --- | --- | --- |
| Network → `catalog` | Remote JSON | Schema validation; size limits; unknown fields tolerated, unknown *versions* rejected |
| Network → `package` | Remote archive | SHA-256 must match catalog; size cap; safe extraction (no absolute paths, no `..`, no symlink escape) |
| Content → `challenge` | `challenge.yaml` | Schema validation; declarative only; no command strings |
| Workspace → `runner` | User-authored code | `exec.Executor`: timeout, output cap, env allowlist, pinned cwd, no elevation |
| Runner → OS | Compiled binaries | **Not isolated in v1.** Explicitly documented and consented. |

The last row is the honest gap. See [ADR-008](adr/ADR-008-execution-security-model.md) and risk R1.

---

## 10. Extension points (designed now, not built now)

| Extension | Mechanism | Cost if designed late |
| --- | --- | --- |
| New language runner | Implement `runner.Runner`, register by name | Low — interface exists from M4 |
| Stronger isolation | Implement `exec.Isolation` backend | **High** if `os/exec` leaks outside `exec` (rule D2) |
| New challenge source | `catalog.Source` interface (local dir, HTTPS, future git) | Medium — keep the fetch step behind one interface |
| New challenge spec version | Per-manifest `spec_version` filter | Low — parse, then gate |
| Remote evaluation | `submit` boundary already isolates "grader" from "tester" | Low if kept |

Explicitly **not** designed now: accounts, profiles, remote evaluation, community ratings. Each would add a backend the brief forbids without a requirement.

---

## 11. Non-goals for v1

- No HTTP API, no server component.
- No plugin loading via `plugin` or dynamic linking.
- No sandbox claim.
- No multi-source catalogs (single canonical source).
- No challenge dependencies between each other.
- No AI-feature integration of any kind.
