# ADR-004: Declarative challenge specification

**Status:** Proposed
**Date:** 2026-11-26

## Context

A challenge package arrives over the network from a contributor we have never met. Core must decide how to build and test it. There are only two ways to express "how": declare it, or execute it.

Executing contributor-provided build instructions is remote code execution by design. It is also the industry default — a `Makefile` or `package.json` script — which is exactly why it is dangerous. Pantheon's threat model cannot tolerate it, and the brief forbids it explicitly.

At the same time, the specification must be expressive enough to describe genuinely different toolchains. Go builds with `go test`; C has no standard test runner; Python may use `pytest` or `unittest`; Rust uses `cargo test`; JavaScript may use `node --test` or a bundler.

## Decision

The manifest is **fully declarative**. It states *what the challenge is and what it needs*; Core decides *how* to satisfy it.

```yaml
spec_version: "1.0"
id: build-your-own-grep
version: 1.0.0
title: Build your own grep
category: low-level
difficulty: intermediate
author: "..."
license: MIT
description: |
  ...
languages:
  go:
    starter: starter/go
    tests: tests/go
    # The runner decides the command. The manifest names a *convention*.
    test_framework: go-test
  c:
    starter: starter/c
    tests: tests/c
    test_framework: tap
```

Rules that give the decision teeth:

1. **No command strings anywhere in the manifest.** No `build:`, no `test_cmd:`, no `shell:`. Schema validation rejects them (additionalProperties: false).
2. **The manifest may reference only known, enumerated values** — `category`, `difficulty`, `test_framework`, and language identifiers are closed sets in the schema for spec `1.0`.
3. **Paths in the manifest are relative, contained, and validated.** Absolute paths, `..`, and symlinks are rejected before extraction produces anything usable.
4. **The runner is selected by language identifier**, not by the challenge. `languages.go` exists because the challenge offers Go; Core maps `go` → the Go runner.
5. **Unknown manifest keys with an unknown `spec_version` cause the challenge to be skipped**, not to fail the run.
6. **Each declared language must ship both a starter and a test tree.** A declaration without tests is invalid.

### What this deliberately cannot express

- Per-language pre-build hooks.
- Multi-stage builds with external services.
- Dynamic test generation at run time.
- Challenges that need network access during the student's program.

These are accepted losses for v1. If a real challenge needs one, that is a **spec 1.1** discussion with a new `test_framework` value — not an escape hatch into arbitrary execution.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **Shell commands in the manifest** | RCE by design. Every download becomes an install script. Non-negotiable rejection. |
| **`Makefile` / `package.json` per challenge** | Same problem with extra steps, plus toolchain assumptions that break on Windows. |
| **Ship a test runner binary per challenge** | Portable and safe in principle, but requires every author to build for every platform, and the binary itself then becomes the untrusted code. Moves the problem. |
| **Plugins (`.so`) loaded into Core** | Catastrophic: untrusted code inside the process. Never. |
| **A scripting language embedded in the manifest** | Introduces a language, an interpreter, and a whole class of injection bugs to avoid writing five runners. |

## Consequences

**Positive**

- The set of things Core can be asked to do is finite, enumerable, and reviewable.
- Zero code from the content repository ever enters Core's process.
- Content stays portable across platforms and Core versions.
- A malicious manifest can waste a user's bandwidth, not their filesystem.

**Negative**

- **Some challenges become impossible.** The accepted cost.
- **The `test_framework` enumeration is the real bottleneck.** Every new framework is a Core release. Mitigation: the enum starts small and grows deliberately; each value must be implementable by at least one runner.
- Authors must learn the schema instead of writing a familiar Makefile. Mitigated by excellent contributor docs and a `pantheon-challenges` CI validator that gives precise errors.
- Per-language duplication of the challenge story is a content cost — see risk R2.

## Reversibility

Low for the security properties (loosening them is a product decision with real consequences) and low for the content (published manifests are immutable). Adding *new enumerated values* is cheap; adding *arbitrary commands* would be a different product.
