# ADR-010: Platform-native data directories

**Status:** Accepted — supersedes the macOS clause of [ADR-006](ADR-006-local-workspace-and-storage-model.md) §6
**Date:** 2026-11-27

## Context

ADR-006 chose XDG-style locations (`~/.local/share/pantheon`) on macOS, on the argument that Pantheon's audience is terminal-first developers who expect `ls`-able dotfile-shaped paths.

Phase 03 directed the opposite: XDG on Linux, the platform-native convention on macOS and Windows. That is the conventional choice (Application Support / `LOCALAPPDATA`), and it is what a macOS user's backups, disk-usage tools, and `mdfind` expect.

The decision is cheap now — there is no released build and therefore no installed base — and expensive later, because moving a data directory means writing a migration that every existing user must run without losing workspaces.

## Decision

Resolve three base directories per operating system:

| OS | Data | Config | Cache |
| --- | --- | --- | --- |
| Linux / BSD | `$XDG_DATA_HOME` → `~/.local/share` | `$XDG_CONFIG_HOME` → `~/.config` | `$XDG_CACHE_HOME` → `~/.cache` |
| macOS | `~/Library/Application Support/pantheon` | `~/Library/Application Support/pantheon` | `~/Library/Caches/pantheon` |
| Windows | `%LOCALAPPDATA%\pantheon` | `%APPDATA%\pantheon` | `%LOCALAPPDATA%\pantheon\cache` |

Each is appended with `pantheon`, except where the platform already isolates it.

Two escape hatches, both documented in `docs/DEVELOPMENT.md`:

- `PANTHEON_DATA_HOME`, `PANTHEON_CONFIG_HOME`, `PANTHEON_CACHE_HOME` override each root independently. This is how the test suite achieves isolation, and how a developer keeps a disposable installation.
- A relative XDG value is **ignored**, not resolved against the working directory. The XDG specification requires an absolute path, and silently resolving it would scatter data wherever the user happened to be.

On macOS, config and data share one directory: `config.yaml` sits beside `pantheon.db`. Keeping them separate would produce two `pantheon` folders in `Application Support`, which is worse than merging two files.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **XDG everywhere** (ADR-006's original choice) | Consistent across platforms, and pleasant for dotfile management. Rejected because it ignores the platform convention the user's own tooling expects, and because this is the last moment it is free to change. |
| **`$HOME/.pantheon`** | Simplest of all, but mixes disposable cache with precious user code in one directory, making `rm -rf` hygiene dangerous (ADR-006's original objection, still valid). |
| **Platform dirs with no override** | Leaves tests and CI with no isolated installation short of setting `$HOME`, which is worse. |
| **Config in `~/Library/Preferences`** | macOS reserves it for property lists; a YAML config does not belong there. |

## Consequences

**Positive**

- Behaves like every other macOS and Windows tool: backups, Spotlight-independent discovery, and uninstall procedures work as users expect.
- Linux users keep XDG, including `XDG_*` overrides.
- Isolated installations become a one-line environment change, which is what made the Phase 03 test suite straightforward.

**Negative**

- Documentation must show per-platform paths, and screenshots or examples that hardcode a path are now wrong on two platforms.
- A macOS developer who expected `~/.config/pantheon` will not find it. Mitigated by `pantheon config`, which prints every resolved path with its source.
- ADR-006 §6 is now partly obsolete. It is left in place rather than edited, because an ADR records what was decided at the time; this ADR records what changed.

## Reversibility

Low once released: moving data directories requires a migration every user must run. This is precisely why the change was made before the first release rather than after.
