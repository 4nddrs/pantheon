# Pantheon

**Code for the love of it.**

Pantheon is a terminal-first playground for people who program because they enjoy
programming. It is not a productivity tool, not an interview platform, and not an
AI agent. It offers thoughtfully designed challenges, in a calm environment that
respects the terminal, editor, and toolchain you already use.

> **Status: Phase 05 — visual identity.** Running `pantheon` opens a full-screen
> interface: browse, inspect, choose a language, create a workspace, open your own
> editor, run the tests, and see the result without leaving the terminal.
> `pantheon today` names one challenge for the local date, from the cached catalog.

## Install

```bash
git clone https://github.com/4nddrs/pantheon && cd pantheon
make build          # ./bin/pantheon
make install        # or: go install ./cmd/pantheon
```

Requires Go 1.24+. No C toolchain: SQLite is the pure-Go driver.

Release snapshots for every supported platform are built with GoReleaser without
publishing anything — see [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) §10.

## Use

```bash
pantheon                               # the interface
pantheon today                         # one challenge for today, offline
pantheon sync                          # fetch and validate the catalog
pantheon explore                       # list what is available
pantheon start build-your-own-grep     # download, verify, create a workspace, open your editor
cd ~/.local/share/pantheon/workspaces/build-your-own-grep
pantheon test                          # run the suite with your own toolchain
pantheon history                       # what you started and finished
pantheon cache list                    # what is downloaded and what is in use
```

| Command | State |
| --- | --- |
| `pantheon` (interface), `today`, `sync`, `explore`, `start`, `test`, `history`, `cache`, `config`, `version` | working |

## The interface

Six screens, one frame, keyboard only.

| | |
| --- | --- |
| **home** | the mark, today's challenge, the workspace to resume |
| **explore** | categories, difficulty, languages, search |
| **challenge** | metadata, language selection, instructions, actions |
| **workspace** | the statement and the environment: files, editor, last run |
| **results** | passed / failed / skipped / build error / timeout, per-test detail |
| **history** | completed and in-progress, no gamification |

`e` explore · `t` today · `w` continue · `H` history · `j/k` move · `enter` open ·
`?` all shortcuts · `q` back · `ctrl+c` quit.

The interface is a full-screen terminal environment: the page is painted in the
theme's own colour, violet structure and pink interaction frame the content, and a
status bar names the mode, the section and the shortcuts that fit. Home shows the
workshop at a glance — the mark, the active challenge with its files and real
progress, other challenges to switch to, and a short session log. From 100 columns the list screens split into a list pane
and a detail pane — explore and history alike — and narrow terminals collapse to one
column. The tabs carry their number: `1`–`5` switch views. Every shortcut is
drawn as a keycap, every selection is a filled row, and every classification is a
pill — interaction is shown, not implied by a coloured letter. The wordmark is
box-drawing art with a lavender-to-pink gradient, with a half-block form for narrow
terminals and a plain ASCII alphabet when the terminal has no UTF-8; it draws itself
once, in about 400ms, unless `PANTHEON_NO_ANIMATION` is set. Colour degrades
from true colour to 256, to 16, to none, and Unicode to plain ASCII — and when colour
is off, the page is left to the terminal instead of being painted. See
[ADR-016](docs/adr/ADR-016-pantheon-nocturne.md).

Themes: **catppuccin** (default), **nocturne**, **frost**, **earth**, **mono**, and
**terminal** — which uses your terminal's own sixteen colours. Earlier names
(`default`, `nord`, `gruvbox`) still load as aliases. Set `theme` in the
configuration file.

Three capabilities degrade explicitly rather than silently:
`NO_COLOR` or a pipe removes colour, `PANTHEON_ASCII=1` (or a non-UTF-8 locale)
switches to ASCII markers, and `PANTHEON_NO_ANIMATION=1` removes motion. Your font
is never assumed and no Nerd Font glyph is used.

A gap with an honest message is a product decision, not an oversight. A
plausible-looking placeholder would be worse: you cannot tell it is fake until it
wastes your afternoon.

By default the catalog comes from the official source. To work offline or against
a local copy:

```yaml
# pantheon config --init, then edit
challenge:
  source: /absolute/path/to/a/catalog.json
```

After one successful `sync`, the catalog keeps working with no network.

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

## Execution and what it does not protect

Challenge code runs as you, on your machine, with your network. Pantheon bounds
it: a wall-clock timeout, a process-group kill that survives a child ignoring
`SIGTERM`, an output cap, a pinned working directory, and an environment built
from an allowlist so tokens and cloud credentials never reach the child.

**It is not a sandbox, and the docs never call it one.** A malicious challenge can
still read your files, reach the network, and delete your work.
[ADR-008](docs/adr/ADR-008-execution-security-model.md) enumerates exactly what is
not prevented.

Downloaded packages are only installed after their size and SHA-256 match the
catalog, extraction rejects absolute paths, `..`, symlinks, hardlinks, device
nodes and duplicate entries, and nothing becomes visible until the manifest
validates.

Before the first run of a challenge version, Pantheon names the challenge, its
author and what is about to happen, and refuses to build or run anything until you
accept. Consent is stored per content version, never shared across versions, and
`--yes` exists for the case where there is no terminal to ask on
([ADR-014](docs/adr/ADR-014-consent-before-execution.md)). It is informed consent,
not a sandbox.

## What v1 is not

- **Not a sandbox.** See above.
- **Not an editor.** Pantheon opens yours.
- **Not finished.** See the command table above.

## Documents

| Document | Purpose |
| --- | --- |
| [`docs/WORKFLOW.md`](docs/WORKFLOW.md) | What using it actually looks like, captured from a real terminal |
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

## License

MIT, in [`LICENSE`](LICENSE). The challenge content in `pantheon-challenges` is MIT
as well, matching what every challenge manifest already declares. Both decisions are
recorded in [ADR-015](docs/adr/ADR-015-repository-identity.md).
