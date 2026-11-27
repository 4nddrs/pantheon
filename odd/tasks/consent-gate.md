# Consent before execution, and the front door it exposed

**Objective.** Implement ADR-014: no challenge version runs before the user has seen
who wrote it and accepted the risk. Fix the defects that blocked reaching that gate
from the shipped binary.

**Repository.** `pantheon` (Core). **Branch.** `feat/consent`. **Delivery.**
`ask-on-risk`. **Runner.** `go test ./...`; gate is `make check`.

## Specs

- **S1** — In a real terminal, `pantheon` opens the interface and `pantheon start`
  launches the editor. Both were dead because `cli.DefaultContext` never resolved
  `IsTerminal`. A pipe still gets the plain summary.
- **S2** — Truncation measures visible columns, not escape sequences. With colour on,
  the footer showed two shortcuts out of six.
- **S3** — `app.Test` refuses with `*app.ConsentRequiredError` until the cached
  content of that challenge version is accepted. Nothing is built, run, or recorded
  while consent is missing.
- **S4** — Consent is stored in the `consents` table keyed by
  `(challenge_id, version)`; a new version asks again, an accepted one never does,
  and the first acceptance timestamp is kept.
- **S5** — The notice names the challenge, version, language, author (from the cached
  manifest, `unknown` when absent), what will run, and that this is not a sandbox. It
  goes to stderr, so stdout carries only the result.
- **S6** — `--yes` accepts; without a terminal and without the flag the command
  explains and exits `1`; declining stores nothing, runs nothing, and the next attempt
  asks again.
- **S7** — The interface shows the same notice as an overlay that owns the keyboard
  (`y`/`enter` accept, `n`/`esc` cancel; `q` is inert there, `ctrl+c` still quits) and
  resumes exactly the run it interrupted.
- **S8** — The author is visible where the decision is made: `pantheon start` prints
  it, and the challenge screen shows it once the package is installed.
- **S9** — `pantheon test --json` exits `1` when the suite fails, like the plain
  output. It previously returned `0`.
- **S10** — SECURITY, CLI, ARCHITECTURE, README and ADR-014 describe what the code
  actually does.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S1 | inline | done — `contextFor` + `ui.IsTerminal(os.Stdout)` |
| T2 | S2 | inline | done — ANSI-aware `Truncate`, precise `stripANSI` |
| T3 | S3 | inline | done — gate in `app.Test` |
| T4 | S4 | inline | done — migration `0002_consents.sql`, `store.consent.go` |
| T5 | S5, S6 | inline | done — `cli/test.go` notice, prompt, `--yes` |
| T6 | S7 | inline | done — overlay in `internal/tui/consent.go` |
| T7 | S8 | inline | done — `StartReport.Authors`, detail row |
| T8 | S9 | inline | done — one exit path for both output modes |
| T9 | S10 | inline | done — ADR-014 accepted; docs updated |

## Evidence

| Check | Result |
| --- | --- |
| `make check` | fmt-check, vet, all tests pass |
| TUI in a tmux pane, before T1 | plain summary printed, `alternate_on = 0` — the interface never opened |
| TUI in a tmux pane, after T1 | `alternate_on = 1`, home screen with today's card |
| footer with colour, before T2 | `t today · e explore` and then nothing |
| footer with colour, after T2 | all six shortcuts on one line at 100 columns |
| consent overlay in a tmux pane | names `build-your-own-grep 1.0.0 go`, `author Pantheon`, the risk paragraph; `y` ran the suite |
| `select * from consents` after accepting | `('build-your-own-grep', '1.0.0', '2026-11-27T18:57:22.374090184Z')` |
| `pantheon test` with no TTY, no `--yes` | exit 1, notice on stderr, no result, state stays `created` |
| `pantheon test --yes` twice | first run accepts, second does not ask |
| `pantheon test --yes --json` on a failing suite | exit 1 and one valid JSON document on stdout |
| differential vs base `c77c37a` | `explore`, `history`, `cache list`, `sync`, `config --json` identical |
| `TestEndToEnd` | starter fails after `--yes`, solution passes without it |

### Risk

Risk: item 1 (schema migration, `consents`) and item 2 (a security gate: a mistake
could run code without consent). Both are covered by tests at the store, application,
CLI and interface layers, and by the real-terminal run above.

## Log

**L1 (verbatim).** "mm esta bien todo, pero toda la UI y todo en ingles" — approval of
ADR-014 together with the standing rule that every artifact (UI, messages, docs) is
in English.

**L2.** The ADR-014 design was approved without changes: gate in `app.Test`, consent
per `(challenge, version)`, `--yes` and no environment variable, overlay in the
interface, authors visible.

**Discovery during implementation.** The gate was unreachable from the shipped
binary: `cli.DefaultContext` never set `IsTerminal`, so the interface and the editor
launch were both dead in production (verified in tmux: plain summary, `alternate_on
= 0`). Fixing it exposed a second defect that had never been observable: `ui.Truncate`
counted ANSI escapes as columns, so with colour enabled the footer lost four of its
six shortcuts. Both were fixed before the consent work continued, because the overlay
lives on that surface.
