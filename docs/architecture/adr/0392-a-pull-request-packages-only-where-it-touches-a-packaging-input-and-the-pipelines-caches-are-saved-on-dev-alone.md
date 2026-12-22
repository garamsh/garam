# ADR 0392: A pull request packages only where it touches a packaging input, and the pipeline's caches are saved on dev alone

> Status: accepted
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

1. **A pull request into `dev` or a `goal/**` branch runs
   `desktop-package` and `bundle-package` only when it changes a
   packaging input**: a file that decides what a package holds or how it
   installs. `tooling/ci/affected.sh` names them and prints which one it
   found. Source files are not one. Each module's gate compiles them.
2. **A promotion into `main` runs both**, whatever it changed, as it
   runs every module.
3. **Caches are saved by runs of `dev` alone**
   (`.github/workflows/cache.yml`). The jobs of a pull request restore
   them and save nothing. `tooling/ci/cache-key.sh` names each cache's
   folders and keys for both.
4. **A package download on a runner is bounded.** `apt` ends a download
   that does not finish in 4 minutes and resumes it, and `dnf` leaves a
   mirror that stays under 500 kB/s.

## Consequences

- A source change that breaks only the production build or an install
  is found at the promotion, not on its own pull request. The fix then
  goes through `dev` (`docs/convention/git.md` §Promotion).
- `dev` runs the whole build once for each dependency set and day, on
  GitHub-hosted runners.
- A pull request that moves a dependency restores the newest cache and
  downloads what is new on each of its runs until it lands.
