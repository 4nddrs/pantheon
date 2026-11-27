# ADR-006: Local workspace and storage model

**Status:** Proposed — §6 (macOS path choice) superseded by [ADR-010](ADR-010-platform-native-data-directories.md)
**Date:** 2026-11-26

## Context

Pantheon keeps three categories of data on a user's machine, with very different ownership and lifetime semantics:

| Category | Owner | Mutability | Can be deleted? |
| --- | --- | --- | --- |
| Downloaded content | Pantheon | Immutable | Yes, re-downloadable |
| The user's code | The user | Arbitrary | **Never, by Pantheon** |
| Progress records | Pantheon | Append-mostly | Rebuildable, but precious |

The design must guarantee that a content update cannot destroy the second category, and that a lost database does not destroy the first.

## Decision

### 1. Separate roots, separate ownership

```
$XDG_DATA_HOME/pantheon/            # Pantheon-owned state
├── catalog/catalog.json
├── cache/challenges/<id>/<version>/ # immutable, GC-able
├── workspaces/<id>/                 # USER-OWNED
└── pantheon.db
```

The dividing line is a single rule: **Core only ever writes into `workspaces/<id>/` at creation time.** After creation, that directory belongs to the user. There is no in-place update path — not for content, not for version upgrades, not for repairs.

### 2. SQLite for structured state; filesystem for everything else

SQLite holds what you would want to *query*: workspaces, attempts, cached versions, denormalized challenge metadata for offline display, and schema migrations.

The filesystem holds what a human or a compiler needs to open: source trees, manifests, instructions.

`store` never stores user source code, and never stores file contents that also exist on disk. The database references paths.

**Driver: `modernc.org/sqlite` (pure Go).** `mattn/go-sqlite3` requires cgo, which would break GoReleaser cross-compilation (ADR-001) or force a matrix of C toolchains into CI. The pure-Go driver is slower on write-heavy workloads; Pantheon writes a handful of rows per test run, so the tradeoff is not close.

### 3. Workspaces are self-describing

Each workspace carries `.pantheon-state.json`:

```json
{
  "schema": 1,
  "challenge_id": "build-your-own-grep",
  "challenge_version": "1.0.0",
  "language": "go",
  "created_at": "2026-11-26T21:14:00Z",
  "last_opened_at": "2026-11-27T09:02:11Z"
}
```

This duplicates a database row on purpose. It means a workspace restored from a backup, copied to another machine, or orphaned by a database reset still knows what it is. Divergence between JSON and database is reported to the user as a conflict; Core does not silently pick a winner.

### 4. Workspace identity and version pinning

- A workspace is keyed by **challenge id** (one workspace per challenge in v1, not per version).
- It is **pinned to a challenge version**. Tests always run against the pinned version, from the cache.
- A newer challenge version never mutates an existing workspace. `pantheon` may offer an explicit, clearly-labelled action that creates `workspaces/<id>@<new-version>/` or a fresh copy with a diff summary. The user decides; Core never merges.
- If the pinned version is absent from the cache and unavailable upstream, testing fails with a precise message. The user's files remain untouched.

### 5. Migrations from day one

`schema_migrations(version, applied_at)` exists in the first commit. It costs nothing now and prevents the classic "first schema change breaks every existing user" incident. Migrations run on open, are transactional, and refuse to run against a newer database than the binary understands.

### 6. XDG with platform overrides

Resolution order per `paths`:

| Platform | Data | Config | Cache |
| --- | --- | --- | --- |
| Linux/BSD | `$XDG_DATA_HOME` → `~/.local/share` | `$XDG_CONFIG_HOME` → `~/.config` | `$XDG_CACHE_HOME` → `~/.cache` |
| macOS | `~/.local/share` (explicit), not `~/Library` | `~/.config` | `~/.cache` |
| Windows | `%LOCALAPPDATA%\pantheon` | `%APPDATA%\pantheon` | `%LOCALAPPDATA%\pantheon\cache` |

macOS deliberately uses the XDG-style paths rather than `~/Library/Application Support`: Pantheon's audience is developers who expect dotfile-shaped, `ls`-able locations, and the brief's audience values the visible, conventional filesystem layout.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **JSON files instead of SQLite** | Adequate for v0, painful for `history`, fragile under concurrent invocations, and invites ad-hoc schemas per feature. |
| **`mattn/go-sqlite3`** | cgo. Breaks clean cross-compilation, which is a stated release requirement. |
| **bbolt / Badger** | Good embedded stores, but no ad-hoc SQL. Statistics over `attempts` is an obvious near-term need and would become application code. |
| **Everything in the database (including source as blobs)** | Makes the user's code un-openable and un-diffable. Absurd for a product about editing files in your own editor. |
| **A single flat `~/.pantheon/` directory** | Simpler, but mixes disposable cache with precious user code, making `rm -rf` hygiene dangerous. |
| **`~/Library/Application Support` on macOS** | Conventional for GUI apps, hostile for a terminal-first developer tool. |

## Consequences

**Positive**

- A content sync can never destroy user code — it does not have a code path that writes there.
- Losing the database loses progress, not projects.
- Self-describing workspaces survive backup/restore and manual copying.
- Pure-Go SQLite keeps release engineering to `goreleaser release`.

**Negative**

- **Two sources of truth** for workspace metadata. Accepted deliberately; the alternative (filesystem-only or DB-only) loses more.
- **GC policy is deferred**: nothing in v1 deletes old cached versions. Disk usage grows with content churn. A `pantheon cache prune` is an M-later concern with a "keep versions referenced by workspaces" rule.
- **Pure-Go SQLite writes are slower.** Irrelevant at this volume; revisited only if it ever shows up in a profile.
- Moved data directories require a re-scan; not supported in v1.

## Reversibility

Low for the on-disk contract — once users have data there, the layout is permanent. The database *driver* is replaceable behind `store`; the *layout* is not.
