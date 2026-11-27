# Today, and a release snapshot that builds

**Objective.** Two deliverables in Pantheon Core: make `pantheon today` a real front
door with a documented selection rule (plus the same suggestion on the home screen),
and prove the GoReleaser configuration builds every supported target without
publishing anything.

**Repository.** `pantheon` (Core). Content repository untouched.

**Branch.** `feat/today`. **Delivery.** `ask-on-risk`. **Runner.** `go test ./...`;
gate is `make check`.

## Specs

- **S1** — `goreleaser check` validates `.goreleaser.yaml` and
  `goreleaser build --snapshot --clean` produces linux/amd64, linux/arm64,
  darwin/amd64, darwin/arm64 and windows/amd64 binaries under `dist/`. Nothing is
  tagged, published or deployed. The snapshot command and the output paths are
  documented in `README.md` and `docs/DEVELOPMENT.md`, and the built sizes are
  reported.
- **S2** — `pantheon today` prints one challenge chosen deterministically from the
  **cached** catalog, seeded by the local calendar date. No network, no account, no
  streak, nothing stored. The answer is stable for the whole local day and different
  the next day.
- **S3** — The rule is documented in `docs/CLI.md` and in a new ADR (013).
- **S4** — The interface's home screen leads with the same daily suggestion, one
  keystroke from the challenge screen, and keeps every element it had before.
- **S5** — Tests prove: the same date picks the same challenge; the pick rotates and
  covers the catalog before repeating; an empty catalog degrades with an explanation;
  the command works offline.
- **S6** — The theme system is untouched, no Rust/Python/JavaScript runner is added,
  and nothing is published, tagged or deployed.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S1 | inline | done — `goreleaser check` + `build --snapshot --clean`, five targets |
| T2 | S2 | inline | done — `internal/today`, `internal/cli/today.go` |
| T3 | S2, S4 | inline | done — home card, `t` key, generated help |
| T4 | S3 | inline | done — `docs/CLI.md`, ADR-013, ADR index |
| T5 | S5 | inline | done — rule, CLI, and TUI tests |
| T6 | S1, S6 | inline | done — snapshot docs, no publish action taken |

## Evidence

| Check | Result |
| --- | --- |
| STEP 0 `pantheon: make check` | passes on this machine |
| STEP 0 `pantheon-challenges: make validate` | 3 challenge versions valid |
| STEP 0 `pantheon-challenges: make test` | **fails** here: published digests assume 0644 files; `/Data` is fuseblk and marks every file 0755. Same generation on ext4 matches byte for byte. Not fixed in this branch — see below. |
| `goreleaser check` | 1 configuration file validated |
| `goreleaser build --snapshot --clean` | build succeeded; 5 binaries, 12.44–13.43 MiB each, magic/arch verified |
| `make check` | fmt-check, vet, all tests pass |
| `pantheon today` against the real published catalog | picks `build-your-own-grep` for 2026-11-27, exit 0 |
| `pantheon today` with the source pointing at a missing file | same answer, exit 0 — the cache is enough |
| differential run vs base commit | `version`, `help`, `explore`, `history`, `cache list`, `sync`, `config --json`, piped `pantheon` identical except the new `today` one-line help |
| snapshot binary end to end | `dist/pantheon_linux_amd64_v1/pantheon sync` then `today` prints the same challenge |

### Risk

Risk: none. No data migration, no stored format, no auth, no concurrency, no new
dependency. The one contract that changes — `today` no longer exits `3` — is the
requested change; `help` differs only in that command's one-line description.

## Log

**L1 (verbatim).**

> Prepare this machine and continue the Pantheon project.
>
> STEP 0 (do now, report real output)
> 1. mkdir -p /Data/projectsLinux && cd /Data/projectsLinux
> 2. git clone https://github.com/4nddrs/pantheon.git
> 3. git clone https://github.com/4nddrs/pantheon-challenges.git
> 4. cd pantheon && make check
> 5. cd ../pantheon-challenges && make validate && make test
> If any step fails, report it before writing code — this is the first real Linux run of the project.
>
> CONTEXT
> Go 1.24+, no cgo (pure-Go modernc SQLite). Existing: https catalog sync, verified package install (size+SHA-256, hardened tar), Go and C runners (suite + script modes), six-screen Bubble Tea TUI, SQLite, six themes. Read docs/ARCHITECTURE.md, docs/SECURITY.md, docs/CLI.md, docs/adr/ before coding. Conventions: ADRs for expensive decisions, tests that verify behaviour, no fake functionality (unimplemented commands exit 3 and say why).
>
> TASK 1 — installable binary
> goreleaser check + goreleaser build --snapshot --clean (install goreleaser if missing). Fix failures for linux/amd64+arm64, darwin/amd64+arm64, windows/amd64. Do NOT publish or tag. Document the snapshot command and output path in README and docs/DEVELOPMENT.md. Report binary sizes.
>
> TASK 2 — "today" as the front door
> "pantheon today": deterministic pick from the CACHED catalog seeded by local date. No network, no account, no streaks. Stable within a day, different next day. Primary suggestion on the TUI home screen without removing anything else. Document the rule in docs/CLI.md and record it in a new ADR. Tests: same date same challenge; rotation; empty catalog degrades; offline works.
>
> CONSTRAINTS
> Do not touch the theme system. Do not add Rust/Python/JS runners. Do not publish, tag or deploy. Every claim must be something you ran.

**STEP 0 finding (pantheon-challenges).** `make test` fails on `TestPublishedCatalogMatchesContent`.
Reproduced and isolated: `scripts/pch` sets each tar entry's mode from the source file's
executable bit. This machine's `/Data` is a `fuseblk` (NTFS) mount that reports `0755`
for every file, so every package entry becomes `0755` and each digest differs from the
published catalog. Generating the same tree on ext4 reproduces the committed catalog
byte for byte, which proves the content is unchanged and the cause is filesystem mode
detection. Not fixed here: it is a change to the content repository's tooling, and
STEP 0 asked for a report before code. A fix would read the mode from git's index
(`git ls-files --stage`) when the tree is a checkout, falling back to the filesystem.
