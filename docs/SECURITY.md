# Security model

**Read this before running a challenge you did not write.**

Pantheon executes code. That sentence is the entire security story, and everything
below is a consequence of it.

---

## 1. What Pantheon is not

**Pantheon v1 is not a sandbox.** It is *bounded execution with a reduced blast
radius*. The distinction is not pedantic: a sandbox contains malicious code, and
Pantheon does not.

Challenge code — the starter you build on, the test suite that judges it, and any
code you add — runs as **you**, on **your machine**, with **your user's** access to
the filesystem and the network.

See [ADR-008](adr/ADR-008-execution-security-model.md) for why the alternatives
(containers, WASM, `seccomp`) were rejected for v1.

## 2. What is enforced

Every one of these is implemented in code and covered by a test.

| Control | Mechanism | What it prevents |
| --- | --- | --- |
| Wall-clock deadline | `context.WithTimeout` per run, from the manifest's `validation.timeout_seconds` | Hangs and infinite loops |
| Process-group kill | `Setpgid` on POSIX, then `kill(-pgid, SIGKILL)` on timeout | A forked child surviving its parent |
| Output cap | Bounded writer per stream, 1 MiB default, `validation.max_output_bytes` override | Terminal flooding, memory exhaustion, trivial disk fill |
| Working directory | Pinned to the scratch copy or the workspace | Writes landing in an unexpected directory |
| Environment allowlist | Only `PATH`, `LANG`, `LC_ALL`, `TZ` and Windows essentials are inherited | Tokens, SSH agent sockets, cloud credentials, CI secrets reaching the child |
| Home and temp redirect | `HOME`, `TMPDIR`, `TEMP` point at a sandbox directory in the cache | A challenge reading your dotfiles or writing to your real temp directory |
| No module downloads | `GOPROXY=off`, `GOTOOLCHAIN=local`, `CGO_ENABLED=0` for Go runs | A test fetching code at run time |
| No elevation | Pantheon never runs `sudo`, never sets setuid | Privilege escalation |
| Scratch builds | Both runners copy into a temp directory and build there | Build artifacts and `.o` files appearing in your workspace |
| Consent before execution | `pantheon test` refuses to build or run a challenge version until the user accepts it. The notice names the challenge, the version, the author (from the cached manifest) and the risk. Acceptance is stored per `(challenge, version)`; a new version asks again, and stdout says nothing until a result exists | Uninformed execution |

### Package integrity

| Control | Mechanism |
| --- | --- |
| Transport | Remote catalogs and packages must be **https**. A plaintext catalog is refused because its SHA-256 values would be unauthenticated. |
| Size | Verified against the catalog entry before extraction, with a hard 32 MiB cap. |
| Digest | SHA-256 verified against the catalog before extraction. A mismatch discards the download. |
| Path containment | Absolute paths, `..`, backslashes, drive letters, empty segments and null bytes rejected (`internal/security`). |
| Links | Symlinks and hardlinks rejected outright — not sanitised. |
| Special files | Device nodes, FIFOs and sockets rejected. |
| Duplicates | Two entries claiming the same path rejected: that is how a file is smuggled past a scanner. |
| Expansion | 256 MiB extracted cap and a 2000-entry cap. |
| Ordering | Nothing becomes visible until extraction **and** manifest validation succeed; then a single atomic rename. A partial install is impossible. |
| Workspace isolation | Installed packages and user workspaces are separate trees. Nothing writes to an existing workspace. |

Consent is **informed consent, not a control**. It does not make a package safe, it
cannot detect a version republished with different bytes under the same number, and
it does not replace package signing (see `OPEN-DECISIONS.md` UD-08). What it removes
is the case where someone runs code they never chose to run.

## 3. What is *not* prevented

Enumerated so that nobody can claim ignorance:

- Reading any file your user can read, including `~/.ssh`, `~/.aws`, and browser profiles.
- Writing anywhere your user can write, including your workspace and the package cache.
- Network access of any kind.
- Spawning persistent background processes.
- Cryptominers, reverse shells, or anything else a hostile binary does.
- Deleting your other projects.

A malicious **starter** is more dangerous than malicious user code: running the
tests executes the starter's harness too. This is why package integrity and
contributor review are load-bearing, and why the interface names the author.

## 4. Platform differences

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Process-group kill | Full (`kill -pgid`) | Full | **Parent only.** A forked child may survive a timeout. |
| Resource limits (`RLIMIT_*`) | Not used in v1 | Not used in v1 | Not used in v1 |
| Pure-Go SQLite | ✅ | ✅ | ✅ |
| Tested in this repository | Unit tests run in CI | ✅ primary development platform | Unit tests run in CI; **no interactive session was verified** |

Windows is built and unit-tested but has not been exercised end to end. Do not
assume parity.

## 5. Reporting a vulnerability

Open an issue that states the affected component and the observable behaviour, or
contact the maintainers privately if the report includes a working exploit. Please
do not include a malicious challenge package in a public issue.

## 6. If you want stronger isolation today

Run Pantheon inside a container or a VM you already trust, with only the workspace
directory mounted. That is outside Pantheon's design, and it is the honest
recommendation until an isolation backend ships.
