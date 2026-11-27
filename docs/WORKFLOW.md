# The workflow, end to end

What it looks like to use Pantheon on a machine with a terminal, an editor, and a Go
toolchain. Every transcript below is a real run on Linux, against the published
catalog over HTTPS, captured from the terminal rather than written by hand.

The point of the tool is that none of this asks for an account and none of it
uploads anything. You bring the editor and the toolchain; Pantheon brings the
challenge, the workspace, the verification and the record.

---

## 1. The catalog arrives once

```
$ pantheon sync
```

```
catalog loaded: 0.1.0
  challenges   3 available
  added        build-your-own-grep, build-your-own-shell, implement-a-hashmap
```

`sync` fetches `catalog.json` over HTTPS, validates it against the published schema,
and stores it as the last known good copy. It deliberately downloads **no
packages**: a catalog update is an index update. From this moment the whole catalog
works offline.

## 2. One challenge for today

```
$ pantheon today
```

```
today  2026-11-27

build-your-own-grep  1.0.0
Build your own grep
Implement the matching core of grep - literal and regular-expression search across
lines, with case-insensitive and inverted matching.
low-level   intermediate   2h   go

pantheon start build-your-own-grep  create your workspace
```

The rule is a rotation over the catalog's id order, indexed by the local date
([ADR-013](adr/ADR-013-daily-challenge-selection.md)): same challenge all day, a
different one tomorrow, nothing stored and no streak to keep.

## 3. A workspace, with the package verified

```
$ pantheon start build-your-own-grep
```

```
workspace /tmp/walk/data/workspaces/build-your-own-grep
  challenge  build-your-own-grep@1.0.0
  author     Pantheon
  language   go  (downloaded and verified)
  toolchain  go version go1.27.4 linux/amd64

Open it with your editor, then run `pantheon test`.
```

`start` resolved the catalog entry, downloaded `challenges/build-your-own-grep/1.0.0.tar.gz`
over HTTPS, checked its size against the catalog, computed its SHA-256 and compared
it with the published digest, extracted it under the hardened rules (no absolute
paths, no `..`, no symlinks or hardlinks, no device nodes, no duplicate entries,
size and entry caps), validated the manifest, and renamed the directory into place
atomically. Nothing becomes visible if any step fails.

The workspace is a **copy** of the starter. From here on, Pantheon never writes to
it again.

## 4. The interface

`pantheon` with no arguments opens the full-screen interface when stdout is a
terminal; a pipe gets a plain summary instead, so scripts never see an alternate
screen. The frames below are captured at 120×34.

Every screen lives in the same window: a centred, rounded frame with the brand and
version in its top edge, the five sections inside it, and the shortcuts written into
its bottom edge. The terminal around it is margin, not wasted space inside the app. From 100 columns the list screens split into
a master pane and a detail pane — explore and history both — and below that the panes
stack into one column, because a split that does not fit is worse than no split. Panels are the only box, and the page itself
is painted in the theme's colour — with colour off, the page is left to the
terminal.

Interaction is drawn, not implied: every shortcut is a keycap on a surface, and the
selected row in a list is a filled band rather than a marker in front of text.

The default palette is Catppuccin Mocha; `theme:` switches to nocturne, frost, earth,
mono or the terminal's own colours. The wordmark draws itself once, in about 270ms,
unless `PANTHEON_NO_ANIMATION` is set. Colour degrades from true colour to 256, to 16,
to none; Unicode degrades to ASCII (`+ - |`, `*`). Neither changes the layout.

### Home

