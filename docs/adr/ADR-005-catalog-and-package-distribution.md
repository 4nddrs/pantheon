# ADR-005: Catalog and package distribution

**Status:** Proposed
**Date:** 2026-11-26

## Context

Pantheon needs to deliver content to users without a backend, without an account, and without a git client. Users must be able to work offline with previously downloaded challenges, and must not need a Pantheon release to receive new challenges.

The constraints rule out the usual answers: an API server is explicitly forbidden ("do not introduce a backend without a real requirement"), and cloning is forbidden by the UX.

What remains is **static HTTPS distribution** — the same model package managers use for repository indexes.

## Decision

### Two-tier distribution

**Tier 1 — catalog (small, mutable, cheap to fetch)**

A single `catalog.json`, fetched with a conditional GET (`ETag` / `If-Modified-Since`). It is an index, not content: identity, metadata, and the digests needed to fetch packages.

**Tier 2 — packages (large, immutable, content-addressed by convention)**

One `.tar.gz` per challenge per version:

```
catalog.json
challenges/build-your-own-grep/1.0.0.tar.gz
challenges/build-your-own-grep/1.0.0.tar.gz.sha256
```

### Hard rules

1. **Published packages are immutable.** A version is never republished. A fix increments the version. The catalog may drop a version; it may never mutate one.
2. **SHA-256 verified before extraction.** A mismatch discards the download and reports a security-relevant error. There is no "continue anyway".
3. **Size caps enforced** from the catalog entry, before and during download, to prevent decompression bombs and disk exhaustion.
4. **Atomic installation.** Download to `$XDG_CACHE_HOME/pantheon/tmp/<uuid>/`, verify, extract there, validate the manifest, then `rename` into `cache/challenges/<id>/<version>/`. A partial download never becomes visible.
5. **Safe extraction.** Reject absolute paths, `..` components, symlinks, hardlinks, device files, and entries exceeding the declared size. Preserve only regular files and directories.
6. **Offline-first.** A cached challenge works with no network. `sync` failure is a warning, never a blocker.
7. **Workspaces are never touched by `sync`.** Content sync and user data are separate roots by construction.

### Catalog shape (v1, abbreviated)

```json
{
  "catalog_version": "1.0",
  "generated_at": "2026-11-26T00:00:00Z",
  "challenges": [
    {
      "id": "build-your-own-grep",
      "title": "Build your own grep",
      "category": "low-level",
      "difficulty": "intermediate",
      "spec_version": "1.0",
      "versions": [
        {
          "version": "1.0.0",
          "url": "challenges/build-your-own-grep/1.0.0.tar.gz",
          "sha256": "…",
          "size": 41230
        }
      ]
    }
  ]
}
```

Notes on shape:

- `versions` is an array so the catalog can serve multiple Core generations and allow rollback without republishing.
- URLs are **relative to the catalog base URL**, so the origin can move (repository raw → CDN → mirror) without a schema change and without touching Core.
- No `dependencies`, no `tags` beyond category/difficulty, no ratings. Additive fields are tolerated by consumers; unknown fields are ignored.

### Version negotiation

Core declares a supported `spec_version` range. On sync:

- Entry with a compatible `spec_version` → visible.
- Entry with a newer `spec_version` → **hidden, with a single line of explanation** ("this challenge requires a newer Pantheon"). Not an error.
- Entry with a manifest failing validation → rejected and logged; other entries proceed.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **HTTP API with metadata endpoints** | Requires hosting and an ops burden for zero user-visible benefit at this scale. Violates the brief. |
| **Git clone of the content repo** | Requires git, a full history download, and a checkout. Forbidden by the UX constraints. |
| **OCI registry / container images** | Excellent integrity and caching model, wrong tool for YAML and Markdown. Adds a registry dependency and unfamiliarity for contributors. |
| **Per-challenge HTTP fetch (no catalog)** | N round trips to discover anything; cannot render a browsable list offline. |
| **`go:embed` a snapshot** | Freezes content at build time; kills independent versioning. |
| **IPFS / content-addressed network** | Interesting, but availability and latency are unpredictable and the contributor experience is poor. |

### Publishing model, as implemented

The published tree **is the content repository's `dist/` directory**, served
through a raw HTTPS URL. `catalog.json` sits beside `packages/`-relative paths, so
relative package URLs resolve with no release step and no hosting decision.

The archives are byte-stable (deterministic entry order, fixed mtime, normalised
permissions), which is what makes committing them acceptable: they change only when
content changes. `TestPublishedCatalogMatchesContent` fails the build if the
committed index drifts from the content.

**Switch to Release assets when either:** the collection exceeds roughly 20
challenges, or `dist/` exceeds a few hundred KB. At that size, blobs in git start
costing every clone, and a Release is the right answer. The migration is one
constant in Core plus a regeneration with `-base-url`; cached clients are unaffected
because the URLs are relative.

## Consequences

**Positive**

- Zero infrastructure to operate; GitHub Releases or any static host suffices.
- Cacheable, mirrorable, auditable — every response is a static byte stream.
- Integrity is cryptographic, not transport-dependent.
- Rollback is trivial: an old version stays in the catalog until removed, and stays cached regardless.

**Negative**

- **Catalog staleness**: a user who never runs `sync` sees an old index. Acceptable — offline-first is a feature, and `pantheon` can check opportunistically at most once per day.
- **No revocation of a published version** beyond removing it from the catalog. Users who already cached it keep it. Mitigation: a root-level `revoked.json` is a possible spec 1.1 addition; no mechanism exists in v1.
- **The catalog is a single point of failure** for discovery. If the origin is down, only cached content is browsable. Accepted.
- **Release engineering discipline** is now load-bearing: immutability is a process guarantee, not an enforced one, unless the host enforces it.

## Reversibility

Medium. The catalog schema is additive-friendly and the package format is mundane. Moving to a different origin requires no Core change. Moving to an API would be a rewrite of `internal/catalog` only, which is why that package is isolated.
