# Contributing to Pantheon Core

This repository is the application. Challenge content lives in
**[pantheon-challenges](../pantheon-challenges)** and never requires a change here.

---

## 1. Before you write code

Read, in this order:

1. [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) §3–4 — the package layout and the
   dependency rules.
2. [`docs/adr/`](docs/adr/) — decisions that are expensive to reverse. If your change
   contradicts one, say so explicitly and propose a superseding ADR.
3. [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) — build, test, isolated installs.

Then run:

```bash
make check     # fmt-check + vet + test
```

If `make check` does not pass before your change, fix that first or say why it
was already broken.

---

## 2. The rules that are not negotiable

| Rule | Why |
| --- | --- |
| **Never write to an existing workspace.** | The product's core promise is that your code is yours. Content updates must have no code path that touches it (ADR-006). |
| **The manifest is declarative.** No field may carry a command. | Executing contributor-supplied commands is remote code execution by design (ADR-004). |
| **One execution seam.** No `os/exec` outside `internal/runner/exec`. | Isolation and limits must be implementable once, not five times (ADR-007). |
| **Do not claim a sandbox.** | Timeouts and output caps are not isolation. Say what is true (ADR-008). |
| **Never fabricate functionality.** | A command without an implementation returns exit code 3 and names the gap. A believable placeholder is worse than an honest one. |
| **No silent fallbacks.** | Unknown configuration keys, unexpected package entries, and unsupported spec versions are errors with explanations, not guesses. |

---

## 3. Adding a command

1. New file in `internal/cli/`, one verb per file.
2. Use `ctx.NewApp()` for runtime services and always `defer runtime.Close()`.
3. If the component does not exist yet, return `notImplemented("verb", "what is missing")` — do not stub the output.
4. Plain, pipe-safe text. No colour literals: ask `runtime.Theme`.
5. Add a test in `internal/cli/cli_test.go` covering the exit code and the output
   contract, not the exact formatting.
6. Update the command table in `README.md`.

Exit codes are part of the contract: `0` success, `1` failure, `3` not implemented.

---

## 4. Touching the challenge specification

Core ships its own copy of the published schemas under `assets/schemas/`, and
`assets/assets_test.go` pins their digests.

Changing a schema is a two-repository change:

1. Change it in `pantheon-challenges` (with the rationale, per its `SPEC.md` §10).
2. Copy it here, update the pinned digest, and bump the supported spec version in
   `internal/challenge/model.go` if the shape changed.
3. Never loosen validation to accommodate a challenge you happen to have. The
   specification drives the implementation, not the reverse.

---

## 5. Testing expectations

- **Isolation.** Any test that touches storage sets `PANTHEON_DATA_HOME`,
  `PANTHEON_CONFIG_HOME` and `PANTHEON_CACHE_HOME` to a temporary directory. A test
  that reads a developer's real configuration is a bug.
- **Behaviour, not prose.** Assert exit codes, persisted rows, and structured
  output. Do not assert on the exact wording of a sentence you may want to
  improve.
- **Failure paths.** Every rejection rule needs a test that proves the rejection.
  A validator without an "invalid input is refused" test is untested.
- **No network, no clock, no real user.** Inject `Now`, `Getenv`, and `LookPath`
  rather than reaching for the globals.

---

## 6. Commits

Conventional Commits, one coherent unit each:

```
feat(cli): add explore filtering by difficulty
fix(store): store timestamps with a fixed-width fraction

RFC3339Nano trims trailing zeros, so ORDER BY disagreed with chronology.
```

- Tests and documentation belong in the same commit as the behaviour.
- No AI attribution, no co-author trailers.
- Keep the body for the *why*. The diff already explains the *what*.

---

## 7. Pull requests

A reviewable pull request:

- does one thing,
- states which ADR or spec section it implements or contradicts,
- lists what it does **not** do,
- includes the output of `make check`.

Changes that violate §2 are rejected regardless of test coverage.

---

## 8. Reporting a design problem

Open an issue with the failing assumption, not the patch. A patch that works
while contradicting ADR-006 is a bug with good tests.

If you believe an ADR is wrong, propose a superseding one. ADRs are never edited
to change their decision; they are superseded, with the reason recorded.
