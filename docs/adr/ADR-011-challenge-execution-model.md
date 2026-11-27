# ADR-011: Challenge execution model

**Status:** Accepted
**Date:** 2026-11-27
**Revises:** ADR-007 (the `Prepare`/`Run(plan)` split it proposed was insufficient)

## Context

Two facts arrived at the same time.

**The content direction is small, self-contained programs.** The stated goal for the initial collection is logic problems and small builds — "a calculator, but full scripts". That shape is best judged by running the user's program and comparing what it prints, not by inspecting a test suite written in the challenge's language.

**The existing challenges use a test suite.** `build-your-own-grep`, `implement-a-hashmap` and `build-your-own-shell` ship `*_test.go` files that are merged into the user's module and run with `go test`. That model works, gives per-test detail, and is already published.

ADR-007 also proposed a `Prepare → Run(plan)` split where a plan was one process invocation. That is wrong for both models: suite mode needs a copy-then-compile-then-run sequence, and script mode needs one build followed by N runs. Forcing either into a single argv means the runner lies about what it does.

## Decision

### Two models, chosen by the content of the test tree

| | Suite mode | Script mode |
| --- | --- | --- |
| Trigger | the tests directory contains source files (`*_test.go`, `*.c`) | the tests directory contains `cases.json` |
| Author writes | a test program | input/expected-output cases |
| Core does | builds and runs the suite; parses its output for detail | builds the user's program once, runs it per case |
| Detail | native (Go JSON, TAP) | one outcome per case, always |
| Verdict | suite exit code | every case matched |

Detection is by presence, and both at once is an error: an ambiguous package would produce a verdict nobody can explain.

**Why not a manifest field.** Adding `mode:` to `challenge.yaml` means a `spec_version` bump to 1.1, because `additionalProperties: false` makes an older Core reject the new field rather than ignore it. That is a two-repository release for something the content already expresses: a suite is files, a case list is `cases.json`. When a manifest field genuinely earns its place, it gets its bump. This did not.

### The Runner interface is one method that matters

```go
type Runner interface {
    ID() string
    Probe(ctx context.Context, ex *exec.Executor) Toolchain
    Run(ctx context.Context, ex *exec.Executor, in Input) (Result, error)
}
```

`Run` owns its whole sequence, including temporary directories and cleanup. `Probe` stays separate because "you need `cargo`" must be answerable before the user invests time.

### Case comparison is forgiving about whitespace, strict about everything else

`ExpectedStdout` is compared after normalising line endings, trailing spaces, and a single trailing newline. Exit code is compared exactly. Failing a correct program because it printed `HELLO` without the final `\n` teaches the wrong lesson; failing it because it printed the wrong text is the lesson.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **Suite mode only** | Works today, but keeps the authoring cost multiplied by language (a suite per language) and does not match the stated content direction. |
| **Script mode only** | Would invalidate three published challenges, or force them to be rewritten as case lists that teach less. |
| **A `mode:` manifest field** | Correct long-term, but requires a specification bump and a content-wide migration for a distinction the test tree already makes. |
| **Keeping `Prepare → Run(plan)`** | One argv cannot express build-then-N-runs. The interface would be a lie that each runner works around. |
| **Per-case test binaries** | Rebuilds per case or needs a harness per language; absurd for a challenge with twelve cases. |

## Consequences

**Positive**

- One runner serves both content styles, and adding a language does not require designing two of them.
- Script mode is language-neutral: the same `cases.json` works for Go, C, and every future runner, which directly reduces the cost that risk R2 describes.
- The published specification is untouched; no content migration, no Core version gate.

**Negative**

- **Two code paths per runner.** Contained inside each implementation, but every new runner must handle both.
- **Detection by convention is implicit.** Documented here, in `CONTRIBUTING.md`, and in each runner's package doc; an ambiguous package fails loudly rather than guessing.
- Suite-mode C challenges are library-shaped: the author's file provides `main`, so the starter must not. Stated in `CONTRIBUTING.md`.

## Reversibility

High for adding a third model; medium for removing one, since published challenges depend on both. A future specification can make the mode explicit without invalidating anything, because detection can prefer an explicit field when present.
