# Core foundation and CLI

**Objective.** Phase 03: a Go project that compiles, starts, reports its version, loads configuration, initialises storage, and validates challenge manifests — with every command either working or naming its gap.

**Repository.** `/Users/4nddrs/appsWeb/pantheon` (Core). Content repository untouched.

**Runner.** `go test ./...`; gate is `make check` (fmt-check + vet + test).

## Specs

- **S1** — All nine documented commands exist: `pantheon`, `version`, `help`, `config`, `explore`, `today`, `start`, `test`, `history`, `sync`.
- **S2** — A command whose component is missing exits with code **3** and names what is missing. No fabricated output.
- **S3** — Configuration loads from a YAML file, validates strictly (unknown keys rejected), and reports provenance. Editor resolution: `editor` → `$VISUAL` → `$EDITOR` → `nvim`/`vim`/`vi`/`nano` → nothing, reported not guessed.
- **S4** — Directories resolve per platform (XDG on Linux, Application Support on macOS, LOCALAPPDATA on Windows) with `PANTHEON_{DATA,CONFIG,CACHE}_HOME` overrides.
- **S5** — SQLite persists challenges, versions, workspaces, progress, sessions, attempts, preferences; migrations are embedded, ordered, transactional, and idempotent. User source never enters the database.
- **S6** — A manifest is parsed from YAML, validated against the published JSON Schema, then against semantic rules (id/version vs directory, runner vs language, containment, symlinks, package contract).
- **S7** — Unit tests cover configuration, migrations, manifest parsing and validation, CLI behaviour, and workspace metadata.
- **S8** — `README.md`, `CONTRIBUTING.md`, `docs/ARCHITECTURE.md`, `docs/DEVELOPMENT.md` document install and local development.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S4 | inline | done — `internal/paths` |
| T2 | S3 | inline | done — `internal/config` |
| T3 | S5 | inline | done — `internal/store` |
| T4 | S6 | inline | done — `internal/challenge` |
| T5 | S1, S2 | inline | done — `internal/cli` |
| T6 | S7 | inline | done — 9 test files |
| T7 | S8 | inline | done — 4 documents + ADR-010 |

## Evidence

| Check | Result |
| --- | --- |
| `make check` | fmt-check, vet, and all tests pass |
| `./bin/pantheon version` | `pantheon 0.1.0 (commit 1bd4e33, …)` |
| bare `pantheon` | creates data/config/cache + `pantheon.db`, schema version 1 |
| `pantheon config` | resolves editor `nvim`, prints all paths and row counts |
| `pantheon explore` with the real catalog | lists the three challenges from `pantheon-challenges` |
| `pantheon explore` without a source | actionable guidance, exit 1 |
| `pantheon test` | `not implemented in this phase: …`, exit 3 |
| `pantheon history` | "Nothing recorded yet." |
| isolation | every CLI test redirects the three `PANTHEON_*_HOME` variables |
| schema pins | digests of both embedded schemas asserted |

## Log

**L1** — Phase 03 brief. Verbatim constraint: *"Do not create fake functionality."* And: *"Do not implement the full visual TUI yet."*

**L2** — User clarification received with the phase: *"TEN EN CUENTA QUE LOS RETOS SERAN TODOS DE LOGICA, O DE CONSTRUIR ALGO PAQUEÑO (CALCULADORA) PERO FULL SCRIPTS, AL MENOS PARA EMPEZAR"*. Recorded as a Phase 04 input: the content direction is self-contained scripts and logic problems, not multi-file projects. Consequence for the runner milestone: black-box execution (program in, stdout compared) is likely a better fit than the unit-test convention currently used by the Phase 02 challenges, and is language-neutral. Recorded as UD-11 in `docs/OPEN-DECISIONS.md`; not implemented here.

**L3** — Decisions taken in this phase:

- macOS/Windows now use platform-native directories, per the phase brief, superseding ADR-006 §6. Recorded as **ADR-010** because the on-disk contract is expensive to change after release.
- Kept the package name `store` (not `storage`) to match ADR-006 and this repository's existing architecture document; renaming a persisted concept is not cosmetic.
- Did **not** add Bubble Tea. The phase brief says "for future TUI integration" and §9 says not to implement the TUI; importing a UI framework with zero call sites is a dependency without a caller. Lip Gloss **is** used, for real, in `internal/ui`.
- `catalog` loading supports local files only; an http source is recognised and refused with `ErrRemoteSource` rather than treated as "no catalog". The distinct error is what lets `explore` explain which problem the user has.
- Schema files are copied into `assets/schemas/` and their SHA-256 pinned by a test, so drift between repositories breaks the build rather than a user's run.

**L4** — Defects found and fixed during implementation:

- `internal/store` initially stored timestamps with `time.RFC3339Nano`. Because that layout trims trailing zeros, `ORDER BY started_at` disagreed with chronology: a later attempt sorted first. Fixed with a fixed nine-digit fraction; a test now asserts attempt ordering.
- The initial `Theme` relied on Lip Gloss's global renderer, which silently disables colour when stdout is not a TTY — including when the caller asked for colour via `CLICOLOR_FORCE`. Themes now own a renderer with an explicit colour profile, which also makes styling testable.
