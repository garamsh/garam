# ADR 0130: Release 0.1.N and its -dev.M and -rc.M after launch

> Status: superseded by [ADR 0133](0133-release-h-m-l-and-its-dev-and-rc.md)
> Date: 2026-12-23

Append-only: once merged, the body below is not rewritten. A fact later found wrong is corrected in an appended note, not edited out; a revised decision is a new ADR that supersedes this one.

## Context

[ADR 0081](0081-release-as-0-1-0-dev-n-and-0-1-0-rc-n-until-launch-and-0-1-0-at-launch.md) holds a release to `0.1.0-dev.N`, `0.1.0-rc.N` and `0.1.0` until launch. `bot/operator/v0.1.0` is cut, so the rule's time is over, and `hack/releaseversion` still refuses every fix after it. garam's root ADR-0399 takes the same forms for garam's own tags.

## Decision

A release is `0.1.N`, and before it `0.1.N-dev.M` or `0.1.N-rc.M`. N is zero or a positive integer and M a positive one, neither with a leading zero. `0.2.0` and every other version stay refused. It supersedes ADR 0081 in the version form alone: one program still decides it, the git tag is the version after `bot/operator/v`, and where a tag may be placed is unchanged.

## Consequences

- The connector chart, the images and the release notes take the version as they did; Helm orders these versions as semver does.
- A second minor line is refused until a later decision opens it.

## Rejected alternatives

- **Any `X.Y.Z`.** A new minor line is a decision about compatibility, and the registry is immutable, so a mistyped tag would stay.
