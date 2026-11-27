# Pantheon Nocturne — visual foundation and home

**Objective.** Replace the ad-hoc visual layer with a design system: centralized
colour tokens, a default identity (Nocturne), an application shell, reusable
components, and a home screen that feels like a workshop door. Phases A and B of the
design brief; the remaining screens are Phase C.

**Repository.** `pantheon` (Core). **Runner.** `go test ./...`; gate is `make check`.

## Specs

- **S1** — Nocturne is the default theme, with the brief's tokens: violet structure,
  pink interaction, lavender emphasis, semantic state colours, hex values centralized
  in `internal/ui`. Five themes ship (nocturne, frost, earth, mono, terminal); earlier
  names resolve as aliases so a configuration keeps loading.
- **S2** — The rendering profile is detected once from the output stream (true colour,
  256, 16, none) and carried by the theme; components degrade without a second
  rendering path.
- **S3** — The shell: header (mark, wordmark, version, context), primary navigation,
  hairline, content, status bar (mode, section, context, shortcuts that fit).
- **S4** — Panels are the only container: a border with the title set into it. ASCII
  uses `+ - |`; no screen draws its own border.
- **S5** — Responsive by subtraction: navigation below 72 columns, context below 96,
  the quit hint below 110. Nothing is clipped mid-word; the layout test covers 56,
  80, 120 and 200.
- **S6** — Home: mark, tagline, clock-based greeting, one question, at most two panels,
  and today/continue sharing a panel when they are the same challenge.
- **S7** — Typography: monospace only, uppercase for labels and metadata, bold used
  sparingly, hierarchy from weight, case, colour and space.
- **S8** — The page background stays the terminal's; surfaces are carried by borders
  and filled chrome. Recorded as a decision, not an omission (ADR-016).
- **S9** — One animation: the wordmark reveal, ~270ms, suppressed by
  `PANTHEON_NO_ANIMATION`, and nothing waits on it.
- **S10** — Explore and history lists are panels; the consent prompt is a panel.

## Tasks

| ID | Specs | Route | Status |
| --- | --- | --- | --- |
| T1 | S1, S2 | inline | done — tokens, five themes, aliases, `DetectProfile` |
| T2 | S3, S4 | inline | done — `Panel`, `TabBar`, `StatusBar` |
| T3 | S6, S7, S9 | inline | done — home rebuilt |
| T4 | S5 | inline | done — hidden navigation, status-bar subtraction |
| T5 | S10 | inline | done — explore, history, consent |
| T6 | S8 | inline | done — ADR-016 records the background decision |

## Evidence

| Check | Result |
| --- | --- |
| home at 100×32 in tmux | header, tabs, welcome, today panel, status bar |
| home at 56×26 in tmux | navigation hidden, panel and status bar fit |
| true colour capture | `38;2;…` / `48;2;…` sequences; pink active tab, violet panel border |
| ASCII + `NO_COLOR` at 80 | `* PANTHEON`, `+ - |` panels, no escapes |
| capture at ~150ms | wordmark partially drawn (`P A N T`), complete after |
| `make check` | fmt-check, vet, all tests pass |
| `docs/WORKFLOW.md` | every frame regenerated from the current interface |

### Risk

Risk: none. Presentation only: no stored format, no CLI contract, no network.

## Log

**L1.** The design brief (Pantheon Nocturne) supersedes the earlier "do not touch the
theme system" instruction; the theme system is what this work is about.

**Scope decision.** Phases A and B land here. Phase C (explore list density, challenge
detail panels, workspace, results, history detail, settings) and the command palette
remain open; claiming them without the same verification would be the fake work the
project exists to avoid.

**Trade-off.** The page background is not painted. The reference look is a dark
surface everywhere; forcing it would override the user's terminal, break under
`NO_COLOR`, and leave seams wherever a nested style resets. Borders and filled chrome
carry the identity instead; ADR-016 records the reasoning and the alternative.

## Revision — full screen and Catppuccin

The first pass left the page background to the terminal and shipped Nocturne as the
default. After using it, the maintainer asked for the opposite on both counts:

- **Full screen.** `ui.Theme.Backdrop` pads the frame to the terminal size and fills
  every cell with the theme's page colour, re-applying the fill after every nested
  style reset. Verified by parsing a tmux capture of an 80×24 pane: 740 printable
  cells, 0 with the default background. Pipelines, `NO_COLOR` and the terminal-native
  theme still get no paint.
- **Catppuccin Mocha is the default**, as a real theme (base `#1E1E2E`, mauve
  structure, pink interaction, lavender emphasis). `nocturne` stays available and
  `default` resolves to `catppuccin`.

