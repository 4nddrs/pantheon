# Pantheon

**Code for the love of it.**

Pantheon is a terminal-first playground for people who program because they enjoy
programming. It is not a productivity tool, not an interview platform, and not an
AI agent. It offers thoughtfully designed challenges, in a calm environment that
respects the terminal, editor, and toolchain you already use.

> **Status: Phase 03 — Core foundation.** The CLI, configuration, storage, and
> challenge specification support are real. Challenge execution, workspace
> creation, catalog synchronisation, and the interactive browser are not
> implemented yet; those commands say so and exit with code 3.

## Install

```bash
git clone https://github.com/4nddrs/pantheon && cd pantheon
make build          # ./bin/pantheon
make install        # or: go install ./cmd/pantheon
```

Requires Go 1.24+. No C toolchain: SQLite is the pure-Go driver.

## Use

```bash
pantheon              # first run: creates directories and storage, shows status
pantheon version      # build information
pantheon config       # every setting, where it came from, and resolved paths
pantheon explore      # list challenges from the configured catalog
pantheon history      # workspaces, progress, recent sessions
pantheon help         # every command
```

To list challenges, point Pantheon at a catalog:

```yaml
# pantheon config --init, then edit
challenge:
  source: /absolute/path/to/pantheon-challenges/catalog.json
```

| Command | State |
| --- | --- |
| `version`, `config`, `explore`, `history`, `help` | working |
| `start`, `test`, `today`, `sync` | named gap, exit code 3 |

A gap with an honest message is the product decision, not an oversight. A
plausible-looking placeholder would be worse: you cannot tell it is fake until it
wastes your afternoon.

## Configuration

`pantheon config --init` writes a commented default file. Every key is optional.

| Key | Default | Purpose |
| --- | --- | --- |
| `theme` | `default` | `default`, `nord`, `catppuccin`, `gruvbox`, `mono` |
| `editor` | empty | explicit command; empty resolves `$VISUAL`, `$EDITOR`, then `nvim`/`vim`/`vi`/`nano` |
| `challenge.source` | empty | absolute path to a `catalog.json`, or an http(s) URL (remote not implemented) |
| `cache.prune_after_days` | `0` | `0` disables pruning |
| `languages` | empty | preference order when a challenge offers several |

Locations follow the platform: XDG on Linux, `Application Support` on macOS,
`LOCALAPPDATA` on Windows. `PANTHEON_DATA_HOME`, `PANTHEON_CONFIG_HOME` and
`PANTHEON_CACHE_HOME` override them — see [ADR-010](docs/adr/ADR-010-platform-native-data-directories.md).

## Your code is yours

Pantheon copies a starter into a workspace and then never writes there again. A
content update cannot overwrite your work, because there is no code path that
writes to an existing workspace. See [ADR-006](docs/adr/ADR-006-local-workspace-and-storage-model.md).

## What v1 is not

- **Not a sandbox.** Challenge code runs with your privileges on your machine.
  Timeouts, output caps, and an environment allowlist reduce the blast radius;
  they do not isolate. [ADR-008](docs/adr/ADR-008-execution-security-model.md)
  enumerates what is not prevented, deliberately.
- **Not an editor.** Pantheon opens yours.
- **Not finished.** See the command table above.

## Documents

| Document | Purpose |
| --- | --- |
| [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) | System design, package layout, dependency rules, data flow |
| [`docs/ROADMAP.md`](docs/ROADMAP.md) | Milestones and acceptance criteria |
| [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) | Building, testing, isolated installations |
| [`docs/RISKS.md`](docs/RISKS.md) | Technical risk assessment |
| [`docs/OPEN-DECISIONS.md`](docs/OPEN-DECISIONS.md) | Unresolved decisions |
| [`docs/adr/`](docs/adr/) | Architecture Decision Records |
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | Working on Core |

Challenge content lives in a separate repository, **[pantheon-challenges](../pantheon-challenges)**.
It has no compile-time relationship with this one, and the two version
independently.