```
  ╭─ PANTHEON  0.1.0 ────────────────────────────────────────────────────────────────────────────────────────────────╮
  │   [1] HOME   [2] EXPLORE   [3] WORKSPACE   [4] HISTORY   [5] SETTINGS                                            │
  │                                                                                                                  │
  │  ██████╗  █████╗ ███╗   ██╗████████╗██╗  ██╗███████╗ ██████╗ ███╗   ██╗                                          │
  │  ██╔══██╗██╔══██╗████╗  ██║╚══██╔══╝██║  ██║██╔════╝██╔═══██╗████╗  ██║                                          │
  │  ██████╔╝███████║██╔██╗ ██║   ██║   ███████║█████╗  ██║   ██║██╔██╗ ██║                                          │
  │  ██╔═══╝ ██╔══██║██║╚██╗██║   ██║   ██╔══██║██╔══╝  ██║   ██║██║╚██╗██║                                          │
  │  ██║     ██║  ██║██║ ╚████║   ██║   ██║  ██║███████╗╚██████╔╝██║ ╚████║                                          │
  │  ╚═╝     ╚═╝  ╚═╝╚═╝  ╚═══╝   ╚═╝   ╚═╝  ╚═╝╚══════╝ ╚═════╝ ╚═╝  ╚═══╝                                          │
  │  ◇  CODE FOR THE LOVE OF IT.                                                                                     │
  │                                                                                                                  │
  │  Good evening.                                                                                                   │
  │                                                                                                                  │
  │  ╭─ CONTINUE BUILDING ────────────────────────────────────────────────────────────────────────────────────────╮  │
  │  │                                                                                                            │  │
  │  │  ◇ build-your-own-grep                                                        GO  ·  INTERMEDIATE  ·  ~2H  │  │
  │  │  Implement the matching core of grep - literal and regular-expression search across lines, with case-ins…  │  │
  │  │  │░░░░░░░░░░░░░░░░░░│  0/10  ·  9m ago                                                      enter  resume  │  │
  │  │                                                                                                            │  │
  │  ╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯  │
  │                                                                                                                  │
  │  ╭─ MORE CHALLENGES ──────────────────────────────────╮  ╭─ RECENT ───────────────────────────────────────────╮  │
  │  │                                                    │  │                                                    │  │
  │  │    build-your-own-shell                  GO · ~3H  │  │  tests ran 0/10                            9m ago  │  │
  │  │    implement-a-hashmap                GO · ~1H30M  │  │  tests ran 0/10                            1h ago  │  │
  │  │                                                    │  │  tests ran 0/10                            1h ago  │  │
  │  │                                                    │  │                                                    │  │
  │  ╰────────────────────────────────────────────────────╯  ╰────────────────────────────────────────────────────╯  │
  │                                                                                                                  │
  ╰─ [1-5] views   [j/k] select   [?] help   [q] quit ───────────────────────────────────────────────────────────────╯
```

### Explore

```
  ╭─ PANTHEON  0.1.0 ────────────────────────────────────────────────────────────────────────────────────────────────╮
  │   [1] HOME   [2] EXPLORE   [3] WORKSPACE   [4] HISTORY   [5] SETTINGS                                            │
  │                                                                                                                  │
  │  category: any   difficulty: any   language: any   3 shown                                                       │
  │                                                                                                                  │
  │  ╭─ CHALLENGES ───────────────────────────────╮  ╭─ CHALLENGE ────────────────────────────────────────────────╮  │
  │  │    build-your-own-grep       INTERMEDIATE  │  │  Build your own grep                                       │  │
  │  │    build-your-own-shell      ADVANCED      │  │  A pattern-matching engine, from the inside out            │  │
  │  │    implement-a-hashmap       INTERMEDIATE  │  │   LOW-LEVEL   INTERMEDIATE  2H                             │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │  Implement the matching core of grep - literal and         │  │
  │  │                                            │  │  regular-expression search across lines, with              │  │
  │  │                                            │  │  case-insensitive and inverted matching.                   │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │    languages    GO                                         │  │
  │  │                                            │  │    version      1.0.0                                      │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │   enter  open the challenge                                │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  ╰────────────────────────────────────────────╯  ╰────────────────────────────────────────────────────────────╯  │
  │                                                                                                                  │
  ╰─ [1-5] views   [j/k] select   [?] help   [q] quit ───────────────────────────────────────────────────────────────╯
```

### Challenge

