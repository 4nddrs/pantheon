# ADR-001: Go as the primary language

**Status:** Proposed
**Date:** 2026-11-26

## Context

Pantheon Core is a cross-platform terminal application that must:

- Ship a single, dependency-free binary to macOS, Linux, and Windows.
- Start fast enough that `pantheon` feels instantaneous.
- Drive a rich terminal UI with an established, maintained ecosystem.
- Read and write SQLite, download and verify archives, and spawn child processes.
- Be approachable for open-source contributors, since the challenge ecosystem depends on community participation.

The workload is I/O-bound: network fetches, filesystem copies, subprocess orchestration. There is no hot path where raw compute matters. Performance on this order of magnitude is not a differentiator; time-to-quality is.

## Decision

Use **Go** (minimum `1.24`; toolchain tested at `1.27`) for Pantheon Core, the challenge catalog tooling, and any future first-party services.

Additional constraints that follow from this decision:

1. **No cgo in Core.** Cross-compilation via GoReleaser must work without a per-target C toolchain. This forces a pure-Go SQLite driver (ADR-006).
2. **Standard library first.** A dependency must earn its place; see the dependency policy in `ARCHITECTURE.md`.
3. **The Challenge Specification stays language-neutral.** Go is an implementation detail of Core, not a property of the content contract.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **Rust** | Better at the extremes Pantheon does not need. Higher implementation cost per feature, slower iteration, and no Charmbracelet-equivalent TUI ecosystem. Choosing Rust here would spend engineering budget the brief explicitly allocates to UX and content quality. |
| **TypeScript / Node** | Distribution requires a runtime or a bundler chain, produces large binaries, and makes "a single 8 MB binary" impossible. Excellent TUI libraries exist (Ink), but the packaging cost is permanent. |
| **Python** | Distribution is the historical weak point; native extension builds for SQLite are fragile across platforms. |
| **Zig** | Promising, but the ecosystem maturity required for a release-grade product is not there yet. |

## Consequences

**Positive**

- `GOOS/GOARCH` cross-compilation with no cgo means release engineering is a single GoReleaser run.
- The Go standard library covers ~80% of Core's needs (`archive/tar`, `compress/gzip`, `crypto/sha256`, `net/http`, `os/exec`).
- Contributor onboarding is easy, which is a direct product requirement.

**Negative**

- GC pauses, though irrelevant at this scale, must not be confused with "performance is solved" — the real cost centre is process spawning, which is dominated by the child toolchain.
- Go error handling is verbose; Core mitigates this with a small number of domain error types rather than pervasive wrapping.
- Interactive TUI garbage churn should be measured at M7, not assumed absent.

## Reversibility

Low. Rewriting Core is a full restart. The specification, catalog, and on-disk formats are deliberately language-agnostic, so a future implementation would inherit the ecosystem even if the binary were rewritten.
