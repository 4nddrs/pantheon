# Challenge Specification v1

**Objective.** Implement the public Pantheon Challenge Specification `1.0` in `pantheon-challenges`: both JSON Schemas, contributor validation tooling, a reproducible catalog generator, three example challenges that actually work, and the specification documentation.

**Repositories.** Work happens in `/Users/4nddrs/appsWeb/pantheon-challenges`. Core is touched only for this tracking document.

**Test runner.** `go test ./...` inside `scripts/pch` (validator/generator). Challenge suites are verified with `go test` in a scratch copy.

## Specs

- **S1** — A challenge manifest is declarative: YAML, with required `spec_version`, `id`, `version`, `title`, `description`, `category`, `difficulty`, `authors`, `license`, `languages`, `instructions`, `validation`; optional `subtitle`, `estimated_time`, `tags`, `hints`, `requirements`. No field may accept an arbitrary command string.
- **S2** — Each `languages[]` entry declares exactly `id`, `name`, `runner`, `starter`, `tests`. The runner determines the build/test convention; the manifest never names a command.
- **S3** — `schemas/challenge.schema.json` and `catalog.schema.json` are valid JSON Schema Draft 2020-12 and reject unknown properties, unsafe paths, unknown enums, and a language entry missing either `starter` or `tests`.
- **S4** — `catalog.json` contains `schema_version`, `catalog_version`, `generated_at`, `publisher`, `challenges[]`; each entry carries identity, presentation metadata, and a `package` object with `url`, `format`, `size`, `sha256`. Multiple versions of one challenge appear as multiple entries.
- **S5** — `pch validate` parses YAML, validates against the schema, checks semantics (id/version match directory, files exist, paths safe, no duplicate versions, languages consistent), and prints actionable errors. It never needs Pantheon Core.
- **S6** — `pch catalog` discovers and validates every challenge, fails on any invalid one (no silent skips), builds deterministic `.tar.gz` packages, computes size and SHA-256, and writes deterministic `catalog.json`.
- **S7** — Three example challenges exist: `build-your-own-grep`, `implement-a-hashmap`, `build-your-own-shell`. Each starter fails its suite; each has a reference solution that passes. Language sufficiency is honest: only languages with working starters and tests are declared.
- **S8** — `CONTRIBUTING.md` lets a contributor create, validate, package, and submit a challenge without Go or Core knowledge.
- **S9** — Automated tests cover valid and invalid manifests, missing files, unsafe paths, duplicate versions, catalog generation, checksums, and byte-identical repeat generation.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S3 | inline | done — both schemas, Draft 2020-12, `additionalProperties: false` |
| T2 | S5, S6 | inline | done — `scripts/pch` (separate module) |
| T3 | S1, S2 | inline | done — `SPEC.md` |
| T4 | S7 | inline | done — three challenges, all verified red/green |
| T5 | S9 | inline | done — 20 tooling tests incl. whole-repo gate |
| T6 | S6 | inline | done — catalog.json generated and committed |
| T7 | S8 | inline | done — `CONTRIBUTING.md`, `Makefile`, CI workflow |

## Evidence

| Check | Result |
| --- | --- |
| `make validate` | 3 challenge versions valid, 0 problems |
| `make test` | `ok github.com/4nddrs/pantheon-challenges/scripts/pch` |
| `make catalog-reproducible` | catalog is deterministic (byte-identical across runs) |
| grep starter | 10/10 tests fail; reference solution passes |
| hashmap starter | 9/9 tests fail; reference solution passes |
| shell starter | 22/22 tests fail; reference solution passes |
| package inspection | `tar -tzf` shows sorted, prefix-free, relative entries only |
| commit | `084e9d5` in `pantheon-challenges` |

Reference solutions were written in throwaway directories and never committed, per S7 and CONTRIBUTING §7.


## Log

**L1** — Phase 02 brief: implement Challenge Specification v1 in `pantheon-challenges`. Verbatim constraint: *"Do not pretend to support a language if its starter and tests do not actually work."* And: *"Do not silently ignore malformed challenges."*

**L2** — Design decisions taken during implementation:

- Tooling is a **separate Go module** at `scripts/pch` with its own `go.mod`/`go.sum`. It is not a dependency of Core, and Core is never imported. Rationale: dependency pinning via `go.sum`, deterministic output, a single static binary contributors can download, and no second language for maintainers. Cost: running it locally from source needs Go; `CONTRIBUTING.md` documents the prebuilt-binary path as the primary route.
- No `test_framework` manifest field in spec 1.0. The `runner` value implies the convention, which keeps the manifest at the brief's field list and avoids a framework/runner compatibility matrix at validation time. ADR-009's framework table documents what each runner *parses*, not what an author *declares*.
- `instructions` and `hints` are repository-relative paths to Markdown, so "verify referenced Markdown files" is a real check rather than a naming convention.
- `estimated_time` is an integer number of minutes: machine-comparable and unambiguous.
- Packages are deterministic archives (sorted entries, epoch mtime, uid/gid 0, no gzip name/timestamp) so that SHA-256 is stable across machines and repeated runs — S9's byte-identical requirement depends on it.
- Generated output goes to `dist/`; the root `catalog.json` is a committed copy for review. Relative package URLs resolve when `dist/` is published as a tree; `-base-url` makes them absolute when hosting is decided.
- One language per example challenge (Go), since only Go, C, and Python toolchains are installed and Go gives real per-test detail. Declaring C or Rust would be pretending.