```
  ╭─ PANTHEON  0.1.0 ────────────────────────────────────────────────────────────────────────────────────────────────╮
  │   [1] HOME   [2] EXPLORE   [3] WORKSPACE   [4] HISTORY   [5] SETTINGS                                            │
  │                                                                                                                  │
  │  Build your own grep  A pattern-matching engine, from the inside out                                             │
  │                                                                                                                  │
  │   LOW-LEVEL  ·  INTERMEDIATE  · 2h · installed                                                                   │
  │                                                                                                                  │
  │    author      Pantheon                                                                                          │
  │                                                                                                                  │
  │  language  [go]                                                                                                  │
  │                                                                                                                  │
  │  Implement the matching core of grep - literal and regular-expression search across lines, with                  │
  │  case-insensitive and inverted matching.                                                                         │
  │                                                                                                                  │
  │  INSTRUCTIONS  ────────────────────────────────────────────────────────────────────────────────────────────────  │
  │  `grep` is one of the oldest tools you use every day, and one of the most under-appreciated. Strip away the      │
  │  flags and it does one thing: **tell you which lines of a stream match a pattern**.                              │
  │                                                                                                                  │
  │   t  run the tests                                                                                               │
  │   e  open your editor                                                                                            │
  │                                                                                                                  │
  │  /tmp/walk/data/workspaces/build-your-own-grep                                                                   │
  │                                                                                                                  │
  ╰─ [1-5] views   [j/k] select   [?] help   [q] quit ───────────────────────────────────────────────────────────────╯
```

The workspace is the workbench: the statement on the left, scrollable with j/k, and
the environment on the right — where the code lives, which editor opens it, and what
the last run found. Running the checks from here keeps the full result one screen
away.

The author is shown because this is the screen where someone decides to run code
they did not write. The instructions preview is the first prose paragraph; the full
text belongs on a reading surface, not in a preview.

### Workspace
```
  ╭─ PANTHEON  0.1.0 ────────────────────────────────────────────────────────────────────────────────────────────────╮
  │   [1] HOME   [2] EXPLORE   [3] WORKSPACE   [4] HISTORY   [5] SETTINGS                                            │
  │                                                                                                                  │
  │  ╭─ BRIEF ───────────────────────────────────────────────────╮  ╭─ ENVIRONMENT ───────────────────────────────╮  │
  │  │  Build your own grep                                      │  │  build-your-own-grep                        │  │
  │  │                                                           │  │  1.0.0  ·  go  ·  attempted                 │  │
  │  │  grep is one of the oldest tools you use every day, and   │  │                                             │  │
  │  │  one of the most under-appreciated. Strip away the flags  │  │    files     /tmp/walk/data/workspaces/bui  │  │
  │  │  and it does one thing: tell you which lines of a stream  │  │    editor    nvim                           │  │
  │  │  match a pattern.                                         │  │                                             │  │
  │  │                                                           │  │  last run                                   │  │
  │  │  In this challenge you implement that one thing. The      │  │  0 of 10 checks green                       │  │
  │  │  command-line plumbing — flags, files, stdin — is         │  │  9m ago                                     │  │
  │  │  already written. Your job is the matching engine         │  │                                             │  │
  │  │  underneath it.                                           │  │   t  run tests    e  editor                 │  │
  │  │                                                           │  │                                             │  │
  │  │  The shape of the program                                 │  │                                             │  │
  │  │                                                           │  │                                             │  │
  │  │    grep [-i] [-v] PATTERN [FILE...]                       │  │                                             │  │
  │  │                                                           │  │                                             │  │
  │  │  Flag · Meaning                                           │  │                                             │  │
  │  │  -i · Ignore case                                         │  │                                             │  │
  │  │  -v · Invert: print lines that do not match               │  │                                             │  │
  │  │                                                           │  │                                             │  │
  │  │  With no FILE, read standard input. With files, search    │  │                                             │  │
  │  │  each one in order.                                       │  │                                             │  │
  │  │                                                           │  │                                             │  │
  │  │  23/101 · j/k scroll                                      │  │                                             │  │
  │  │                                                           │  │                                             │  │
  │  ╰───────────────────────────────────────────────────────────╯  ╰─────────────────────────────────────────────╯  │
  │                                                                                                                  │
  ╰─ [1-5] views   [j/k] select   [?] help   [q] quit ───────────────────────────────────────────────────────────────╯
```

### History

