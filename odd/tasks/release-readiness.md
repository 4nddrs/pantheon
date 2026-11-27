# Release readiness: identity, truth in the docs, and a visible workflow

**Objective.** Close the decisions that block a first tag, make the documentation
describe what the code actually does, and make the product's real workflow visible.

**Repository.** `pantheon` (Core); `pantheon-challenges` only for `LICENSE`.
**Branch.** `feat/identity`. **Runner.** `go test ./...`; gate is `make check`.

## Specs

- **S1** — `LICENSE` exists in both repositories (MIT, "Pantheon contributors"), and
  the README states it. The manifests already declared `license: MIT`; the repository
  now agrees with them.
- **S2** — ADR-015 settles UD-01 (module path stays `github.com/4nddrs/pantheon` for
  v1) and UD-07 (MIT for code and content).
- **S3** — `OPEN-DECISIONS.md` marks UD-01, UD-03, UD-07 and UD-11 resolved, with the
  pointer to the record that resolved each. UD-03 is option D: there is no `submit`
  verb; `test` records the attempt and moves progress.
- **S4** — ROADMAP M8 and ARCHITECTURE stop promising a `submit` verb that will not
  exist.
- **S5** — `docs/WORKFLOW.md` shows the real workflow with transcripts captured from a
  terminal: catalog over HTTPS, today, package verification, the interface screens,
  the consent gate, the failing starter suite, history, and the on-disk layout.
- **S6** — The instructions preview on the challenge screen shows the first prose
  paragraph, not flattened tables and code fences.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S1, S2 | inline | done — `LICENSE` in both repos, ADR-015 |
| T2 | S3, S4 | inline | done — OPEN-DECISIONS, ROADMAP, ARCHITECTURE |
| T3 | S5 | inline | done — `docs/WORKFLOW.md` from captured sessions |
| T4 | S6 | inline | done — `roflatten` rewrite + test |

## Evidence

| Check | Result |
| --- | --- |
| `goreleaser release --snapshot --skip=publish` | archives built locally; `LICENSE` is inside them |
| `pantheon sync` with no configuration | fetched the **official HTTPS** catalog (3 challenges) |
| `pantheon start build-your-own-grep` | downloaded and verified the package over HTTPS |
| `pantheon cache list` | one package, 13.2 KB, in use |
| `pantheon test` with no consent, no TTY | exit 1, notice on stderr, nothing run |
| `pantheon test --yes` | suite ran; 10 failures from the shipped starter, as designed |
| screens | captured at 100×32 from tmux: home, explore, challenge, workspace, history, consent, results |
| `make check` | fmt-check, vet, all tests pass |

### Risk

Risk: none. No stored format changes, no contract changes; documentation, a license
file and a preview rendering fix.

## Log

**L1 (verbatim).** "si, haz todas estas cosas... quiero estas en el punto donde podamos
ver cosas como el workflow de alguien que usara esto, como se descargan las cosas, el
diseño"

**Decision.** MIT was not invented for the occasion: every challenge manifest already
declares `license: MIT`, and packages are immutable, so any other content license
would require a new version of every challenge. The module path stays because nothing
external consumes it and no organization exists; ADR-015 records the trigger to
revisit (a tag, a published release, or a first third-party import).

**Verification approach.** The walkthrough uses the real HTTPS source, not a local
fixture, so the download path in the document is the one a user would get. The
transcripts are copy-pasted from `capture-pane` and command output.
