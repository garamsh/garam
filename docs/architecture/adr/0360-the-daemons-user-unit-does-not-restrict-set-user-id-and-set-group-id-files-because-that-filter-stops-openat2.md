# ADR 0360: the daemon's user unit does not restrict set-user-ID and set-group-ID files, because that filter stops openat2

> Status: accepted
> Date: 2026-12-21

Decided by Theo (2026-12-21, garam#3197), on the install check of
garam#2492. 0359 is the last on `dev`; no open pull request holds 0360.
Supersedes the one item of garam-bot ADR 0100's Built section that names
`RestrictSUIDSGID` among the unit's hardening; the rest of ADR 0100, the
daemon being the signed-in person's own service with the hardening that
needs no privilege, stands.

## Context

- `garam-bot-daemon.service` set `RestrictSUIDSGID=yes`. Under it
  systemd answers `openat2` with `ENOSYS` (`Function not implemented`)
  for every process of the service: the probe `systemd-run --user
  -p RestrictSUIDSGID=yes` of an `openat2` call returns `-1 ENOSYS` on
  systemd 255, 257, 259 and 262, and a descriptor without the property.
- Two things the host sandbox needs call `openat2`: the file helper that
  reads and writes a workspace's files (`pkg/guestfile`, which refuses
  to fall back to `openat`, FILE-3), and bubblewrap 0.12 and 0.13, the
  versions of Debian 13 and Arch, which open `/` with it.
- On the clean cloud images of garam#2492 with garam 0.1.0-dev.22:
  Ubuntu 24.04, Fedora 45 and Rocky 10.3 logged `the connector refused
  files: 422 unsupported` for every Bot's workspace, and Debian 13 and
  Arch logged `the host sandbox is not linked ... bwrap: Can't open
  source /: Function not implemented`.
  With a drop-in `RestrictSUIDSGID=no` the failure was gone on Ubuntu
  24.04, Debian 13, Fedora 45, Arch and Ubuntu 26.04.

## Decision

1. **The unit drops `RestrictSUIDSGID=yes` and keeps every other line of
   its hardening:** `NoNewPrivileges`, the system call, address family
   and namespace filters, `RestrictRealtime` and `LockPersonality`.
2. **No other line is loosened.** The daemon linked its host sandbox on
   the images above with only this line removed, and it is the one line
   the probe showed to stop `openat2`.

## Consequences

- A Bot of the class `standard` gets its workspace on the five
  distributions above with no drop-in.
- A process of the daemon can create a file with the set-user-ID bit
  set. `NoNewPrivileges` still keeps it from gaining privilege by
  running one, and the person's own account is the only one the daemon
  can write as, so the bit gives it nothing beyond what that account
  already has.
- A later `Restrict*` line, or a systemd that implements one by
  rejecting `openat2`, is checked against the same probe before it
  ships; the package tests read the unit for the line removed here.

## Signs the decision was wrong

- A systemd that implements `RestrictSUIDSGID` without answering
  `openat2` with `ENOSYS`, which would let the line return.
- A report of a set-user-ID file made by a Bot's harness outside its
  workspace, which the sandbox's mounts should have made impossible.
