# ADR 0507: On Windows garam's programs run from the release's verified image, which the app puts into the distribution

> Status: accepted, not built; supersedes in part, on Windows,
> [ADR-0477](./0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)
> (decision 5, the daemon's files as a folder for each version on the
> work's disk, and decision 9, an update that takes the runners over)
> Date: 2027-01-02

## Context

[ADR-0501](./0501-on-macos-garams-programs-run-from-a-verified-read-only-disk-of-their-releases.md)
has garam's programs run on macOS from a read-only image of the app's
release, and leaves Windows to the work that builds it. A WSL 2
distribution is one disk, which WSL makes and any program of the person's
can write as root (ADR-0477 decision 42), and another disk needs an
administrator.

## Decision

1. **The programs are the same image as a Mac's,** of the daemon, its
   adapters, `sluice` and the bridge, made for x86-64 by the release of
   the app, with a signed list of the same members. The list of x86-64 is
   `linux-programs-amd64.json`; that of arm64 keeps its name. The image
   holds garam's own programs alone, and no engine
   ([ADR-0502](./0502-on-macos-the-daemon-fetches-each-engine-from-its-maker-when-the-person-asks-by-a-list-garams-release-carries.md)).
   The image of x86-64 is compressed with gzip: the kernel of WSL, which
   mounts it, reads no zstd from a squashfs.
2. **The app puts in the bytes that it checked.** It holds the list to
   the packages key and the image to the list, and gives those same
   bytes to root in the distribution, over the standard input of
   `wsl.exe`, which keeps them as a file.
3. **Root holds the file to the list again at each start,** by the
   SHA-256 the app gives it from the list it checked. Where they differ
   nothing is mounted and the app puts the image in again. What is mounted
   is what was hashed: root hashes one read-only device over the file and
   mounts that device. It is mounted read-only, without setuid files and
   devices. The account that bots run
   as writes neither the file nor what is mounted.
4. **The units and the update are a Mac's** (ADR-0501 decisions 4 and
   5): the Linux starts again with the new image when no bot works, the
   image before is kept and is started where the new daemon does not
   answer, and no runner is carried over. The app attaches the image of
   its own release, or the one it recorded as the image before where the
   new daemon does not answer, and no other of an older release.

## Consequences

- One layout of programs, one set of units and one way of updating them
  serve both systems.
- A release has an x86-64 image and list more, and the PC keeps two
  images, in the distribution's disk and, as downloaded, beside it.
- The check of each start is against a change that was not made by
  someone who can be root in the distribution, who can as well change
  the system that runs the check.

Not decided: how an engine comes to the Linux of a Windows PC. ADR-0502
decides it for macOS alone, and the daemon on Linux fetches none.

## Signs the decision was wrong

- Reading the whole image at each start is a delay people notice.

## Rejected alternatives

- **A folder for each version on the work's disk,** as ADR-0477 has it:
  an update of its own kind on Windows, and the bridge added to the
  release's archive.
- **The image opened through its dm-verity root hash,** which the list
  has: it would refuse a block that is changed after the check of the
  start, which only root in the distribution can do, who can as well
  mount the image without it. It also asks of Microsoft's kernel a part
  that garam does not choose.
- **The programs in the system's file system,** which a release of the
  app would then have to wait for, as ADR-0501 rejects.

## Errata

- 2027-01-02 — §Consequences leaves undecided how an engine comes to the
  Linux of a Windows PC. Its daemon takes the same `--engines-dir` as a
  Mac's, so engines come by
  [ADR-0502](./0502-on-macos-the-daemon-fetches-each-engine-from-its-maker-when-the-person-asks-by-a-list-garams-release-carries.md):
  the daemon fetches one from its maker and checks it after the person
  asked, and none before.
