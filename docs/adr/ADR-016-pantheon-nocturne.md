# ADR-016: Pantheon Nocturne — visual identity and application shell

**Status:** Accepted
**Date:** 2026-11-27

## Context

ADR-012 defined a coherent frame: semantic styles, no colour outside `internal/ui`,
no boxes, and a tested fallback for every capability. It was written before anyone
could see the result — a `DefaultContext` defect kept the interface from opening in a
shipped binary — and the first real look showed why that mattered: the home screen was
a stack of blocks separated by full-width rules, with no mark, no hierarchy and no
identity.

The product is a personal workshop for people who program for the love of it. A
workshop has a door worth opening. The interface is the product's most distinctive
part, and the most expensive to retrofit later.

## Decision

### Nocturne is the identity

Pantheon Nocturne is the default theme: deep violet surfaces, violet structure, pink
interaction, lavender emphasis, and semantic green/amber/red/blue reserved for state.
The tokens are hex values in `internal/ui/theme.go` — no screen names a colour, and
every component asks for meaning.

Five themes ship: **nocturne**, **frost**, **earth**, **mono**, **terminal**. The
configuration names written against the earlier palettes (`default`, `nord`,
`catppuccin`, `gruvbox`) resolve to the closest new theme, because themes are content,
not contract, and a configuration must keep loading.

### The shell

Every screen renders inside one shell:

```
◇ PANTHEON  0.1.0                                     <context>
    HOME   EXPLORE   WORKSPACE   HISTORY   SETTINGS
──────────────────────────────────────────────────────────────
   body
 NORMAL  HOME  3 CHALLENGES              T TODAY  E EXPLORE  ? HELP
```

- **Header**: mark, product name, version, and the one contextual fact worth carrying
  (the challenge you are in). Never taller than one line.
- **Navigation**: five primary sections. A section that does not exist yet is shown
  disabled, because a tab that lies is worse than a tab that says "not yet".
- **Panels**: the primary container. A panel is a bordered region with its title set
  into the top border; it is the only box in the interface, and screens compose it
  instead of drawing their own rules.
- **Status bar**: mode (NORMAL/INSERT), section, the contextual count, and the
  shortcuts that fit. It is the only place transient messages appear, so a failure
  cannot scroll away with the content.

This supersedes ADR-012's "no boxes" clause. The rest of ADR-012 stands: one frame,
semantic styling, no colour outside `internal/ui`, tested fallbacks, and no motion
that anything waits on.

### Typography

Monospace only, from the user's terminal; Pantheon never installs or selects a font.
Hierarchy is weight, spacing, case and colour: titles bold and rare, section labels and
metadata uppercase, body regular, hints quiet. Uppercase is a label, never a
paragraph.

### Capability ladder

The theme carries the rendering profile, detected once from the real output stream:
true colour, 256 colours, 16 colours, or no colour. The same component tree renders at
every step:

- **Terminal native** uses the sixteen ANSI base colours and reverse video for
  emphasis, so the user's own scheme wins.
- **ASCII** swaps every glyph for a plain equivalent (`+ - |`, `*`, `#`), and drops
  nothing but the box-drawing shapes.
- **No colour** leaves structure, case and weight carrying the hierarchy.

### The page background is not painted

Surfaces are carried by panel borders and by the filled navigation and status bars.
The page background stays the terminal's own. A forced fill would fight transparent
terminals, light schemes, `NO_COLOR`, and every nested style reset — and a theme that
paints over the user's environment is the opposite of a terminal-native tool. The
identity survives: violet structure, pink interaction, and filled chrome.

### Responsive rules

| Width | Behaviour |
| --- | --- |
| < 72 | Navigation hidden; the section name in the status bar is the navigation |
| < 96 | The contextual count leaves the status bar |
| < 110 | `q quit` leaves the status bar; `?` remains one keystroke away |
| 56–200 | Panels and lists fit; the layout test asserts it at 56, 80, 120 and 200 |

### Motion

One animation: the wordmark reveals letter by letter in about 270ms, and nothing waits
on it. `PANTHEON_NO_ANIMATION` renders the final frame. Everything else — the spinner —
is a loading indicator, not decoration.

## Alternatives considered

**Paint the full background in `#191827`.** The reference look, and the most obvious
way to make Nocturne unmistakable. Rejected: it overrides the user's terminal
background, produces visible seams wherever a nested style resets, and cannot be
honoured under `NO_COLOR` without a second rendering path. Filled chrome plus borders
carries the identity without taking the page.

**Keep ADR-012's borderless style and improve spacing only.** Cheaper, and the previous
attempt proved it is not enough: without panels there is no structure to scan, and
every screen reinvents its separators.

