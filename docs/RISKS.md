# Initial Technical Risk Assessment

Severity is the consequence if the risk materialises and is not mitigated. Likelihood is the probability of it materialising during v1.

| ID | Risk | Severity | Likelihood | Owner milestone |
| --- | --- | --- | --- | --- |
| R1 | Arbitrary code execution in the user's account | **Critical** | High | M4, M9 |
| R2 | Content cost explodes across languages | High | High | M1, M6 |
| R3 | Archive extraction vulnerability | High | Medium | M2 |
| R4 | The "never overwrite" promise is broken | High | Medium | M3 |
| R5 | Specification is wrong in a way only visible in production | High | Medium | M1, M4 |
| R6 | Missing-toolchain UX drives users away | Medium | High | M4, M5 |
| R7 | TUI polish becomes unbounded | Medium | High | M7 |
| R8 | Version drift: old workspaces vs new content | Medium | Medium | M3, M9 |
| R9 | Catalog immutability is a process promise, not enforced | Medium | Medium | M9 |
| R10 | Cross-platform parity (especially Windows) | Medium | Medium | M0, M4 |
| R11 | Schema duplication drifts between repositories | Medium | Medium | M1 |
| R12 | Review capacity cannot keep up with contributions | Medium | High | post-v1 |
| R13 | Bubble Tea major-version churn | Low | Medium | M0 |
| R14 | Pure-Go SQLite write performance | Low | Low | M8 |
| R15 | Catalog staleness for users who never sync | Low | High | M9 |

---

## R1 — Arbitrary code execution *(critical)*

A challenge's starter or test harness runs as the user, with the user's filesystem and network access. `build-your-own-shell` makes this the *subject* of a challenge.

**Mitigation.** Honest posture (ADR-008): consent gate naming the challenge and author, environment allowlist, timeout, output cap, no elevation, integrity verification for packages, contributor review for official content. The `Isolation` seam exists from M4 so hardening is additive, not a refactor.

**Residual.** A determined malicious community challenge can still damage an informed user's machine. This cannot be reduced to zero without a real sandbox. It must be stated, not managed away.

**Detection.** N/A — this is a known accepted risk.

---

## R2 — Content cost across languages *(high)*

Five languages × starter + tests × every challenge. Each extra language multiplies the surface to write, maintain, and keep passing. It is the most likely reason the collection stays at three challenges for a year.

**Mitigation.** Spec 1.0 permits **one** language per challenge (pending UD-04). Author new challenges in one language and add translations only when demand is demonstrated. Quality is the stated product goal; breadth is not.

**Residual.** The ecosystem will look thinner than competitors that auto-generate multilingual tracks.

---

## R3 — Archive extraction *(high)*

Tar extraction is a classic vulnerability class: path traversal, symlink escape, decompression bombs, device nodes, permission confusion.

**Mitigation.** One implementation, exhaustive rejection table tests, fuzzing, size caps from the catalog, atomic install, no lenient mode. Never extract with a library default that follows symlinks.

**Residual.** Novel malformed input not covered by fuzzing in 60s. Run longer fuzz sessions before release.

---

## R4 — Overwriting user code *(high)*

The product's core promise. If `sync`, an upgrade, or a bug ever writes into an existing workspace, the user loses work — the one unrecoverable failure mode in a tool about *their* code.

**Mitigation.** Structural, not disciplinary: `workspace` is the only writer and it only writes at creation; content lives in a separate root; upgrade creates a new directory. Tests assert that an existing directory's file contents are byte-identical after a failed create, after a sync, and after an upgrade attempt.

**Residual.** User-side confusion (editing the cache instead of the workspace) is a documentation problem, not a code problem.

---

## R5 — The specification is wrong *(high)*

Spec 1.0 is being written before any runner exists. The risk is a contract that cannot express real challenges, discovered at M4 when the cost of change is highest.

**Mitigation.** M1 exists precisely to front-load this: a real challenge, hand-authored, validated with a plain `go test` before Core exists. Build the Go runner (M4) and the C runner (M6) before declaring the interface stable — those two expose the extremes.

