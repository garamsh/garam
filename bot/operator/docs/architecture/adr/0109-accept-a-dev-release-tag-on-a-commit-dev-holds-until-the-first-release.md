# ADR 0109: Accept a -dev release tag on a commit dev holds, until the first release

> Status: accepted; supersedes in part ADR-0051 decision on where a release tag is placed, for `-dev.N` tags
> Date: 2026-12-12

Append-only: once merged, the body below is not rewritten. A fact later found wrong is corrected in an appended note, not edited out; a revised decision is a new ADR that supersedes this one.

## Context

- ADR 0051 and ADR 0081 make a release a tag on `main`, refused before any credential when its commit is not on `main`.
- `main` is more than a thousand commits behind `dev` (2026-12-12), and the operator's release workflow has never run. The internal check needs images built from current `dev` before the first release, and a promotion of that size is the first release's own step.
- The owner's order is: the check builds from `dev` first, then the first release is a `dev`→`main` promotion followed by `v0.1.0`.

## Decision

1. **A `-dev.N` tag is accepted when its commit is an ancestor of `origin/main` or of `origin/dev`.** An `-rc.N` or final tag is accepted only on a commit `main` holds, as before.
2. **The check is the release workflow's ancestry step.** It admits `origin/dev` only after the version `hack/releasetag` answered ends in `-dev.N`. A test reads the workflow and fails when `origin/dev` is tested before that.
3. **Everything else of ADR 0051 and ADR 0081 stands:** the tag form, the order of steps, the credential after the checks, single-manifest images and the read-back.

## Consequences

- **A `-dev.N` image can name a commit only `dev` holds,** so `-dev` tags no longer prove a gate-passed commit. They stay pre-releases (ADR 0081) and a deployment pins the digest.
- **The boundary is `-dev.N` alone.** `-rc.N` and `0.1.0` keep the promotion as their gate.
- **Tags are create-only,** so N never repeats and a tag on a `dev` commit cannot be reused after a promotion.

## Rejected alternatives

- **Promote `dev` to `main` before the first internal build.** Rejected by the owner's order: the promotion is the first release's step, not a precondition of checking.
- **Admit `dev` for every release form.** Rejected: `-rc.N` and `0.1.0` are the forms the promotion gate exists to protect.