**One giant ASCII logo on every screen.** Rejected: it is the most common way a
terminal tool looks like a demo instead of a tool. The mark is one line, and the
wordmark appears on the landing screen only.

**A custom font.** Impossible and forbidden: the terminal owns its font.

## Consequences

- `internal/ui` owns the tokens, the shell components (`TabBar`, `StatusBar`, `Panel`,
  `Welcome`, `Progress`, `Badge`), and the capability ladder.
- Screens compose components; none of them draws a border, a rule or a fill by hand.
- Phase status: the shell, the home screen, panels on the explore and history lists,
  and the consent overlay are rebuilt. The remaining screens keep their Phase 04
  bodies inside the new shell until Phase C, and the settings screen and command
  palette do not exist yet.
- Legacy theme names keep working through aliases; `ThemeNames()` lists the canonical
  five.

## Revision — full screen, Catppuccin palette (same day)

Two decisions above were reversed after seeing the result in a real terminal:

- **The page background is painted.** `Theme.Backdrop` fills every cell with the
  theme's page colour, pads the frame to the terminal size, and re-applies the fill
  after every nested style reset so no cell is left transparent. The screen is the
  product, not a framed document on someone else's canvas. Pipelines, `NO_COLOR` and
  the terminal-native theme still get no paint.
- **Catppuccin Mocha is the default palette.** After using Nocturne, the maintainer
  asked for the Catppuccin family: base `#1E1E2E`, mauve structure, pink interaction,
  lavender emphasis. `catppuccin` is now a real theme and the default; `nocturne`
  remains available, and `default` resolves to `catppuccin`.

A third change followed the same evening, after the first real screenshot:

- **The wordmark is art.** `PANTHEON` is set in box-drawing capitals (ANSI Shadow
  shapes) with one style per row: lavender over mauve over pink. Two smaller forms
  exist for narrower terminals and a plain ASCII alphabet for terminals without
  UTF-8, at the same size. Letters are drawn, not typed: a spaced-caps wordmark reads
  as a heading, not as an identity.

A fourth pass made the interaction vocabulary explicit: shortcuts are keycaps on a
surface (` t open `), a selected row is a filled band in the list rather than a
marker before the text, and classifications (category, difficulty) are pills. All
three degrade: without fills they fall back to a chevron and plain uppercase text.

A fifth pass turned the body into panes, the way a terminal IDE does. Explore and
history are master-detail: a list pane and a detail pane, each filling the body
height, split at 100 columns and stacked below it. Home puts the mark and the
question side by side when the width allows, and the page uses the terminal's width
with a four-column gutter — no page cap, because capping and centring a wide terminal
trades a readable line for two large empty margins. `PanelSize` and `JoinColumns` are the primitives; a pane
that stops at its last line is no longer possible.

A sixth pass rebuilt the home screen around what actually exists: the mark and the
workshop state on one row, a focus card whose progress comes from the last recorded
attempt, and two panes — next challenges and recent attempts — filling the lower half.
The tabs carry their number, and `1`–`5` switch views. Two requests were declined as
written: a **streak** (the product keeps none, ADR-013) is replaced by a seven-day
histogram of real attempts, and a **"Stage 3/6"** bar is replaced by tests passed over
tests run, because challenge manifests declare no stages.

A seventh pass brought the tone back to the workshop. The home card is the active
challenge, with its files, a checks-green bar and the four actions that matter
(open, editor, run, switch); the lower panes are "more challenges" and a session log.
The workspace became a workbench: the statement on the left with a normalised
Markdown view and j/k scrolling, the environment and last run on the right. Copy
dropped the exam register — "0 of 10 checks green", "last run 12m ago" — without
hiding a failure.

An eighth pass took the home screen back to almost nothing: the mark, a greeting, the
challenge in focus marked by one accent gutter, a compact list of the others, and a
single recent line. The boxes, the session panes and the header metrics were removed.
Minimalism is the feature; History keeps the record, so Home does not have to.

A ninth pass gave the interface a window: a centred, rounded frame at most 100 columns
wide, carrying the brand and version in its top edge, the navigation inside it, and
the controls written into its bottom edge. The frame sizes to its content and is
centred, so the terminal around it is margin. Every box gained two columns of inner
padding, and a panel no longer loses a trailing padded row.

The shell, components, capability ladder and the "no state by hue alone" rule are
unchanged.

## Status

Accepted. Phases A (foundation) and B (home) of the design brief are implemented and
verified in a real terminal; the remaining screens are tracked as Phase C.
