# ADR-002: Bubble Tea as the TUI framework

**Status:** Proposed
**Date:** 2026-11-26

## Context

The brief fixes Bubble Tea, Lip Gloss, Bubbles, and Glamour. That decision is not in question here. What is in question — and what this ADR actually records — is **the boundary you accept by adopting an Elm-architecture UI**: where the TUI lives, what it may know, and what must stay outside it.

Pantheon's aesthetic requirements (minimal, calm, editorial, keyboard-first, no boxes-for-the-sake-of-boxes, respects the user's colors) point at *composition* rather than widgets. That favours a styling library over a widget toolkit.

The competing risk is architectural: Bubble Tea's `Update`/`View` model invites putting business logic in `Update`.

## Decision

Adopt the Charmbracelet stack, with these constraints:

1. **`internal/tui` is a leaf frontend.** It is imported only by `internal/cli`, and only for interactive verbs. It receives already-resolved domain data and returns *intents* (e.g. `StartChallenge{ID}`, `OpenWorkspace{Path}`) that `cli` executes.
2. **Nothing in `tui` touches the network, the database, or `os/exec`.** All I/O happens before the program starts or after it returns an intent.
3. **`View()` performs no I/O and no expensive computation.** Layout is pure string composition over precomputed state.
4. **Non-interactive verbs never construct a Tea program.** `pantheon test` must be pipeable and must not require a TTY.
5. **Styling is centralized in `internal/ui/theme`**, which owns palette, semantic styles, and capability detection (`NO_COLOR`, `TERM=dumb`, `CLICOLOR_FORCE`, truecolor probe, width). Views request semantic styles (`theme.Muted`, `theme.Accent`) — never literal colors.

Library roles:

| Library | Role |
| --- | --- |
| Bubble Tea | Program loop, state machine, input handling |
| Lip Gloss | Layout and styling |
| Bubbles | `viewport`, `textinput`, `list`, `spinner` — reused, not rebuilt |
| Glamour | Markdown rendering for challenge instructions, themed to match |

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **`tview` / `tcell`** | Widget-oriented and visually box-heavy. Producing "calm and editorial" means fighting the toolkit's defaults. No first-class testing story comparable to `teatest`. |
| **Raw ANSI + `termbox`** | Maximum control, maximum cost. Every layout and input concern becomes bespoke; the aesthetic budget would be spent on plumbing. |
| **`huh`** (Charm forms) | Useful, but scoped to forms. Not a solution for the browser. May be adopted later for structured prompts. |
| **Web UI in a terminal-adjacent wrapper** | Contradicts the product thesis. |

## Consequences

**Positive**

- `teatest` gives deterministic, golden-file testing of interactive flows — rare for TUI projects and a genuine quality lever.
- The Elm loop makes the browser's state explicit and reviewable.
- Lip Gloss's width/Unicode handling covers the grimmest part of terminal layout.

**Negative**

- `Update` is a magnet for logic that belongs in domain packages. Mitigated by rule 1 (intents out, data in) and by reviewing `Update` for I/O in PR review.
- Bubble Tea's major-version churn (v1 → v2) means the pinned version must be verified and locked at M0. Unresolved: whether to adopt v2 immediately or pin v1 for stability. See `OPEN-DECISIONS` UD-02.
- Alternate-screen buffer complexity: the app must restore the terminal correctly on panic. Requires a defer-based teardown in `main`.

## Reversibility

Medium-high. Because `tui` is a leaf and returns intents, replacing the frontend with another rendering approach would not touch domain packages. That isolation is the point of this ADR.
