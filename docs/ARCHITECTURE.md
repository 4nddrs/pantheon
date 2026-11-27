# Pantheon Architecture

| | |
| --- | --- |
| **Status** | Phase 04 — distribution and execution implemented |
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

As implemented in Phase 03. Packages marked *(pending)* are designed but deliberately absent until the milestone that needs them; creating them empty would be an abstraction without a caller.

```
pantheon/
├── cmd/pantheon/main.go     # entry point: version stamping and the exit code, nothing else
├── assets/                  # embedded copies of the published JSON Schemas (digest-pinned)
│   └── schemas/
├── internal/
│   ├── app/                 # runtime wiring: paths + config + store + theme
│   ├── cli/                 # Cobra commands, flag parsing, human output
│   ├── buildinfo/           # version, commit, build date, runtime
│   ├── config/              # configuration loading, validation, editor resolution
│   ├── paths/               # per-platform directory resolution (ADR-010)
│   ├── challenge/           # Specification 1.0: models, YAML, schema + semantic validation
│   ├── catalog/             # distribution index: models, loading, HTTP client, offline cache
│   ├── packages/            # download, digest verification, safe extraction, install
│   ├── editor/              # launching the user's editor (the one os/exec exemption)
│   ├── store/               # SQLite: schema, migrations, repositories
│   ├── workspace/           # workspace state file and path rules
│   ├── security/            # path containment primitives
│   ├── runner/              # Runner contract, Result, registry, case model
│   │   ├── exec/            # the only place a challenge process is started
│   │   ├── golang/          # Go: suite and script modes
│   │   └── crunner/         # C: suite (TAP) and script modes
│   ├── ui/                  # design system: themes, capability detection
│   ├── today/               # the daily challenge rule (ADR-013)
│   └── tui/                 # Bubble Tea frontend
└── docs/
```

### Package responsibilities

| Package | Responsibility | Must not |
| --- | --- | --- |
| `cmd/pantheon` | Process entry, exit code | Contain logic |
| `app` | Compose paths, config, storage and theme into one runtime | Own domain rules or parse command lines |
| `cli` | Flags, verb dispatch, output | Execute processes; open a database directly |
| `buildinfo` | Version metadata injected by `-ldflags` | Import anything in the project |
| `config` | Load and validate `config.yaml`, resolve the editor | Touch the filesystem outside its own file |
| `paths` | Resolve base directories per platform and override | Create directories silently |
| `challenge` | Parse and validate a manifest against spec 1.0 | Know about runners, storage or the network |
| `catalog` | Model, fetch and cache the distribution index | Extract or install packages |
| `packages` | Download, verify, extract and install atomically | Decide which version a user wants |
| `editor` | Launch the user's editor | Be reachable from challenge execution |
| `store` | Persist structured state; run migrations | Store user source code |
| `workspace` | Own the workspace state file and path rules | Copy starters or run tests |
| `security` | Containment checks for untrusted paths | Decide policy; callers do |
| `runner` | Runner contract, result model, registry, case comparison | Be imported by `store` or `challenge` |
| `runner/exec` | Timeouts, process-group kill, output caps, environment allowlist | Know what language it runs |
| `today` | Map a local date to one catalog entry (ADR-013) | Do I/O, store state, or know about accounts |
| `ui` | Semantic styles and colour capability detection | Contain business logic |
| `tui` *(pending)* | Interactive frontend | Print outside the Tea program |
| `assets` | Embed the published schemas | Be modified at runtime |

Two deliberate deviations from the phase-03 suggested structure:

- **`store`, not `storage`.** ADR-006 and this document already name it `store`, and the on-disk contract is the part that must not drift. Renaming a package is cosmetic; renaming a persisted concept is not.
- **`app` exists; `tui` does not yet.** The application layer became real in this phase because every command needs the same bootstrap. The TUI has no call site, so it stays a documented placeholder rather than a package of dead code.

## 4. Dependency rules

**Direction of dependency is one-way and downward.** A lower layer never imports a higher one.