```
  ╭─ PANTHEON  0.1.0 ────────────────────────────────────────────────────────────────────────────────────────────────╮
  │   [1] HOME   [2] EXPLORE   [3] WORKSPACE   [4] HISTORY   [5] SETTINGS                                            │
  │                                                                                                                  │
  │  0 completed  ·  1 in progress                                                                                   │
  │                                                                                                                  │
  │  ╭─ WORKSPACES ───────────────────────────────╮  ╭─ WORKSPACE ────────────────────────────────────────────────╮  │
  │  │    build-your-own-gr…  1.0.0  go           │  │  build-your-own-grep                                       │  │
  │  │                                            │  │  1.0.0  ·  go  ·  attempted                                │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │    location    /tmp/walk/data/workspaces/build-your-own-…  │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │    opened      4h ago                                      │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │   enter  open the workspace                                │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  │                                            │  │                                                            │  │
  │  ╰────────────────────────────────────────────╯  ╰────────────────────────────────────────────────────────────╯  │
  │                                                                                                                  │
  ╰─ [1-5] views   [j/k] select   [?] help   [q] quit ───────────────────────────────────────────────────────────────╯
```

A history that only remembers successes is a leaderboard, not a record: the failed
attempt above is in it too.

## 5. Running the suite, and the gate in front of it

The first `test` of a challenge **version** refuses to run anything until you have
seen what it is:

```
$ cd "$PANTHEON_DATA_HOME/workspaces/build-your-own-grep"
$ pantheon test
```

```
before this runs

  challenge  build-your-own-grep 1.0.0 go
  author     Pantheon
  code       the starter and the test suite will be built and run
  risk       this runs as you, on this machine: it can read your files, use your
             network, and write where you can write.
             Pantheon limits time and output. It is not a sandbox.
  docs       docs/SECURITY.md

To accept, run `pantheon test --yes`, or run this command in a terminal.
```

The notice names the challenge, the version, the author from the cached manifest,
and what Pantheon does not protect. It goes to stderr, so stdout stays a result.

Accepting is an act, not a setting: `--yes` in a script, or the prompt in a
terminal — or the same notice as a panel in the interface:

```
  ╭─ PANTHEON  0.1.0 ────────────────────────────────────────────────────────────────────────────────────────────────╮
  │   [1] HOME   [2] EXPLORE   [3] WORKSPACE   [4] HISTORY   [5] SETTINGS                                            │
  │                                                                                                                  │
  │  ╭─ BEFORE THIS RUNS ─────────────────────────────────────────────────────────────────────────────────────────╮  │
  │  │    challenge    build-your-own-grep                                                                        │  │
  │  │    version      1.0.0  go                                                                                  │  │
  │  │    author       Pantheon                                                                                   │  │
  │  │    code         the starter and the test suite will be built and run                                       │  │
  │  │    risk         This runs as you, on this machine: it can read your files, use your network, and write     │  │
  │  │                 where you can write. Pantheon limits time and output. It is not a sandbox.                 │  │
  │  │    docs         docs/SECURITY.md                                                                           │  │
  │  │                                                                                                            │  │
  │  │   y  run it    n  cancel                                                                                   │  │
  │  ╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯  │
  │                                                                                                                  │
  ╰─ [y] run   [n] cancel ───────────────────────────────────────────────────────────────────────────────────────────╯
```

After accepting, the suite runs with your own toolchain:

```
$ pantheon test --yes
```

```
before this runs

  challenge  build-your-own-grep 1.0.0 go
  author     Pantheon
  code       the starter and the test suite will be built and run
  risk       this runs as you, on this machine: it can read your files, use your
             network, and write where you can write.
             Pantheon limits time and output. It is not a sandbox.
  docs       docs/SECURITY.md
accepted: this version will not ask again
build-your-own-grep 1.0.0  go
  ✗ challenge/TestMatchLiteralSubstring
  ✗ challenge/TestMatchTreatsPatternAsRegularExpression
  ✗ challenge/TestMatchIgnoreCase
  ✗ challenge/TestMatchInvertFlipsTheResult
  ✗ challenge/TestMatchInvalidPatternIsAnError
  ✗ challenge/TestSearchPreservesInputOrder
  ✗ challenge/TestSearchStripsLineTerminatorsAndFilters
  ✗ challenge/TestSearchEmptyInput
  ✗ challenge/TestSearchHandlesLinesLongerThanAScannerBuffer
  ✗ challenge/TestSearchAppliesInvert

failed 0 passed, 10 failed in 160.663ms
```

