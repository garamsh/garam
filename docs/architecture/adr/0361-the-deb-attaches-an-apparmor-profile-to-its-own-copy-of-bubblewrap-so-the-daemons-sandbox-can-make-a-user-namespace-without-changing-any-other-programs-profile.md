# ADR 0361: the `.deb` loads an AppArmor profile named `bwrap` that lets bubblewrap make a user namespace and keep its capabilities where the kernel restricts them

> Status: accepted
> Date: 2026-12-21

Decided by Theo (2026-12-21, garam#3198), on the install check of
garam#2492. 0360 is the last on `dev`; the number was reserved in the
issue.

## Context

- Ubuntu 23.10 and later set `kernel.apparmor_restrict_unprivileged_userns=1`.
  A program with no profile of its own that makes a user namespace is
  given the profile `unprivileged_userns`, which denies `setpcap` and
  `net_admin` inside it.
- The host sandbox of garam-bot (ADR 0220) runs `/usr/bin/bwrap` once for
  each Bot's workspace and brings the loopback up in the new namespace.
  Under `unprivileged_userns` that fails with
  `bwrap: loopback: Failed RTM_NEWADDR: Operation not permitted`, and the
  Bot never gets a workspace. Seen on Ubuntu 24.04 with garam
  0.1.0-dev.22.
- Ubuntu 26.04 ships `/etc/apparmor.d/bwrap-userns-restrict`, a profile
  named `bwrap` attached to `/usr/bin/bwrap` whose child profile
  `unpriv_bwrap` carries `audit deny capability`. Everything bwrap starts
  is stacked with it, so the same `RTM_NEWADDR` failure follows. An
  explicit `deny` is not overridden by a later `allow` or a `local/`
  include.
- A profile of another name (`garam-bwrap`) for the same executable, loaded
  beside Ubuntu's, was tried on 26.04: `dmesg` still showed
  `profile="unprivileged_userns"` denying `setpcap` and `net_admin`, and
  bwrap failed as before.
- A profile named `bwrap`, in `/etc/apparmor.d/bwrap` and loaded with
  `apparmor_parser -r`, replaced Ubuntu's. On the 26.04 cloud image a
  declared Bot logged `workspace":true` with it, also after a reboot, and
  `the host sandbox is not linked` with Ubuntu's profile alone. A bare
  `bwrap --unshare-all --ro-bind / / true` succeeds under both, so the
  Bot's workspace is the check, not that command.

## Decision

1. **The `.deb` installs `/etc/apparmor.d/bwrap`:** a profile named
   `bwrap` on `/usr/bin/bwrap`, `flags=(unconfined)`, with `userns,` and
   the include `<local/bwrap>` for a person's additions. The `.rpm` and
   the Arch package do not carry it; their distributions do not restrict
   the namespace.
2. **The package's postinstall loads it** with `apparmor_parser -r`, where
   AppArmor is enabled, and its preremove unloads it on a removal and
   loads Ubuntu's own `bwrap-userns-restrict` again where that file
   exists. A purge deletes the file.
3. **The profile is named `bwrap` on purpose.** Where Ubuntu ships a
   profile of that name, ours replaces it while loaded.

## Consequences

- A Bot of the class `standard` gets its workspace on Ubuntu 24.04 and
  26.04 with no manual step.
- On Ubuntu 26.04, every user of `/usr/bin/bwrap` on the computer, not
  only the daemon, runs outside Ubuntu's `unpriv_bwrap` restriction while
  the package is installed. The profile is `unconfined` apart from
  `userns`, which is what the kernel's own restriction gave a program with
  no profile before 23.10.
- What a Bot's process may touch is still the host sandbox's own: the
  bubblewrap mounts and Landlock (ADR 0220), not AppArmor.
- A removal gives Ubuntu's profile back; the check of the package reads
  the file's name, mode and `userns,`, and a VM check reads that the
  Bot's workspace is refused again after the removal.

## Rejected

- **A profile of another name on the same program:** tried on 26.04, and
  Ubuntu's was the one that applied.
- **A `local/` include in Ubuntu's profile:** its `deny capability` is
  explicit and a local include cannot lift it.
- **A profile on the daemon's binary:** the `bwrap` it starts attaches to
  the profile of `/usr/bin/bwrap`, not to its parent's.
- **A private copy of bwrap under `/usr/lib/garam`:** a second program to
  patch for security, and `apparmor_parser` would still be needed for it.

## Signs the decision was wrong

- An Ubuntu release whose own `bwrap` profile lets the sandbox bring the
  loopback up, which would let the profile go.
- A report of a Bot's workspace reaching beyond its mounts through bwrap,
  or of another program on the computer relying on `unpriv_bwrap`.
