# ADR-014: Consent before executing challenge code

**Status:** Accepted
**Date:** 2026-11-27

## Context

Pantheon downloads a challenge package and, on `pantheon test`, compiles and runs
the author's test suite together with the user's code. That is third-party code
executing with the user's privileges, on the user's machine, with access to their
files and network (ADR-008).

`docs/SECURITY.md` §2 states that every control it lists "is implemented in code and
covered by a test", including:

> **Consent by design** — The interface names the challenge and its author before the
> first run.

That control does not exist. `grep -rn consent internal/` returns nothing, and
`Detail.Authors` / `StartReport.Authors` are loaded from the manifest and never
rendered by the CLI or the TUI. A user can clone, `start`, and `test` a package
without ever seeing who wrote it. ROADMAP M9 also lists the consent gate as expected
behaviour.

This is the most expensive kind of debt for a project whose stated posture is "never
claim a feature that is absent": a safety property promised in the security document
and silently missing in the code.

Two smaller findings shape the decision:

- `start` executes nothing: it copies the starter, writes state, opens the editor, and
  probes for a toolchain. The first execution of author code happens in `test`.
- The catalog pins a SHA-256 per (challenge, version) and packages are immutable once
  published, so "this exact content" has a natural identity to key consent on.

## Decision

### 1. The gate lives in the application layer, not in a UI

`app.Test` is the single entry point every front end calls. It resolves the workspace,
the cached package, and the manifest, and only then asks whether consent exists for
`(challenge_id, version)`.

- Consent recorded → the run proceeds as today.
- No consent → `app.Test` returns a typed `*app.ConsentRequiredError` carrying the
  challenge id, version, language, and the author list **from the cached manifest**
  (not from the catalog, which is only an index). Nothing is executed, nothing is
  recorded as an attempt, and progress does not move.

The CLI and the TUI cannot bypass the gate, because neither of them starts a runner
directly (rule D3). A front end's only way forward is to obtain consent and call
`app.AcceptConsent(ctx, challengeID, version)` before retrying. The UI decides *how*
to ask; the application decides *whether* it may run.

### 2. Consent is keyed by (challenge, version), stored in SQLite

A new migration adds:

```sql
CREATE TABLE consents (
    challenge_id TEXT NOT NULL,
    version      TEXT NOT NULL,
    accepted_at  TEXT NOT NULL,
    PRIMARY KEY (challenge_id, version)
);
```

Why this shape:

- **Per version, not per challenge.** A new version is new bytes; re-asking is the
  point. Immutability makes the pair a stable identity.
- **Not per workspace.** The same content in two workspaces is the same code. Asking
  twice trains people to dismiss the prompt.
- **A table, not a `preferences` key.** The question "has this content been accepted?"
  is a first-class query, and a KV key would encode a version inside a string and grow
  without a schema anyone can read.
- **Rows are never deleted on a new version.** The record is an audit trail of what
  this machine agreed to run.

### 3. What the notice says

Fixed content, not a paraphrase per front end:

```
challenge  build-your-own-grep  1.0.0
author     Pantheon
code       the starter and the test suite will be built and run
risk       this runs as you, on this machine: it can read your files,
           use your network, and write where you can write.
           Pantheon limits time and output. It is not a sandbox.
docs       docs/SECURITY.md
```

The author line is mandatory. If a manifest carries no authors, the notice says
`author unknown` — an honest gap, not an omission.

### 4. Non-interactive use requires an explicit flag

| Situation | Behaviour |
| --- | --- |
| Interactive terminal | Print the notice, ask `run it? [y/N]`, read from stdin. `y`/`yes` accepts, anything else declines. |
| `--yes` | Print the notice, record consent, run. The flag *is* the consent. |
| Piped / no TTY, no `--yes` | Print the notice and the exact command to accept, exit `1`. Nothing runs. |
| Declined | Nothing runs, nothing is stored, exit `1`. The next run asks again. |

No environment variable grants consent. `PANTHEON_CONSENT=1` in a shell profile would
be invisible, inherited by every future shell and every CI job, and would turn a
deliberate act into a setting someone forgot. A flag appears in shell history and in
the command that was actually run.

### 5. The interface also shows the author where it already shows the challenge

- `pantheon start` prints `author …` next to the challenge and version.
- The TUI challenge screen renders authors next to the category/difficulty badges.
- The TUI asks with an overlay in the existing frame (title, notice, `y`/`n`), not a
  seventh screen. `esc` cancels; the gate re-arms on the next attempt.

This closes the documentation claim in both places it was made: before the first run,
and on the screen where the user decides to start.

## Alternatives considered

**Remove the claim from SECURITY.md instead.** Cheapest option, and dishonest in the
other direction: the user still runs unknown code with no notice. The gate is small
enough that the claim is worth honouring.

**Gate at `start` rather than at `test`.** `start` executes nothing; the risk begins
with the build. Prompting earlier adds friction to an action that cannot hurt anyone
and teaches users to auto-accept before they have read anything.

**Ask on every run, with no persistence.** Maximally safe, practically useless: the
second prompt is answered blind, and the habit transfers to the one that matters.

**`PANTHEON_CONSENT=1` as an environment variable.** See §4. Environment variables are
configuration; consent is an act.

**Consent per catalog source.** Too coarse: one author's package would cover another
author's package from the same origin, which is exactly the substitution the notice
exists to prevent.

**Signed consent receipts.** Would let a third party verify that a user accepted a
challenge. There is no server, no account, and nothing to show anyone; the cost is a
key-management story with no reader. Deferred with UD-08.

## Consequences

- `pantheon test` gains one contract change: scripts must pass `--yes` once per
  challenge version, or run interactively. Documented in `docs/CLI.md`.
- One migration; `docs/ARCHITECTURE.md` §7 gains the table.
- `docs/SECURITY.md` §2 becomes true, and the row gains a test reference.
- The TUI gains a modal state. The width specification now covers it at 56, 80, 120 and
  200 columns like every other surface.
- Consent is **informed consent, not a security control**. It does not make a package
  safe, cannot detect a republished version whose bytes changed under the same number,
  and does not replace package signing (UD-08). The notice says so out loud.
- Entering a workspace and opening an editor still touches author-written prose and
  starter files. Nothing executes, but an editor with plugins may; that is the user's
  editor and outside this boundary. Stated in SECURITY.md rather than implied.

## Status

Accepted and implemented. The gate lives in `app.Test`, consent is stored in the
`consents` table (migration `0002`), the CLI asks or accepts `--yes`, and the
interface shows the notice as an overlay that owns the keyboard until it is
answered.
