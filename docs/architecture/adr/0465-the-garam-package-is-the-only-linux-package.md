# ADR 0465: The `garam` package is the only Linux package

> Status: accepted
> Date: 2026-12-28

Supersedes
[ADR-0212](./0212-the-desktop-packages-recommend-the-daemons-and-the-connectors-packages-and-do-not-depend-on-them.md),
the artifacts of
[ADR-0202](./0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md)
decision 8 and of
[ADR-0216](./0216-the-desktop-apps-linux-artifacts-include-an-arch-package.md),
and decision 2 of
[ADR-0217](./0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md).

## Context

Beside the `garam` package the repository built a `garam-desktop`
package in three formats, an AppImage and a `garam-bot-daemon` package,
each with its own files, hooks and install tests. None was published: a
release tag uploads the `garam` package alone
([ADR-0231](./0231-releases-are-published-on-garam-sh-from-a-release-storage-that-ci-writes-and-the-site-lists.md)).

## Decision

1. The `garam` package, as `.deb`, `.rpm` and Arch, is the only Linux
   package of the desktop app and the daemon. The `garam-desktop` and
   `garam-bot-daemon` packages and the AppImage are not built, and their
   files, hooks and tests are deleted.
2. The `garam` package keeps replacing and conflicting with
   `garam-desktop`, `garam-bot-daemon` and `garam-connector`, so a
   computer that holds a build of an earlier commit moves to it.
3. The Arch package keeps the epoch of 0 ADR-0216 decided.

## Consequences

- A computer without a desktop installs the `garam` package, with the
  app and the libraries it links, to run the daemon.
- The daemon has no package for an architecture other than x86-64.
- A distribution that takes none of the three formats has no artifact.
- The operator's image and chart are not packages and are unchanged.

## Signs the decision was wrong

- A person asks for the daemon on a server or an arm64 computer and the
  `garam` package cannot serve them.
- People on another distribution ask for the AppImage.
