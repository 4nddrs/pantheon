# ADR-015: Repository identity — module path and license

**Status:** Accepted
**Date:** 2026-11-27

## Context

`OPEN-DECISIONS.md` recorded two open questions that block the first tag, and both
get more expensive with every release:

- **UD-01.** The Go module path is `github.com/4nddrs/pantheon`, chosen in Phase 03
  "to unblock implementation". A path change breaks every downstream import, every
  `go install` instruction, and every bookmark in the documentation.
- **UD-07.** There was no `LICENSE` file anywhere — while `.goreleaser.yaml` already
  listed `LICENSE*` in the archives, and every challenge manifest declares
  `license: MIT`. A project that ships a manifest saying MIT and no license text is
  making a promise it has not written down.

Three facts shape the decision:

1. Nothing external consumes the module yet: no tag, no published release, no
   downstream import. This is the cheapest moment to decide, and the last one.
2. Challenge packages are immutable once published. Changing the *content* license
   later means a new version of every challenge, not a new file.
3. The content manifests already say MIT. That is not a preference to discover; it is
   a decision already shipped in the content.

## Decision

### Module path: `github.com/4nddrs/pantheon` for v1

The module path stays as it is. There is no organization behind it, and creating one
to change a path nobody imports yet buys nothing. If an organization or vanity domain
appears before 1.0, the change is one commit across the imports and one line in every
document — annoying, mechanical, and safe while no release exists.

After 1.0, the same change breaks every `go install` instruction in the wild. The
trigger to revisit is explicit: **a tag, a published release, or the first third-party
import**, whichever comes first.

### License: MIT for the code and the content

`LICENSE` (MIT) now exists in both repositories, and the README says so.

- **Code.** MIT is permissive, short, compatible with every dependency in the tree,
  and does not require patent machinery this project does not need.
- **Content.** The manifests already declare MIT, and packages are immutable. Moving
  content to prose-oriented terms (CC BY 4.0 or CC BY-SA) later would require a new
  version of every challenge — a real cost, paid once, for a license that grants
  about the same permissions. Not worth it now; recorded so the asymmetry is a
  decision rather than an accident.

The copyright holder is "Pantheon contributors" rather than a personal name: the
project is meant to outlive one account, and a name change in a license file is an
unnecessary diff.

## Alternatives considered

**Create an organization now and use `github.com/pantheon-code/pantheon`.** UD-01's
original recommendation, and reasonable if an organization were planned. None exists;
inventing one to host a path change is work that serves the path, not the user.

**A vanity domain (`pantheon.dev/pantheon`).** Best long-term stability, but it needs
DNS, a `go-import` endpoint, and someone to keep both alive. Deferred until there is
a reason to own a domain.

**MIT for code, CC BY-SA 4.0 for content.** The most "correct" split on paper. It
would force a challenge version bump for every existing challenge to change a field
that already says MIT, and it adds a licensing question to every contributor's first
pull request. The immutability rule makes this expensive, so it is declined on
purpose.

**No license file (all rights reserved by default).** The default nobody chooses: it
forbids reuse, contradicts every manifest, and makes the release archives
unshippable in good conscience.

## Consequences

- `go install github.com/4nddrs/pantheon/cmd/pantheon@...` keeps working unchanged.
- GoReleaser archives now include a license that exists.
- `README.md` states the license for both repositories; `pantheon-challenges` gains
  the same file so the manifests and the repository agree.
- Changing either decision before 1.0 is a small, mechanical commit. After 1.0, the
  module path change is a breaking one, and the content license change is a version
  bump per challenge. Both are documented as such.

## Status

Accepted. Supersedes the provisional notes in UD-01 and UD-07 of
`OPEN-DECISIONS.md`.