```
                          cmd/pantheon
                               │
                               ▼
                            internal/cli ────────────────┐
                               │                         │
                               ├──► internal/app ────────┤
                               │        │                │
                               │        ├──► config ──► paths
                               │        ├──► store
                               │        ├──► catalog ──► challenge
                               │        └──► ui
                               │                         │
                               ├──► internal/workspace ──┤
                               ├──► internal/runner      │
                               │    (pending: exec, impls)
                               └──► internal/security ◄──┤
                                                        ▼
                                              internal/challenge
                                                        │
                                                        ▼
                                                   assets (schemas)
```

Arrows are imports, and they only ever point down. A lower layer never imports a
higher one, and no layer imports `cli`.

### Hard rules

| # | Rule | Why |
| --- | --- | --- |
| D1 | `internal/challenge` imports nothing from `runner`, `store`, `catalog`, `workspace` | The specification must stay a pure data contract. If the spec knows about runners, it can never be implemented by a third party. |
| D2 | Only `internal/runner/exec` may import `os/exec` | One auditable place for timeouts, limits, and environment control. Enforced by a CI lint check. |
| D3 | `internal/cli` never executes processes directly | CLI verbs describe intent; the runner owns execution. |
| D4 | `internal/tui` is imported only by `cli` | A non-interactive verb (`test`, `history`, `sync`) must never pull in the TUI. |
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

## 6. Execution flows

### `pantheon sync`

```
cli/sync
  └─► catalog.Client.Fetch   https (or a local file), 20s timeout, size cap
  └─► catalog.Load           JSON Schema validation, spec-version filtering
  └─► catalog.Save           atomic write + ETag sidecar (last known good)
  └─► store                  upsert challenge metadata and version rows
```

No packages are downloaded. A catalog update is an index update; making it a mass
download would be slow and rude.

### `pantheon start <id>`

```
cli/start
  └─► cached catalog (never the network: offline start must work)
  └─► packages.Ensure        HTTPS only, size + SHA-256, hardened extraction,
                             manifest validation, atomic rename into the cache
  └─► workspace.Create       copy the starter into a staging directory, write the
                             state file, rename into place — never overwrite
  └─► store                  workspace + progress rows
  └─► runner.Probe           report a missing toolchain next to the remedy
```

### `pantheon today`

```
cli/today
  └─► cached catalog (never the network, never the configured source directly)
  └─► today.Pick(catalog, now)   pure: id order rotated by the local date (ADR-013)
  └─► cli: print the id, the metadata, and the `pantheon start` command
```

The home screen calls the same function over the catalog it already holds, so the
suggestion and the command cannot disagree, and neither can block on a fetch.

### `pantheon test`

```
cli/test
  └─► workspace.Find         walk up for .pantheon-state.json
  └─► packages.Cached        the pinned version must be installed
  └─► challenge.LoadFromDir  re-validate the cached manifest
  └─► consent                refuse, naming challenge/version/author, until this
                             content version is accepted (ADR-014)
  └─► runner.Registry.Lookup → Probe
  └─► runner.Run
        ├─ suite mode:  copy workspace → temp, merge tests, build, run, parse
        └─ script mode: copy workspace → temp, build once, run cases.json per case
  └─► cli: render Result (plain text, pipe-safe, --json available)
  └─► store: attempt row (failures included) + progress state
```

Two properties matter here:

- **Tests come from the cache, not the workspace.** A user cannot accidentally (or deliberately) weaken the test suite by editing files in their workspace. The runner mounts or references the cached test tree read-only. If a challenge requires in-workspace test fixtures, the spec must declare them explicitly.
- **The attempt is recorded even on failure.** `pantheon history` is meaningful only if failures are visible.

---

## 7. On-disk layout

Resolved per platform: XDG on Linux, `Application Support` on macOS,
`LOCALAPPDATA` on Windows. See [ADR-010](adr/ADR-010-platform-native-data-directories.md).
The relative structure below is identical on every platform.

```
<data>/pantheon/                  # Linux: ~/.local/share/pantheon
                                  # macOS: ~/Library/Application Support/pantheon
├── catalog/
│   └── catalog.json              # last known good, plus ETag sidecar
├── cache/
│   └── challenges/
│       └── <challenge-id>/
│           └── <version>/         # immutable, extracted
├── challenges/                    # immutable installed packages
│   └── <challenge-id>/<version>/
├── workspaces/
│   └── <challenge-id>/            # user-owned
│       ├── .pantheon-state.json   # id, version, language, timestamps, progress
│       └── <starter tree>
└── pantheon.db                    # SQLite

<config>/config.yaml              # YAML, not TOML: one fewer parser dependency
<cache>/
├── build/                       # compiler caches; safe to delete
└── sandbox/                     # HOME and TMPDIR for every child process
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
consents(challenge_id, version, accepted_at)   # ADR-014: what this machine agreed to run
schema_migrations(version, applied_at)
```

