# CLI reference

Every command below is implemented and tested. Behaviour that is not implemented
says so and exits with code **3** rather than pretending.

Exit codes: `0` success · `1` failure (including a failing test suite) ·
`3` not implemented in this build.

---

## `pantheon`

Opens the interface when stdout is a terminal. In a pipe it prints a summary:
catalog source, workspaces and storage paths, and history counts.

This is also the first run: it creates the data, config and cache directories and
the database.

```
pantheon
```

## `pantheon sync`

Fetches the configured catalog, validates it against the published schema, records
its metadata, and reports what changed. **Does not download packages** — a catalog
update is an index update.

If the source is unreachable and a catalog has been fetched before, the cached copy
is used and the command says so. Offline is a supported state, not a failure.

| Flag | Meaning |
| --- | --- |
| `--force` | Refetch unconditionally instead of revalidating |

## `pantheon explore`

Lists the challenges in the catalog. Reads the cache first, so it works offline.

| Flag | Meaning |
| --- | --- |
| `--category` | Filter by category (`algorithms`, `low-level`, …) |
| `--difficulty` | `beginner`, `intermediate`, `advanced`, `expert` |
| `--language` | `go`, `c`, `rust`, `python`, `javascript` |
| `--json` | Machine-readable output |

Challenges whose `spec_version` this build cannot interpret are hidden and counted
separately, never treated as an error.

## `pantheon start <challenge-id>`

Downloads the package if needed (https only, size and SHA-256 verified), copies the
starter into a new workspace, records it, and opens your editor.

**Never overwrites an existing workspace.** If one exists, it says so and exits `1`.

| Flag | Meaning |
| --- | --- |
| `--language <id>` | Select a language; default is the challenge's first |
| `--no-editor` | Create the workspace without launching the editor |

## `pantheon test`

Runs the pinned challenge's suite against your code, using your own toolchain.

The suite comes from the immutable package cache, never from your workspace, so
editing test files cannot weaken the result.

The workspace is found by walking up from the current directory, or you can point
at it explicitly.

| Flag | Meaning |
| --- | --- |
| `--workspace <dir>` | Run against that directory instead of the current one |
| `--json` | Emit the normalised result |

Exit code is `1` when the suite fails: a failing test is a normal outcome, not a
crash.

## `pantheon history`

Workspaces, their progress state, and recent sessions. Reads local storage only.

| Flag | Meaning |
| --- | --- |
| `--json` | Machine-readable output |
| `--limit` | Maximum sessions to list (default 20) |

Attempts are recorded even when they fail. A history that only remembers successes
is a leaderboard, not a record.

## `pantheon cache`

| Subcommand | Meaning |
| --- | --- |
| `cache list [--json]` | Installed package versions, their size, and whether a workspace depends on them |
| `cache clean [--dry-run]` | Remove versions no workspace is pinned to |

`cache clean` **never** removes a version any workspace depends on, including
workspaces you have not opened in months.

## `pantheon config`

Shows every value, the reason it has that value, the resolved directories, and the
storage state.

| Flag | Meaning |
| --- | --- |
| `--init` | Write a commented default `config.yaml`; refuses to overwrite |
| `--json` | Machine-readable report |

## `pantheon version`

Version, commit, build date, Go version, OS and architecture.

## `pantheon today`

**Not implemented.** Exits with code `3`. It needs a documented selection rule, and
inventing one quietly would be worse than leaving the gap visible.

---

## Configuration

`config.yaml` — see `pantheon config --init`.

| Key | Default | Purpose |
| --- | --- | --- |
| `theme` | `default` | `default`, `nord`, `catppuccin`, `gruvbox`, `mono`, `terminal` |
| `editor` | empty | Explicit command; empty falls back to `$VISUAL`, `$EDITOR`, then `nvim`/`vim`/`vi`/`nano` |
| `challenge.source` | official | Absolute path to a `catalog.json`, or an **https** URL |
| `cache.prune_after_days` | `0` | `0` disables pruning |
| `languages` | empty | Preference order when a challenge offers several |

Unknown keys are an error, not a silently ignored preference.

## Environment

| Variable | Effect |
| --- | --- |
| `PANTHEON_DATA_HOME` | Override the data directory |
| `PANTHEON_CONFIG_HOME` | Override the config directory |
| `PANTHEON_CACHE_HOME` | Override the cache directory |
| `NO_COLOR` | Disable colour |
| `CLICOLOR_FORCE` | Force colour in a pipe |
| `PANTHEON_ASCII` | Use ASCII markers instead of Unicode |
| `PANTHEON_NO_ANIMATION` | Disable the spinner and other motion |

Locations by platform: XDG on Linux, `~/Library/Application Support/pantheon` on
macOS, `%LOCALAPPDATA%\pantheon` on Windows ([ADR-010](adr/ADR-010-platform-native-data-directories.md)).

## Keyboard

| Key | Action |
| --- | --- |
| `e` | Explore challenges |
| `w` | Continue the last workspace |
| `H` | History |
| `j` / `k` | Move |
| `enter` | Open |
| `/` | Search (explore) |
| `f` / `tab` | Cycle filter field / value |
| `l` | Cycle language (challenge) |
| `s` | Create a workspace (challenge) |
| `t` | Run the tests |
| `d` | Show output detail (results) |
| `r` | Refresh the catalog |
| `?` | All shortcuts |
| `q` / `esc` | Back |
| `ctrl+c` | Quit |
