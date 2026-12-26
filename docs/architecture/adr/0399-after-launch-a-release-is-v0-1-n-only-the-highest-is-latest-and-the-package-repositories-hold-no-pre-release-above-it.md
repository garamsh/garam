# ADR 0399: After launch a release is `v0.1.N`, only the highest is latest, and the package repositories hold no pre-release above it

> Status: superseded by
> [ADR-0443](./0443-a-release-is-vh-m-l-most-releases-raise-l-the-highest-is-latest-and-the-package-repositories-hold-no-pre-release-above-it.md)
> Date: 2026-12-23

It supersedes in part
[ADR-0157](./0157-until-launch-a-release-is-v0-1-0-dev-n-or-v0-1-0-rc-n-and-no-development-build-takes-those-tags.md)
(§Decision 1, 2 and 4: the three forms) and
[ADR-0376](./0376-each-release-tag-publishes-signed-apt-dnf-and-pacman-repositories-under-garam-on-the-release-storage-built-from-what-they-list-and-checked-before-they-are-signed.md)
(§Decision 2: every release is listed).

## Context

ADR-0157 holds a release to `v0.1.0-dev.N`, `v0.1.0-rc.N` and `v0.1.0`
until launch, and its §Decision 4 leaves the change that follows launch
to widen it. `v0.1.0` is out, so no fix can be released. ADR-0376 lists
every release in one channel, pre-releases included, which was safe
while every pre-release sorted below the one release. A
`0.1.1-dev.1` sorts above `0.1.0`, so a system upgrade would give it to
everybody on the release.

## Decision

1. **A release is `v0.1.N`, and before it `v0.1.N-dev.M` or
   `v0.1.N-rc.M`.** N is zero or a positive integer and M a positive
   one, neither with a leading zero. Every other tag, `v0.2.0` among
   them, publishes nothing. A second minor line is a later decision.
2. **Only the highest `v0.1.N` is latest.** A `-dev.M` or `-rc.M`
   release is a pre-release and not latest. A `v0.1.N` is not latest
   where the repository already holds the tag of a higher one, so the
   workflow checks out the tags.
3. **The apt, dnf and pacman repositories take no pre-release above the
   highest release.** `garam/index.json` and `garam/<version>/` hold it
   as before, where a tester takes it. A pre-release of a number at or
   below a release is listed, and no file already listed is removed.
4. **The operator's tags take the same forms**
   (bot/operator ADR 0130).

## Consequences

- A person on a candidate after launch gets no later candidate by the
  system update and installs it from its file. On a PC registered to a
  repository, the app of a candidate may name the system update for a
  candidate the repository does not list.
- The desktop's own update check needs no change: it compares the
  numbers, and tells a person on a release of releases alone.
- The forms are read from the tagged commit, so a tag placed on a commit
  without this change publishes nothing.

## Rejected alternatives

- **Any `vX.Y.Z`.** A new minor line is a decision about compatibility,
  and a published name cannot be taken back.
- **A second repository channel for pre-releases.** No reader asks for
  one; ADR-0376 left it to a later decision, and it stays there.