The starter fails its own tests by design: a challenge whose starter already passes
is not a challenge. You edit, run again, and the same command reports the pass.
Consent is remembered for `build-your-own-grep 1.0.0` only; a new version asks
again ([ADR-014](adr/ADR-014-consent-before-execution.md)).

### Results, in the interface

```
  ╭─ PANTHEON  0.1.0 ────────────────────────────────────────────────────────────────────────────────────────────────╮
  │   [1] HOME   [2] EXPLORE   [3] WORKSPACE   [4] HISTORY   [5] SETTINGS                                            │
  │                                                                                                                  │
  │  build-your-own-grep  1.0.0  go                                                                                  │
  │                                                                                                                  │
  │  ✗ 10 failed   0 passed in 168ms                                                                                 │
  │                                                                                                                  │
  │    › ✗ challenge/TestMatchLiteralSubstring                                                                       │
  │      ✗ challenge/TestMatchTreatsPatternAsRegularExpression                                                       │
  │      ✗ challenge/TestMatchIgnoreCase                                                                             │
  │      ✗ challenge/TestMatchInvertFlipsTheResult                                                                   │
  │      ✗ challenge/TestMatchInvalidPatternIsAnError                                                                │
  │      ✗ challenge/TestSearchPreservesInputOrder                                                                   │
  │      ✗ challenge/TestSearchStripsLineTerminatorsAndFilters                                                       │
  │      ✗ challenge/TestSearchEmptyInput                                                                            │
  │      ✗ challenge/TestSearchHandlesLinesLongerThanAScannerBuffer                                                  │
  │      ✗ challenge/TestSearchAppliesInvert                                                                         │
  │                                                                                                                  │
  ╰─ [1-5] views   [j/k] select   [?] help   [q] quit ───────────────────────────────────────────────────────────────╯
```

## 6. Where the bytes go

```
catalog.json ──HTTPS──► schema validation ──► <data>/catalog/catalog.json
                                                    │
                          pantheon start            │
                                ▼                   ▼
        catalog entry ──► download ──► size ──► SHA-256 ──► extract ──► validate
                                                                        │
                                                                        ▼
                                                    <data>/challenges/<id>/<version>/
                                                                        │
                                                     copy the starter   ▼
                                                    <data>/workspaces/<id>/
```

| Directory | Owner | Contents |
| --- | --- | --- |
| `catalog/` | Pantheon | The last known good catalog and its ETag sidecar |
| `challenges/<id>/<version>/` | Pantheon | Immutable, verified packages. Safe to delete |
| `workspaces/<id>/` | **You** | The starter copy plus your code. Never written by Pantheon |
| `pantheon.db` | Pantheon | Progress, attempts, consent. Never source code |

What is installed, and whether a workspace still depends on it:

```
$ pantheon cache list
```

```
CHALLENGE            VERSION  SIZE     IN USE
build-your-own-grep  1.0.0    13.2 KB  yes

1 package(s), 13.2 KB total
```

`cache clean` removes versions no workspace is pinned to. It never removes one that
is.

## 7. What this workflow does not do

- **No account, no upload, no telemetry.** The catalog is fetched; nothing is sent.
- **No sandbox.** The suite and the starter run with your privileges. Pantheon
  bounds time, output, environment and working directory, and says plainly what it
  does not prevent — see [SECURITY.md](SECURITY.md).
- **No editor.** `pantheon start` launches yours and returns the terminal to you.
- **No gamification.** No streak, no leaderboard, no reminder. `pantheon today` is a
  suggestion, and ignoring it costs nothing.

## 8. Reproducing this document

The transcripts come from a Linux machine with Go 1.27.4, a build of this branch,
and an empty installation:

```bash
export PANTHEON_DATA_HOME=$PWD/.walk/data
export PANTHEON_CONFIG_HOME=$PWD/.walk/config
export PANTHEON_CACHE_HOME=$PWD/.walk/cache

make build
./bin/pantheon sync
./bin/pantheon today
./bin/pantheon start build-your-own-grep
cd "$PANTHEON_DATA_HOME/workspaces/build-your-own-grep"
pantheon test          # refuses until accepted
pantheon test --yes    # runs the suite
```

The interface frames were captured with `tmux` at 120×34 and `capture-pane`, which
is also how the layout is checked by hand: every line must fit the width.
