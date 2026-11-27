# Visual identity and terminal experience

**Objective.** Phase 05: an interface worth opening when you have no specific goal — calm, keyboard-only, memorable, and honest about the terminal it runs in.

**Repository.** `/Users/4nddrs/appsWeb/pantheon`.

**Runner.** `go test ./...`; gate is `make check`.

## Specs

- **S1** — `pantheon` opens the interface when stdout is a terminal; a pipe gets the plain summary.
- **S2** — Six screens: home, explore, challenge, workspace, results, history. One frame owns header, rules, margins and footer.
- **S3** — No screen contains a colour, a glyph, or an escape sequence. All styling comes from `internal/ui`.
- **S4** — Themes: default, nord, catppuccin, gruvbox, mono, terminal. `terminal` uses the terminal's own sixteen colours and shifts selection to weight plus underline.
- **S5** — Three explicit fallbacks: no colour (`NO_COLOR`, `TERM=dumb`, non-TTY), ASCII glyphs (`PANTHEON_ASCII`, non-UTF-8 locale), no motion (`PANTHEON_NO_ANIMATION`).
- **S6** — The interface performs no I/O. Screens see `tui.Service`, implemented in `cli` over `app.App`.
- **S7** — The editor opens via `tea.ExecProcess`, suspending and restoring the interface. No embedded editor.
- **S8** — Help is generated from the keymap, so it cannot drift from the handlers.
- **S9** — Results distinguish pass, fail, skip, build error, timeout and missing toolchain, with per-test detail and an opt-in output block.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S3, S4, S5 | inline | done — `internal/ui` tokens, palettes, components |
| T2 | S2, S6 | inline | done — `internal/tui` frame, service, commands |
| T3 | S2 | inline | done — six screen bodies |
| T4 | S7 | inline | done — `editor.Command` + `tea.ExecProcess` |
| T5 | S1 | inline | done — `runWelcome` branches on TTY |
| T6 | S8 | inline | done — `helpSections` |
| T7 | S9 | inline | done — results screen |

## Evidence

| Check | Result |
| --- | --- |
| `make check` | format, vet, all tests pass |
| width test | every screen at 56/80/120/200 columns, no line over the width |
| ASCII test | no Unicode glyph leaks when the ASCII set is selected |
| empty states | no catalog, no workspaces, no filter matches each explain and offer the fix |
| verdicts | pass, fail, timeout, toolchain-missing, error each render distinctly |
| long content | a 90-character title truncates instead of wrapping the layout |
| navigation | explore → cursor → back → help → back all verified |

## Log

**L1** — Phase 05 brief. Verbatim: *"Do not settle for a generic collection of bordered boxes."* / *"Do not assume a specific terminal width."*

**L2** — Decisions recorded in **ADR-012**:

- One frame, six bodies: screens return content only.
- Indentation applied by the frame. The first version prefixed each block with a margin at the call site, which indents only the first line of a multi-line string and produced a layout that drifted one column per row — a bug visible only on lists.
- No borders anywhere; structure is margin, rule, spacing and weight.
- Selection is weight, not background, so the terminal's own selection colour survives. In `terminal` theme it is weight plus underline.
- **Glamour is deliberately not integrated yet.** A four-line preview is not a place where Markdown rendering helps; a full document belongs on a reading surface with its own scroll. Recorded rather than half-done.

**L3** — Two layout regressions were caught by the width test while writing the phase: footer hints overflowing at 56 columns, and an unwrapped empty-state hint. Both fixed by wrapping at the call site.

**L4** — Help overlay was regenerated twice. The first version was a vertical list that exceeded a 24-row terminal; the second put shortcuts inline and wrapped them, which fits without a scroller.
