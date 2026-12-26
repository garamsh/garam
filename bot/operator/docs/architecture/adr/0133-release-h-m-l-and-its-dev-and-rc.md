# ADR 0133: Release H.M.L and its -dev.N and -rc.N

> Status: accepted
> Date: 2026-12-26

Append-only: once merged, the body below is not rewritten. A fact later found wrong is corrected in an appended note, not edited out; a revised decision is a new ADR that supersedes this one.

## Context

[ADR 0130](0130-release-v0-1-n-and-its-dev-and-rc-after-launch.md) holds a release to `0.1.N`, `0.1.N-dev.M` and `0.1.N-rc.M`, so a second minor line cannot be released or rehearsed. garam's root ADR-0443 takes the wider forms for garam's own tags.

## Decision

A release is `H.M.L`, and before it `H.M.L-dev.N` or `H.M.L-rc.N`. H, M and L are zero or a positive integer and N a positive one, none with a leading zero. Every other version stays refused. Which number a release raises is garam's ADR-0443: most raise L. It supersedes ADR 0130. One program still decides the form, the git tag is the version after `bot/operator/v`, and where a tag may be placed is unchanged. Tags already placed stay.

## Consequences

- The connector chart, the images and the release notes take the version as they did; Helm orders these versions as semver does.
- A mistyped tag in one of the forms publishes a name the immutable registry keeps, where ADR 0130 refused it.

## Rejected alternatives

- **Opening `0.2.N` alone.** The next minor line would be refused the same way.