ADR-016 carries the revision; the earlier decision is recorded, not erased.

### Revision — the wordmark as art

The typeset wordmark was too quiet for a front door. It is now ASCII/ANSI art in
three sizes (box-drawing at 71 columns, half blocks at 39, plain ASCII without
UTF-8), each row one gradient band: lavender, mauve, pink. Verified at 100x32, 80x30,
56x26, 44x20 and in ASCII mode; the bytes carry one escape per row, not per glyph, so
the entrance does not stutter over SSH.

### Revision — interaction as objects

Shortcuts became keycaps (`ui.Key`, `ui.Action`), selection became a filled row
(`ui.FillRow`, which restores the surface after every nested reset), and badges became
pills. Without colour or on the terminal-native theme the same screens fall back to a
chevron and plain text, so the layout does not depend on fills.

### Revision — panes, and the whole terminal

The layout was a single column against the left edge. It is now a pane layout:
`PanelSize` gives a pane a fixed height, `JoinColumns` places two panes side by side
with ANSI-aware padding, and the screens use them. Explore and history are
master-detail at 100+ columns and stack below that; home puts the wordmark and the
question on one row when both fit. The content budget is the terminal width, not a
capped page.

Verified at 120x34, 80x28 and 56x24, and by the layout test at 56/80/120/200.

### Revision — the help map as a screen

Help was a plain two-column list. It is now the same vocabulary as everything else:
keycaps, aligned description columns, and two panes (keyboard / more) when the width
allows. On a small terminal it falls back to a compact grid so every binding still
fits; help that scrolls off the screen is not help.

### Revision — the home screen as a dashboard

The home now uses the whole body: mark and workshop state on one row, a focus card
with badges (language, difficulty, time) and a real progress bar from the last
attempt, and two panes — up next (browsable with j/k, enter opens) and recent
attempts. Numbered tabs with `1`–`5` navigation.

Declined as written: a streak (ADR-013 forbids one) and a staged progress bar (the
manifest has no stages). The substitutes are real data: a seven-day histogram and
tests passed over tests run.

### Revision — polish pass on home

The lower panes now size to their rows (one line of air above and below) instead of
stretching to a fixed height. Each next-challenge row carries language, difficulty and
estimate; the focused row gets a `▸` marker inside the filled band. The progress bar
renders the completed run in the success colour and the remaining run faint, so 0%
still reads as a bar, and the count, verdict and bar share the state colour. The
sparkline dims empty days. The status bar no longer prints `q quit` twice.

### Revision — workshop tone

Home's card is the active challenge: files path, checks-green bar, and open / editor /
run / switch. The lower panes are "more challenges" and a session log (opened,
started, checks run). The workspace is a workbench: a normalised statement pane with
j/k scrolling on the left, environment and last run on the right, with the recorded
attempt shown when the current session has no result. Copy avoids the exam register
without hiding failures.

### Revision — air on home

The card keeps only what the session needs: name, one quiet metadata line, a
two-line description, the checks bar with `0/10` and the last run, and one primary
action with the secondary keys kept light. The filesystem path left the card (it
belongs in the workspace), "more challenges" rows carry `GO · ~3H` with a blank line
between them, and the session log uses short lines with the time on the right edge.

### Revision — depth and a live side pane

The focused surface follows the keyboard: the card is accented at rest and dims when
the challenge list takes focus. The lower panes expand to a clean row above the status
bar. The progress bar gained rails so an empty track reads as a bar at 0%. Browsing
`more challenges` swaps the right pane from the session log to a live preview of the
selected challenge, and escape restores it.

### Revision — a little margin, not a frame

The four-column gutter stayed; the 120-column page cap and its centring did not. On a
184-column terminal that cap left 32 empty columns on each side, which reads as waste,
not as air. Panels use the width; prose keeps a 110-column measure inside them.

### Revision — minimal home

Boxes, session panes and header metrics removed. Home is the mark, a greeting, the
challenge in focus behind a single accent gutter, a compact list of the others (fixed
name column, metadata after two spaces), one recent line, and a three-hint status bar.
History keeps the record; Home does not have to.

### Revision — the framed window

The shell became a centred, rounded window (max 100 columns) with the brand in the top
edge, navigation inside, and controls in the bottom edge; the frame sizes to content
and centres, so leftover terminal space is margin. Panels gained two columns of inner
padding. Fixed along the way: a padded pane lost its last row when that row was blank,
and the master-detail split thresholds still assumed the old full-width page.