**Residual.** Some `spec_version: 1.0` manifests will be awkward. Accepted; published versions are immutable, so awkwardness persists in the content forever.

---

## R6 — Missing toolchain UX *(medium)*

Pantheon requires Go, `cargo`, `cc`, etc. to already exist on the user's machine. A user who installs Pantheon and picks a Rust challenge without `rustup` hits a wall that has nothing to do with Pantheon's quality.

**Mitigation.** `Probe` is a first-class, side-effect-free operation run *before* the user invests time: `pantheon start` warns, and the challenge list can mark unavailable languages. Never emit a raw linker error where a one-line remedy is possible.

**Residual.** Some users will bounce at installation friction. This is inherent to "respect the user's existing tools" and is the correct trade.

---

## R7 — TUI scope creep *(medium)*

"Beautiful terminal environment" is an invitation to spend three months on a browser. The product's differentiator is craft, so polish matters — but it must be *bounded* craft.

**Mitigation.** Fixed visual scope in M7: one list, one detail view, one keybinding set. Anything dashboard-shaped is rejected by definition. Styling lives in `theme`, so changes are centralized rather than per-view.

**Residual.** Subjective scope arguments will recur.

---

## R8 — Version drift *(medium)*

A user's workspace is pinned to challenge version `1.0.0`; the catalog has moved to `1.1.0`; the cached `1.0.0` is eventually pruned.

**Mitigation.** v1 never prunes cache entries referenced by a workspace. Missing-and-unavailable produces a precise error, never a silent re-pin. Upgrade is explicit only (UD-05).

**Residual.** Disk growth; deferred to a pruning policy with a "referenced versions are pinned" rule.

---

## R9 — Catalog immutability *(medium)*

Immutability is a release-process promise. A static host allows overwriting a published package, and cached clients would never notice.

**Mitigation.** SHA-256 in the catalog plus a published `checksums.txt`; content-repo CI refuses to modify an existing version directory; release checklist item.

**Residual.** Nothing cryptographically prevents a maintainer from republishing and updating both. Signature verification (minisign/Sigstore) is the real fix and is out of scope for v1 — recorded as UD-08.

---

## R10 — Cross-platform parity *(medium)*

`RLIMIT_*`, POSIX permissions, path separators, and process-group killing differ. The most likely gap is Windows, where signalling a process tree is awkward.

**Mitigation.** CI matrix from M0 on all three OSes. Platform-specific code behind small build-tagged files. Docs state which controls are best-effort where.

**Residual.** Windows will lag in resource-limit fidelity. Acceptable if documented.

---

## R11 — Schema duplication *(medium)*

Two copies of `challenge.schema.json`, in two repositories, with no compile-time link.

**Mitigation.** Byte-identical copies plus a test in Core pinning the expected SHA-256. A drift breaks the build, not the user.

**Residual.** Requires a deliberate two-commit change. That is the correct friction.

---

## R12 — Review capacity *(medium)*

Official content is reviewed by humans; community content is trusted on integrity alone. If contribution volume outpaces review, the "official" label loses meaning.

**Mitigation.** Distinguish official vs community in the UI and in the consent notice. Do not imply review where there is none.

**Residual.** Reputational, not technical.

---

## R13 — Bubble Tea major version *(low)*

A v1 → v2 migration mid-project would touch every view.

**Mitigation.** Pin the version in `go.mod`; verify the current major at M0 (UD-02); centralize all library usage in `tui` and `theme` so a migration is bounded to two packages.

---

## R14 — Pure-Go SQLite *(low)*

Slower writes than the cgo implementation.

**Mitigation.** Pantheon writes a handful of rows per test run. Measure before optimising; if it ever matters, batch inserts inside a transaction.

---

## R15 — Catalog staleness *(low)*

Users who never run `sync` see an old index.

**Mitigation.** Opportunistic background check at most once per day, silent on failure. Offline-first is a feature; staleness is its cost.
