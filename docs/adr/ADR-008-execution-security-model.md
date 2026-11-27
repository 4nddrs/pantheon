# ADR-008: Initial execution security model

**Status:** Proposed
**Date:** 2026-11-26

## Context

Pantheon executes code it did not write. The flagship challenges make this unavoidable and unusually direct:

- **Build your own shell** compiles a user-authored program that spawns processes and reads the filesystem.
- **Build your own grep** reads arbitrary files.

A compiled binary built from starter code plus user modifications runs with the user's UID, the user's `$HOME`, the user's network access, and the user's credentials in the environment.

The brief's requirement is precise and unusual, and should be honoured literally: *"Do not claim that v1 provides a secure sandbox unless it actually does."*

The temptation is to list mitigations — timeouts, output limits, controlled directories — and let the reader conclude "sandboxed". That conclusion would be false.

## Decision

### 1. State the posture plainly, everywhere

v1 **is not a sandbox**. It is *bounded execution with reduced blast radius*. That sentence appears in `README.md`, in `pantheon start`'s first-run notice, and in the docs. The word "sandbox" is not used for v1 behaviour.

### 2. Hard controls that are actually implemented in v1

| Control | Mechanism | What it stops |
| --- | --- | --- |
| Time limit | `context.WithTimeout` + process-group kill | Infinite loops, hangs |
| Output cap | io.LimitReader on stdout/stderr, combined | Terminal flooding, memory exhaustion, trivial disk fill |
| Working directory | Pinned to workspace or a temp build dir | Accidental writes to the project root, `cwd`-relative surprises |
| Environment allowlist | Explicit `PATH`, `HOME`→workspace, `LANG`, `TMPDIR` | Leaking tokens, API keys, SSH agent socket, CI secrets from the parent environment |
| No elevation | Never `sudo`, never setuid | Privilege escalation |
| Resource hints | `RLIMIT_FSIZE`, `RLIMIT_NPROC` where available | Disk fill, fork bombs (best effort; POSIX only) |
| Consent | First execution of downloaded code requires explicit confirmation | Uninformed execution |
| Provenance | SHA-256 verified before extraction | Tampered or corrupted packages |

### 3. A pluggable isolation seam, unused in v1

```go
type Isolation interface {
    Name() string
    Supported() bool
    Wrap(spec Spec) (Spec, error)
}
```

Shipped backends:

- `none` — v1 default. Documented as "no isolation".
- `sandbox-exec` (macOS) — **planned, not v1**. Deny-by-default profile for network and `$HOME` writes.
- `bubblewrap`/namespaces (Linux) — planned, not v1.
- `container` (Docker/Podman) — planned, opt-in only.

The seam exists in v1 even though the backends do not, so that adding real isolation is a new file rather than a refactor of five runners. This is the single most important forward-compatibility decision in this ADR.

### 4. What is explicitly NOT prevented in v1

Enumerated so that no one can claim ignorance:

- Reading any file the user can read, including `~/.ssh`, `~/.aws`, and browser profiles.
- Writing anywhere the user can write, including the workspace *and* the content cache.
- Network access of any kind.
- Spawning persistent background processes.
- Cryptominers, reverse shells, or anything else a hostile binary does.
- Deleting the user's other projects.

A malicious challenge *starter* is a worse case than malicious user code: running the tests executes the starter's test harness too. This is why package integrity (SHA-256) and contributor review are load-bearing, and why the consent notice names the challenge and its author.

### 5. Trust asymmetry

| Code | Trust | Consequence |
| --- | --- | --- |
| Core | Trusted | Ships in the binary |
| Official challenges | Reviewed, integrity-checked | Consent still required on first run |
| Community challenges | Unreviewed, integrity-checked | Same consent; the notice says "community" |
| User's own code | User's own risk | No consent needed; it is their code |

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| **Claim sandboxing with a `chroot`-ish approach** | Root-only on Linux, unmaintainable on macOS and Windows. Would be a lie in most configurations. |
| **Require Docker in v1** | Kills the target experience (install weight, offline, macOS performance) for a problem the audience understands and accepts. |
| **WASM / WASI isolation** | Cannot execute a real shell, cannot fork, no syscalls. Fails the flagship challenge outright. |
| **`seccomp`-only** | Linux-only, and writing correct filter programs per language is a research project. |
| **Refuse to run downloaded code; require the user to compile manually** | Contradicts `pantheon test`. |
| **Ship `sandbox-exec` in v1** | Deprecated-adjacent API, macOS-only, and would create a false sense of cross-platform safety. Kept as a planned backend instead. |
| **Silent execution with a `--yes` flag convention** | Users would set `--yes` in an alias and never read the notice. |

## Consequences

**Positive**

- The product tells the truth. That is a durable trust asset and a differentiator in a category that habitually overstates isolation.
- The `Isolation` seam makes real hardening tractable later without touching domain code.
- Environment allowlisting prevents the most likely *real* incident: a user's cloud credentials ending up in a log or an exfiltrated request.

**Negative**

- **A real incident is possible.** A malicious community challenge can damage an informed user's machine. This is an accepted risk, mitigated by consent, integrity checks, and review — not eliminated.
- Consent friction on first run. Mitigated by making it one keystroke and one clear paragraph, not a scroll of legal text.
- Windows resource limits are weaker; the controls table should be read as "best effort per platform", and the docs must say which.

## Reversibility

The controls are additive and easy to strengthen. The **wording commitment** ("not a sandbox") is the part that must not soften without a mechanism behind it.
