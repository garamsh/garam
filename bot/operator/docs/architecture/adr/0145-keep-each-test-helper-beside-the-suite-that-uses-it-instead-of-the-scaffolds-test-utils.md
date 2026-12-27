# ADR 0145: Keep each test helper beside the suite that uses it, instead of the scaffold's test/utils

> Status: accepted
> Date: 2026-12-27

Append-only: once merged, the body below is not rewritten. A fact later found wrong is corrected in an appended note, not edited out; a revised decision is a new ADR that supersedes this one.

## Context

ADR-0001 keeps the scaffold's layout as it is, `test/utils/` included, although that name says nothing of what the folder holds. Its helpers each have known users: most serve the Kind suite alone, and the Kind cluster check serves the Kind suites. This record supersedes ADR-0001 for `test/utils/` only; the rest of it stands.

## Decision

`test/utils/` is not kept: a helper the Kind suite alone uses is in `test/e2e`, and the cluster check the suites share is in `test/kindcluster`.

## Consequences

Easier: a helper is read beside what uses it, and a folder is named for what it holds.

Harder: `kubebuilder create webhook` still writes calls into `test/e2e/e2e_test.go` that expect `test/utils`; by hand, drop the `utils.` prefix from them and delete any `test/utils` file or import it brought back.

## Signs the decision was wrong

The CLI starts writing into `test/utils/` in ways a prefix removal does not fix, or an upgrade of the scaffold is held up by the files it expects there.
