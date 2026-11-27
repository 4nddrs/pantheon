# Architecture Decision Records

Records of decisions that are expensive to change later. Format: Context → Decision → Alternatives → Consequences → Status.

Status values: `Proposed` (awaiting approval), `Accepted`, `Superseded by ADR-NNN`, `Deprecated`.

An ADR is never edited to change its decision. A changed mind gets a new ADR that supersedes the old one.

| ADR | Title | Status |
| --- | --- | --- |
| [001](ADR-001-go-as-primary-language.md) | Go as the primary language | Proposed |
| [002](ADR-002-bubble-tea-tui-framework.md) | Bubble Tea as the TUI framework | Proposed |
| [003](ADR-003-two-repository-architecture.md) | Two-repository architecture | Proposed |
| [004](ADR-004-declarative-challenge-specification.md) | Declarative challenge specification | Proposed |
| [005](ADR-005-catalog-and-package-distribution.md) | Catalog and package distribution | Proposed |
| [006](ADR-006-local-workspace-and-storage-model.md) | Local workspace and storage model | Proposed |
| [007](ADR-007-runner-architecture.md) | Runner architecture | Proposed |
| [008](ADR-008-execution-security-model.md) | Initial execution security model | Proposed |
| [009](ADR-009-runner-result-contract.md) | Runner result contract | Proposed |
| [010](ADR-010-platform-native-data-directories.md) | Platform-native data directories | Accepted — supersedes ADR-006 §6 (macOS) |
| [011](ADR-011-challenge-execution-model.md) | Challenge execution model | Accepted — revises ADR-007 |
| [012](ADR-012-terminal-interface-and-visual-system.md) | Terminal interface and visual system | Accepted |
| [013](ADR-013-daily-challenge-selection.md) | Daily challenge selection | Accepted — supersedes the `today` sketch in ROADMAP |
| [014](ADR-014-consent-before-execution.md) | Consent before executing challenge code | Accepted |
| [015](ADR-015-repository-identity.md) | Repository identity: module path and license | Accepted — resolves UD-01 and UD-07 |
| [016](ADR-016-pantheon-nocturne.md) | Pantheon Nocturne: visual identity and application shell | Accepted — supersedes ADR-012 §"no boxes" |

ADR-009 is an addition to the requested set: it resolves an ambiguity in the Master Brief, which requires runners to "collect output and report results" without defining what a result *is*. Without it, each runner invents its own shape and `pantheon test` output becomes inconsistent across languages.

## Not recorded as ADRs

Trivial or reversible choices (directory naming, flag spelling, log formatting) are decided inline in code review. An ADR is for decisions that would cost a release cycle or more to reverse.
