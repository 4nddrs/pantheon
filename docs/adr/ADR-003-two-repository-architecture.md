# ADR-003: Two-repository architecture

**Status:** Proposed
**Date:** 2026-11-26

## Context

Challenge content changes far more often than the application. A typo in an instruction, a clarified hint, a new challenge in an existing language — none of these should require a binary release, a version bump, or a user update.

Two additional constraints shape the decision:

- **A challenge author must not need Go.** Requiring contributors to compile the application in order to author content shrinks the contributor pool to Go developers, which is the opposite of an ecosystem play.
- **Users must not clone the content repository.** Pantheon is installed with a package manager or a binary download; requiring git and a clone is a non-starter for the target experience.

## Decision

Split the project into two independent repositories with **no compile-time relationship**:

```
pantheon                 pantheon-challenges
├── Go application       ├── challenge.yaml
├── runners              ├── README.md / hints.md
├── catalog client       ├── starter/
├── SQLite store         ├── tests/
└── release tooling      ├── catalog.json
                         ├── schemas/
                         └── scripts/
                    ▲
                    └── three artifacts cross the boundary:
                          catalog.json
                          challenge-<id>-<version>.tar.gz
                          JSON Schemas
```

Enforcement rules:

1. Neither repository references the other as a Go module, submodule, or dependency.
2. The content repository contains no Go source required by Core. Tooling scripts that *generate* `catalog.json` may be written in any language, including Go, but their output is data.
3. Pantheon Core validates content against schemas **it ships its own copy of**, and records which schema version it validated against. A drift between the two copies is a release-checklist item, not a runtime fetch.
4. The content repository's CI validates manifests and produces the catalog; it does not build or test Core.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **Monorepo** | Simplest operationally, but couples content releases to binary releases, forces every content change through the application's test suite, and gives contributors a 500 MB Go checkout to edit a Markdown file. |
| **Content embedded with `go:embed`** | Fast, offline-by-default, and tempting. But it freezes content at build time, making independent versioning impossible and turning every typo into an app release. Directly contradicts the brief. |
| **Git submodule** | Requires users to clone — explicitly forbidden. Also produces confusing failure modes for contributors. |
| **Separate repo + Go module dependency** | Would make content a library. Nonsense for data, and would let content changes break compilation of unrelated Core versions. |

## Consequences

**Positive**

- Content ships on its own cadence, and `pantheon sync` picks it up without touching the binary.
- A single Core release serves many content versions, and old Core builds keep working against new catalogs (filtered by `spec_version`).
- Non-Go contributors can work with only a text editor and the schema.

**Negative**

- Two CI pipelines, two release processes, two issue trackers.
- **Schema duplication** is a real maintenance hazard. Mitigation: the schema files are byte-identical copies, and Core's test suite includes a hash check against a pinned expected value that is bumped deliberately.
- Cross-repo changes (spec evolution) require coordinated work. Mitigated by treating the spec as a versioned contract with a documented support window.
- Discoverability: users who find one repository may not find the other. Mitigation: prominent cross-links in both READMEs.

## Reversibility

Medium. Merging two repositories back into one is mechanically easy but loses the independent release cadence, which is the entire point. Splitting a monorepo later would be substantially harder because of accumulated path assumptions.
