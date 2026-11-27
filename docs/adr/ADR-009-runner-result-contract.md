# ADR-009: Runner result contract

**Status:** Proposed
**Date:** 2026-11-26

## Context

The Master Brief requires runners to "collect output and report results", and the UX requires `pantheon test` and `pantheon submit` to display something meaningful and record progress.

It does not define what a *result* is. Left undecided, five runners will produce five shapes: Go parses `-json`, Rust parses prose, C has nothing, Python may emit JUnit XML, JavaScript emits TAP. The CLI would then either grow five rendering paths or flatten everything to a useless "PASS/FAIL".

This decision is recorded separately because it is a **cross-repository contract**: the `test_framework` value in a manifest determines what a challenge author must make their test suite emit, and therefore what Core must be able to parse.

## Decision

### 1. Two-level result: mandatory verdict, optional detail

```go
type Result struct {
    Verdict   Verdict          // pass | fail | error | timeout | toolchain_missing
    Tests     []TestOutcome    // may be empty
    DetailAvailable bool       // true when Tests is complete for the suite
    Duration  time.Duration
    Stdout    string           // capped
    Stderr    string           // capped
    ExitCode  int
}

type TestOutcome struct {
    Name     string
    Status   Status            // pass | fail | skip
    Message  string            // failure reason, may be empty
    Duration time.Duration
}
```

**The suite-level verdict is mandatory and uniform for every language.** Every runner can determine it from the process exit code. This is the floor, and it is always available.

**Per-test granularity is optional but must be declared.** A runner reports `DetailAvailable: true` only when it parsed the entire suite. Partial parsing is not reported as detail — a half-parsed suite that hides three failures is worse than no detail.

### 2. The author-facing contract is minimal

A challenge author's obligation is exactly one thing:

> **The test command must exit non-zero when any test fails, and zero when all pass.**

That is true of `go test`, `cargo test`, `pytest`, `node --test`, and any halfway sane C harness. No exotic output format is required to publish a challenge.

Detail is an *enhancement*, keyed off `test_framework`:

| `test_framework` | Language | Verdict source | Detail source |
| --- | --- | --- | --- |
| `go-test` | Go | exit code | `go test -json` |
| `tap` | C, JS | exit code | TAP stream on stdout |
| `cargo-test` | Rust | exit code | `cargo test -- -Z unstable-options --format json` when available, else none |
| `pytest` | Python | exit code | JUnit XML via `--junit-xml` to a temp path |
| `unittest` | Python | exit code | none (prose only) |

A runner declares which frameworks it can serve. A manifest declaring a framework the selected runner cannot serve is **rejected at validation**, not at run time.

### 3. Rendering rules

- Default output is human-readable and pipe-safe: one line per test when detail exists, a verdict line always.
- `--json` emits the exact `Result` struct — the stable machine format, and the basis for any future web companion.
- **Detail absence is never displayed as success.** If `DetailAvailable` is false, the CLI says "suite passed (12s)" — it never fabricates a list of test names.
- Timeout and toolchain-missing are **distinct verdicts**, not generic errors, because each has a different remedy.

### 4. Recording

`attempts` stores: verdict, duration, exit code, counts when detail exists (`NULL` otherwise), and a log path. **`NULL` counts must be rendered as "unknown", never as zero** — otherwise `history` silently lies about which challenges were fully verified.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **Require TAP from every language** | Purist and uniform, but forces C, Go, and Rust authors through adapters, and TAP from `go test` requires a wrapper. Raises the authoring bar to protect against a display concern. |
| **Require JUnit XML from every language** | Same objection, plus XML parsing in Core for a terminal product. |
| **Verdict only, no detail** | Simplest, and honest, but produces a worse experience than `go test` alone. Users would bypass `pantheon test` and lose progress tracking. |
| **Best-effort partial parsing** | Actively harmful: a partially parsed suite under-reports failures and reports a false green. |
| **Let each runner define its own `Result`** | Guarantees five rendering paths and an unstable `--json` contract. |
| **Parse human prose universally** | Brittle across versions and locales. Contributes to the "works until someone upgrades" class of bug. |

## Consequences

**Positive**

- The authoring bar is one sentence long, so content is not gated on output formats.
- Uniform verdict makes progress tracking, `submit`, and any future statistics trivial.
- Honest degradation: a C challenge without a TAP harness still works, and the UI says less rather than lying.
- `--json` becomes the stable integration surface without further design.

**Negative**

- **Users get less detail in C than in Go**, which is a real experience asymmetry. Mitigation: ship a tiny reference TAP harness in the C starter so authors copy a working pattern.
- Two code paths (detail / no detail) in the renderer. Contained in one package.
- `test_framework` enumerations couple Core releases to authoring options — the same cost as ADR-004's closed sets.

## Reversibility

Medium. `Result` is the contract; adding fields is easy, changing the verdict set is not (stored in `attempts.status`). `DetailAvailable` is the key design decision and would be very expensive to add retroactively, which is why it is in v1.
