# Pantheon

**Code for the love of it.**

Pantheon is a terminal-first playground for people who program because they enjoy programming. It is not a productivity tool, not an interview platform, and not an AI agent. It offers thoughtfully designed programming challenges, in a calm environment that respects the terminal, editor, and toolchain you already use.

> Status: **Phase 01 — architecture and planning.**
> No application code exists yet. This repository currently contains only design documents.

## Documents

| Document | Purpose |
| --- | --- |
| [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) | System design, package layout, dependency rules, data flow |
| [`docs/ROADMAP.md`](docs/ROADMAP.md) | Milestones, scope, acceptance criteria |
| [`docs/RISKS.md`](docs/RISKS.md) | Initial technical risk assessment |
| [`docs/OPEN-DECISIONS.md`](docs/OPEN-DECISIONS.md) | Unresolved architectural decisions |
| [`docs/adr/`](docs/adr/) | Architecture Decision Records |

## The sibling repository

Challenge content lives in a separate repository, **[pantheon-challenges](../pantheon-challenges)**. The two repositories have no compile-time dependency and version independently. Pantheon Core never requires a user to clone the challenges repository.

## Principles in one paragraph

Prefer clarity over cleverness. Keep the core independent of content, and content independent of the core. Never overwrite a user's code. Never silently change a published challenge. Execute untrusted code through a single, auditable seam — and never call it a sandbox unless it is one.
