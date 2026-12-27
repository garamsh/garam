# ADR 0392: A pull request skips packaging only for documents and tests, and the pipeline's caches are saved on dev alone

> Status: accepted; the selection of modules in decision 1 superseded
> by ADR-0466
> Date: 2026-12-22

## Context

The owner asked for a pull request's `ci` and `bot-ci` to take 5 minutes
at the median and 12 at most, and packaging 10 at most, with no check
removed. Over the runs of 2026-12-22 up to 13:30 UTC, `ci` took 8.9
minutes at the median and 30.8 at most.

- The package jobs ran on every change that selected the desktop app, a
  change to one test included, and were the longest jobs of `ci.yml`.
- No Go job restored or saved a cache: `actions/setup-go` looks for
  `go.mod` at the repository root, which holds none, and only warns.
- Every pull request saved its own 296 MB pnpm cache, which no other
  pull request can read, and no run on `dev` saved one, so the
  repository's caches stood at their 10 GB limit and new pull requests
  started with none.
- The package jobs of 18 to 27 minutes spent the difference waiting on
  a Fedora or Ubuntu package mirror.

## Decision

1. **A pull request into `dev` or a `goal/**` branch skips
   `desktop-package` and `bundle-package` only when every file it
   changes is known to reach no package**: a document, a test or test
   data. A file `tooling/ci/affected.sh` does not know as one of those
   runs them, and it prints which file that was.
   Such a file outside every module also runs every module's check,
   unless it is under `bot/`, which has its own workflows.
2. **Every push to `dev` runs both**, with the install and repository
   tests (`.github/workflows/dev-packages.yml`), one run at a time and a
   newer push replacing the one waiting. **A promotion into `main` runs both** too.
3. **Caches are saved by runs of `dev` alone**
   (`.github/workflows/cache.yml`). The jobs of a pull request restore
   them and save nothing. `tooling/ci/cache-key.sh` names each cache's
   folders and keys for both.
4. **A package download on a runner is bounded.** `apt` ends a download
   that does not finish in 4 minutes and resumes it, and `dnf` leaves a
   mirror that stays under 500 kB/s.

## Consequences

- Few pull requests skip packaging: 17 of the 200 commits on `dev`
  before this decision changed only such files. The package jobs'
  time is shortened by the caches and the bounded downloads instead.
- `dev` runs the package jobs once more for each push.
- `dev` runs the whole build once for each dependency set and day, on
  GitHub-hosted runners.
- A pull request that moves a dependency restores the newest cache and
  downloads what is new on each of its runs until it lands.

## Errata

- 2026-12-23 — §Decision names the jobs `desktop-package` and
  `bundle-package`. They are one job, `packages`, since then, running
  the same checks over one build. When it runs is unchanged.
