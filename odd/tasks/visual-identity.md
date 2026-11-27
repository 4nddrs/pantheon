# The front door: a visual identity worth opening

**Objective.** The interface was reachable for the first time only in the previous
change, and what it showed was a stack of blocks separated by full-width rules: no
masthead, no hierarchy, no craft. Rebuild the home screen and the frame around three
shared components, with one piece of motion that respects the existing fallbacks.

**Repository.** `pantheon` (Core). **Runner.** `go test ./...`; gate is `make check`.

## Specs

- **S1** — A block-letter masthead opens the home screen, in two tones with a faint
  base. ASCII mode omits it instead of rendering broken half-blocks, and a terminal
  narrower than the mark shows the greeting alone.
- **S2** — The masthead draws itself once, in about 160ms, and nothing waits on it.
  `PANTHEON_NO_ANIMATION` renders the final frame; a missed tick costs nothing.
- **S3** — Sections are a label followed by a hairline; the only container is a
  one-column gutter. No borders, no fills.
- **S4** — The home screen holds a masthead, one line of orientation, today's
  challenge, and the workspace to resume. When the workspace is today's challenge,
  one card carries both actions instead of showing the same challenge twice.
- **S5** — The shortcut list left the home body: the footer already lists every key,
  and the cards carry the two actions that matter.
- **S6** — The footer packs into at most two lines instead of truncating, so `quit`
  is visible at 56 columns.
- **S7** — Every existing fallback still holds: no colour, ASCII glyphs, reduced
  motion, and the 56/80/120/200-column layout test.
- **S8** — A new theme tone (`Accent2`) exists in all six themes and is used only
  where two tones carry a shape.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S1, S2, S8 | inline | done — `Glyphs.Banner`, `Theme.Banner`, `Accent2` |
| T2 | S3 | inline | done — `Theme.Section`, `Theme.Card`, `Theme.TwoColumn` |
| T3 | S4, S5 | inline | done — home rebuilt |
| T4 | S6 | inline | done — `packHints`, frame reserves the footer's lines |
| T5 | S7 | inline | done — fallback tests extended |

## Evidence

| Check | Result |
| --- | --- |
| home at 100×32 in tmux | masthead, greeting, today card, complete footer |
| home at 56×26 in tmux | masthead fits, footer wraps to two lines, `quit` visible |
| capture at ~120ms | masthead partially drawn (26 of 42 columns), complete after |
| `PANTHEON_ASCII=1 NO_COLOR=1` | no block art, `|` gutter, `-` rules, same structure |
| `theme: nord` | masthead uses the theme's second tone (152) |
| `make check` | fmt-check, vet, all tests pass |
| docs/WORKFLOW.md | every frame regenerated from the new interface |

### Risk

Risk: none. Presentation only: no stored data, no CLI contract, no network.

## Log

**L1 (verbatim).** "la ui es asquerosa, el panel de inicio todo, tienes bubbleTea, eso
te permite hacer cosas increibles, hazlo mejor, mejores banners, mejores animaciones,
que se vea como algo hecho por amor"

**Constraint.** "Do not touch the theme system" from the earlier phase is superseded
by this request: the theme system is what the redesign is about. The palettes gained
one role (`Accent2`); the semantic styling rule (screens ask for meaning) is intact.

**Trade-off accepted.** The home body no longer repeats the shortcut list. The footer
lists every key, so the block was duplication; if it is wanted back, it belongs in a
component, not copied per screen.
