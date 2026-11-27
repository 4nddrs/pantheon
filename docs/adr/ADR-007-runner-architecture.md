# ADR-007: Runner architecture

**Status:** Proposed — interface revised by [ADR-011](ADR-011-challenge-execution-model.md)
**Date:** 2026-11-26

## Context

Pantheon must build and test user code in five languages with genuinely different models:

| Language | Build | Test invocation | Output shape |
| --- | --- | --- | --- |
| Go | implicit | `go test` | structured (`-json`) |
| C | `cc` + linking | no standard runner | author-defined; conventionally TAP or exit code |
| Rust | `cargo build` | `cargo test` | prose, partially structured |
| Python | none | `pytest` / `unittest` | prose / JUnit XML |
| JavaScript | none (or bundler) | `node --test` | TAP |

There is no shared abstraction to inherit. A design that assumes uniformity will break on C first and Rust second.

Two forces pull in opposite directions:

- **Uniformity** makes the CLI, the result rendering, and progress tracking simple.
- **Per-language fidelity** is required to give accurate errors — the thing users actually need when their code fails.

## Decision

### 1. A narrow interface, a wide result model

```go
type Runner interface {
    Language() string                       // "go", "c", ...
    Probe(ctx context.Context) Toolchain     // present? version? hint if absent
    Prepare(ctx context.Context, in Input) (Plan, error)
    Run(ctx context.Context, plan Plan, ex exec.Executor) (Result, error)
}
```

Runners **never** touch `os/exec`. They receive an `exec.Executor` — the only implementation of which lives in `internal/runner/exec`. They construct a `Plan` (argv, argv-args, working dir, env additions) and hand it over.

`Probe` is mandatory and separate from `Run` so that "you need `cargo`, here is the install command" is a first-class, fast, side-effect-free answer — not a confusing build failure twenty seconds in.

### 2. Registry, keyed by language identifier

```go
var registry = map[string]Runner{...}
```

The manifest declares `languages: [go, c]`. Core looks up `go`. A manifest naming an unsupported language is rejected at validation, before download. Adding a language is a new implementation plus one registry line — no spec change, no `switch` in the CLI.

### 3. Tests come from the cache, code comes from the workspace

For every run the runner receives:

- `WorkspaceDir` — user code, the only writable location.
- `TestsDir` — the cached, immutable test tree for the pinned version.

A runner that must colocate tests (common in C) copies `TestsDir` into a temporary build directory alongside a copy of the workspace, never the reverse. **The cached test tree is never modified.**

### 4. All execution through one seam

```go
package exec

type Spec struct {
    Argv    []string
    Dir     string
    Env     []string          // allowlist-built, not inherited
    Timeout time.Duration
    MaxBytes int64            // combined stdout+stderr cap
    Isolation Isolation       // none (v1) | future backends
}
```

The seam owns: context deadline, process group kill on timeout, output capping, environment construction, and (future) isolation. Every one of those concerns is written once.

### 5. No runner may assume the others' conventions

Specifically forbidden in runner implementations:

- Shell interpretation (`sh -c`) of any string.
- Assuming a test binary exists at a fixed path.
- Inheriting the parent environment wholesale.
- Writing outside the workspace or a temp build dir.
- Network assumptions.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **One generic "run this command" runner** | Requires commands in the manifest → RCE (see ADR-004). |
| **Per-language binaries/subprocess plugins** | Duplicates the seam, multiplies the security surface, and reintroduces arbitrary execution. |
| **A single go.mod-like universal build tool** | Inventing a build system is a decade of work and would exclude C and Rust idioms. |
| **Docker-based runners for isolation** | Best isolation story, worst UX: requires Docker, breaks offline, slow on macOS, hostile to the target audience. Rejected for v1, viable as a future `Isolation` backend. |
| **WASM sandbox for all languages** | Cannot run a real shell, does not expose syscalls, and fails the flagship challenge. |

## Consequences

**Positive**

- Adding a language is genuinely local work.
- The security boundary is one package, tested in isolation (timeouts, caps, env).
- `Probe` turns the most common failure mode — missing toolchain — into useful guidance.
- Runners are unit-testable with a fake `Executor`; no real compilation needed for most tests.

**Negative**

- **C and Rust will consume disproportionate effort**: no standard test protocol, slow compiles, and platform-specific linking. Budget accordingly.
- **Interface pressure**: five implementations will reveal the interface is slightly wrong. Mitigated by building the Go runner first and the C runner second — the two extremes — before the others.
- The `Plan` type risks becoming a leaky abstraction if runners need mid-run interaction. Accepted; anything needing interactivity is out of scope for v1.

## Reversibility

Medium. The interface may need one breaking revision after the second implementation, which is expected and cheap if done before the ecosystem depends on it. The `Executor` seam, by contrast, is designed to be permanent.
