# ADR 0466: A pull request runs every fast gate, and only the slow checks are chosen by path

> Status: accepted; which changes run the slow checks, and where, superseded
> by ADR-0495
> Date: 2026-12-28

## Context

A pull request ran the fast gates of the modules its change could
affect. Choosing them took a graph in shell: the edges of `go.mod` and
of pnpm's `workspace:` dependencies, a hand-written table of the edges
neither declares, and a rule for every file outside a module.

What is short is the number of jobs GitHub runs at once, not the time a
gate takes: a pull request that reached many modules ran one job for the
short ones already. The Go cache `dev` saves holds the results of tests
as well as of builds, and `-count=1` kept every pull request from using
them.

## Decision

1. **Every module's fast gate runs on a pull request.** Three jobs hold
   them: garam-desktop, the screens (`lib/design` and
   `garam-desktop/frontend`), and every other module. A change of
   documents or of `bot/` alone runs none, `bot/api` apart.
2. **Where the slow checks do not run, a Go test takes its result from
   the cache** where its package did not change. A module whose tests
   read a file outside it sets `-count=1` again, the cache not seeing
   that file change. A push to `dev`, a run by hand, a promotion and a
   pull request that runs the slow checks run every test.
3. **Only the slow checks are chosen by path.** Which change runs them
   before the merge is ADR-0460's, unchanged. The phone app's builds are
   reached by the paths it is built from, and the packages' by any file
   that is not a document, a test or test data.

## Consequences

- A module depending on another need not be written down, and a change
  cannot miss a gate for an edge nobody named.
- A pull request that reached one module now runs three jobs for the
  fast gates.
- A test that reads a file outside its module, added to a module that
  does not set `-count=1`, can pass from the cache on a pull request
  after that file changed. The run on `dev` runs it.
- The paths of the phone app's builds are kept by hand.

## Signs the decision was wrong

Pull requests wait longer for a runner than they did, or take more
runner minutes without answering sooner. A test passes on a pull request
and fails on `dev` for a file the cache did not see.
