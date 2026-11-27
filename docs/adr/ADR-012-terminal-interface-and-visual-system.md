# ADR-012: Terminal interface architecture and visual system

**Status:** Accepted
**Date:** 2026-11-27

## Context

The interface is the product's most distinctive part, and the most expensive to
retrofit. Three forces had to be reconciled:

- Six screens written independently must read as one product.
- The terminal belongs to the user: their colours, their font, their width, their
  locale. Assuming any of them is how a tool looks broken on someone else's
  machine.
- Rendering must never block. A filesystem read or a test run inside `View()` is a
  frozen interface.

## Decision

### One frame, six bodies

Every screen returns content only. `Model.View` composes the frame: header with
breadcrumb, a rule, the body, a rule, and a footer of shortcuts. That is what makes
the rhythm identical everywhere without six authors agreeing on it.

**Indentation is applied by the frame, not by screens.** One function indents every
non-empty line of the body. The first implementation prefixed blocks with a margin
at each call site, which indents only the first line of a multi-line string and
produced a layout that drifted one column per row — visible only on lists, which is
exactly the bug a per-call margin invites.

### Meaning, not colour

Screens call `theme.Accent`, `theme.Muted`, `theme.Success`. No screen contains a
colour, and no screen contains an escape sequence. The palette is a named set of
roles (`Accent`, `Strong`, `Body`, `Muted`, `Faint`, `Success`, `Failure`,
`Warning`), so a new theme is one map entry rather than a search-and-replace.

### Three fallbacks, each explicitly supported

| Capability | Detection | Fallback |
| --- | --- | --- |
| Colour | `NO_COLOR`, `TERM=dumb`, `CLICOLOR_FORCE`, TTY | every style method returns its input unchanged |
| Unicode | `LC_ALL`/`LC_CTYPE`/`LANG`, `PANTHEON_ASCII` | the ASCII glyph set (`,`, `ok`, `->`, `>`, `-`) |
| Motion | `PANTHEON_NO_ANIMATION` | a static marker replaces the spinner |

Motion is never load-bearing: the spinner accompanies a text label, so removing it
removes decoration and nothing else.

### Terminal-native is a theme, not a mode

`terminal` uses the sixteen ANSI base colours, which the user's terminal remaps to
their own scheme. It is one entry in the palette map, and it sets `Native = true`,
which switches selection from a colour change to weight plus underline — a
background colour would fight the selection colour the user configured.

### No boxes

There are no bordered panels. Structure comes from a left margin, a single
horizontal rule, spacing, and weight. A tiled dashboard of bordered boxes is the
generic look this ADR exists to avoid.

### Async by construction

The TUI holds no application services, only the `Service` interface. Every method
takes a context and is called from a `tea.Cmd`, which Bubble Tea runs off the render
loop. The `cli` package implements the interface over `app.App`; nothing in `tui`
imports the database, the network, or `os/exec`.

The editor is the one interactive exception: `tea.ExecProcess` suspends the program
and hands the terminal over, then restores the screen. That is why `internal/editor`
exposes a `*exec.Cmd` constructor instead of only a blocking call.

### Glamour is not used yet

The brief allows it "where Markdown rendering is appropriate". A one-line preview
inside the detail screen is not that place: rendering a document into four wrapped
lines costs a reader more than it gives. Full Markdown belongs on a dedicated
reading surface with its own scroll, which is a later increment. The honest note is
here rather than a half-integration that makes the detail screen inconsistent.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **Per-screen headers and footers** | Six chances to drift. One frame, no exceptions. |
| **`tview` widgets** | Box-oriented and visually opinionated against the intended calm; no golden-file testing story. |
| **Colours inline with escape codes** | No theme, no fallback, no review. |
| **Borders around each section** | Reads as a dashboard; the brief explicitly rejects "a generic collection of bordered boxes". |
| **Background-filled selection** | Fights the terminal's own selection colour and the user's scheme. |
| **Blocking calls in `Update`** | Freezes the interface during a test run; the whole point of the seam is to avoid it. |
| **A separate `tea.Model` per screen** | Shares nothing; size, theme, and catalog would each be re-plumbed. |

## Consequences

**Positive**

- A new screen cannot look foreign: it returns a body, and the frame gives it
  rhythm, margins and shortcuts.
- Every visual assumption has a tested fallback; the ASCII and empty-state tests
  exist because the first version overflowed at 56 columns.
- Rendering is a pure function of state, so a screen can be asserted in a test with
  no terminal.

**Negative**

- **Layout bugs are arithmetic.** Line width is not enforced by the type system, so
  the test that measures every line against the terminal width is the real
  specification. It caught two regressions while this phase was being written.
- **No scrolling inside the frame.** Lists paginate through `scroll`; a screen with
  genuinely unbounded content would need its own viewport.
- **Strict ASCII mode is coarse** (three-character `ok`/`X` markers). Acceptable:
  terminals without UTF-8 are rare and already used to compromises.

## Reversibility

Medium for the frame, high for the palette. Screen bodies are independent functions
of `(Model) string`, so replacing the frame or adding a tab bar is a change in one
file. The tested invariants — width, fallbacks, empty states — are the parts worth
keeping whatever the frame becomes.

## Revision — the front door (2026-11-27)

The decisions above are unchanged; the rendering was refined once the interface was
reachable from a shipped binary for the first time (a `DefaultContext` defect had
left it dead, so no one had seen it).

- A block-letter masthead opens the home screen, three rows in two tones and a faint
  base. It is drawn from the glyph set, so ASCII mode omits it rather than rendering
  half-blocks as question marks, and a terminal narrower than the mark shows the
  greeting alone.
- The mark draws itself in about 160ms. That is the only decorative motion in the
  program: it is a tick sequence that stops on its own, `PANTHEON_NO_ANIMATION`
  renders the final frame, and nothing waits on it.
- Sections are a label followed by a hairline, not a heading above a full-width rule.
- The only container is a one-column gutter (`▎`, `|` in ASCII). Still no boxes.
- The footer packs into at most two lines instead of truncating, because at 56
  columns the old single line clipped the way out of the program.
