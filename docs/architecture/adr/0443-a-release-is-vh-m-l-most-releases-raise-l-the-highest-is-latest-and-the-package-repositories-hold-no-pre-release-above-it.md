# ADR 0443: A release is `vH.M.L`, most releases raise `L`, the highest is latest, and the package repositories hold no pre-release above it

> Status: accepted; built in `tooling/release-version.sh`,
> `tooling/release-order.sh`, `tooling/release-index.mjs` and
> `.github/workflows/release.yml`
> Date: 2026-12-26

It supersedes
[ADR-0399](./0399-after-launch-a-release-is-v0-1-n-only-the-highest-is-latest-and-the-package-repositories-hold-no-pre-release-above-it.md),
whose decisions 2 and 3 it keeps for every release number.

## Context

ADR-0399 holds a release to `v0.1.N` and leaves a second minor line to a
later decision. A change that moves to `0.2.0` cannot be released, nor
rehearsed as `v0.2.0-dev.1`, while every other tag is refused.

## Decision

1. **A release is `vH.M.L`, and before it `vH.M.L-dev.N` or
   `vH.M.L-rc.N`.** H, M and L are zero or a positive integer and N a
   positive one, none with a leading zero. Every other tag publishes
   nothing.
2. **Most releases raise L.** A new feature is L, and so is a change to
   one part's compatibility that its callers have to follow. M is raised
   only for a decisive, broad change to the product's direction or
   structure, and L starts at 0 with it. H is raised where what exists
   is replaced altogether. Where it is unclear, it is L. A person picks
   the number; no program judges it.
3. **Only the highest `vH.M.L` is latest**, the three numbers compared
   as numbers. A `-dev.N` or `-rc.N` release is a pre-release and not
   latest.
4. **The apt, dnf and pacman repositories take no pre-release above the
   highest release.** `garam/index.json` and `garam/<version>/` hold it
   as before. A pre-release of a number at or below a release is listed,
   and no file already listed is removed.
5. **`garam/index.json` lists the highest version first**, whichever
   release was published last.
6. **The operator's tags take the same forms** (bot/operator ADR 0133).

Tags already placed stay as they are.

## Consequences

- From `0.1.N` a `0.2.0` is offered by the desktop's update check and by
  a system update. A person on a release is told of releases alone, so
  `0.2.0-dev.1` reaches a PC on a pre-release only.
- A mistyped tag in one of the forms publishes a name that cannot be
  taken back, where ADR-0399 refused it.

## Rejected alternatives

- **Opening `0.2.N` alone.** The next minor line would be refused the
  same way and need the same change.
