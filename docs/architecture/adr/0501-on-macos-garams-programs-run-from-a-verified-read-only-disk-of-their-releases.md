# ADR 0501: On macOS garam's programs run from a verified read-only disk of their release's

> Status: accepted, not built; supersedes in part, on macOS,
> [ADR-0477](./0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)
> (decisions 5 and 6, the daemon's files on the work's disk, and
> decision 9, an update that takes the runners over)
> Date: 2027-01-01

## Context

ADR-0477 puts the daemon, its adapters and `sluice` on the disk of the
work, checked by the system before one of them runs. That disk is
written by the Linux, and on the PC any program of the person's can
change its file. Holding programs there to a list takes a check of its
own, and moving them there from elsewhere leaves a state in which the
move was cut off. The system is already a disk that the Linux checks
block by block as it reads it.

## Decision

1. **The programs are a disk of their own.** On macOS the daemon, its
   adapters, `sluice` and the bridge are a read-only image with its
   dm-verity hashes, made for arm64 by the release of the app. They run
   from it and are not copied to the disk of the work.
2. **Their release names them.** The image and a list of its size, its
   SHA-256 and its root hash stand among the release's files, the list
   signed by the packages key. The system's list does not name them,
   and the app does not carry them: it downloads them with the system
   when bots are set up, and the size it says includes them.
3. **They are opened by that root hash alone.** At each start the holder
   holds the image it has open to the list and gives the root hash on
   the kernel's command line. The initial RAM disk opens the image after
   the system, by the disk's virtio identifier `garam-programs`, and
   mounts it without setuid files and devices. Without the hash or the
   disk, or where they do not match, nothing of the Linux starts, and
   the app says why. A block that does not match later stops the
   machine, as one of the system does.
4. **The image is of the app's own release.** A new app fetches and
   checks the new image first and starts the Linux again with it when no
   bot works, as for a system (ADR-0477 decision 10). The person can
   start it again sooner. Where the new daemon does not answer, the
   image before is started again, so the app keeps both.
5. **No runner is carried over an update.** The Linux starts again, so
   ADR-0477 decision 9 says nothing on macOS. Until it does, the new app
   runs beside the daemon and gateway of the release before, and what
   holds between releases holds there.

Windows is unchanged: part 6 decides it.

## Consequences

- An update of the app ends what the bots are doing, or waits for them
  to end.
- A release has one more file to download on a Mac, and the Mac keeps
  two of them. Measured for x86-64 the image is 28.7 MB; the arm64 one
  is not measured.
- The system and the programs change apart: a weekly system needs no
  new app, and a new app no new system unless its units need one.

## Signs the decision was wrong

- People keep the Linux of an old release for weeks because their bots
  never rest.
- A unit of the system has to change with almost every release of the
  programs.

## Rejected alternatives

- **The programs on the disk of the work**, as ADR-0477 has them: a
  check of their own, and a move that can be cut off.
- **The programs in the system's image.** A release of the app would
  then wait for a system, and a system's list would name what an app
  built.
- **The image inside the app.** Every Mac would carry it, whether or
  not bots are set up on it.