`attempts.status` ∈ `pass | fail | error | timeout | toolchain_missing`.

---

## 8. Terminal UI layer

The interface is the product (ADR-012, ADR-016). Six screens share one shell:

```
header    ◇ PANTHEON  version            context
nav       HOME  EXPLORE  WORKSPACE  HISTORY  SETTINGS
rule
body      ← the only part a screen returns
status    NORMAL  SECTION  context       shortcuts
```

The identity is **Pantheon Nocturne**: violet structure, pink interaction, lavender
emphasis, and semantic state colours, all defined once as hex tokens in
`internal/ui`. Panels — a border with the title set into it — are the only box, and a
screen composes them instead of drawing rules; the page background is deliberately
left to the terminal.

- **`cli` is the only importer of `tui`.** Screens never see a database, a network
  client, or `os/exec`; they see the `Service` interface, implemented in
  `internal/cli/tuiadapter.go` over `app.App`.
- **No colour, glyph, or escape sequence outside `internal/ui`.** Screens ask for
  meaning.
- **Every capability has a tested fallback:** colour degrades true colour → 256 → 16 →
  none (`NO_COLOR`, `TERM=dumb`, non-TTY), Unicode falls back to ASCII
  (`PANTHEON_ASCII`, non-UTF-8 locale), and motion to a still frame
  (`PANTHEON_NO_ANIMATION`). The profile is detected once and carried by the theme.
- **Structure survives without colour.** Case, weight, borders and spacing carry the
  hierarchy; no state is communicated by hue alone.
- **The editor is launched with `tea.ExecProcess`**, which suspends the program and
  returns the terminal to the editor. Pantheon never embeds one.
- **Layout arithmetic is the specification.** A test renders every screen at 56, 80,
  120 and 200 columns and asserts no line exceeds the width.
- **Responsive by subtraction.** Below 72 columns the navigation bar is hidden and the
  status bar carries the section; below 96 the context count goes; below 110 the quit
  hint goes. Nothing is clipped mid-word.
- **Motion is decoration and nothing waits on it.** The wordmark entrance is a tick
  sequence that simply stops; `PANTHEON_NO_ANIMATION` renders the final frame, and a
  missed tick costs nothing.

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
| Remote evaluation | The runner boundary isolates "grade" from "test"; a future `submit` would call it | Low if kept |

Explicitly **not** designed now: accounts, profiles, remote evaluation, community ratings. Each would add a backend the brief forbids without a requirement.

---

## 11. Implementation status

| Area | State after Phase 03 |
| --- | --- |
| CLI surface | All nine verbs exist and are functional: `version`, `config`, `explore`, `history`, `start`, `test`, `sync`, `cache`, `today`. |
| Configuration | Loading, validation, provenance, editor resolution, documented defaults. |
| Storage | SQLite with one migration; tables for challenges, versions, workspaces, progress, sessions, attempts, preferences. |
| Manifest support | YAML, JSON Schema 2020-12, and semantic validation matching the published contract. |
| Catalog | Models, schema validation, HTTP and local sources, ETag revalidation, last-known-good cache, offline access. |
| Packages | On-demand download over HTTPS only, size and SHA-256 verification, hardened extraction, atomic install. |
| Runners | Go and C, both modes (ADR-011). Rust, Python and JavaScript are not claimed and their identifiers are refused at run time. |
| Workspaces | Create from a verified package, never overwrite, self-describing state file. |
| TUI | Six screens (home, explore, detail, workspace, results, history) plus a generated help overlay. `cli` is the only importer. |

## 12. Non-goals for v1

- No HTTP API, no server component.
- No plugin loading via `plugin` or dynamic linking.
- No sandbox claim.
- No multi-source catalogs (single canonical source).
- No challenge dependencies between each other.
- No AI-feature integration of any kind.
