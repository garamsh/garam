# ADR 0361: the `.deb` attaches an AppArmor profile to its own copy of bubblewrap, so the daemon's sandbox can make a user namespace without changing any other program's profile

> Status: accepted
> Date: 2026-12-21

Decided by Theo (2026-12-21, garam#3198), on the install check of
garam#2492 and after the first form of this ADR, which replaced Ubuntu's
profile of `/usr/bin/bwrap`, was refused: a package of garam's must not
weaken the protection of every other user of that program. 0360 is the
last on `dev`; the number was reserved in the issue.

## Context

- Ubuntu 23.10 and later set `kernel.apparmor_restrict_unprivileged_userns=1`.
  A program with no profile of its own that makes a user namespace is
  given the profile `unprivileged_userns`, which denies `setpcap` and
  `net_admin` inside it.
- The host sandbox of garam-bot (ADR 0220) runs bubblewrap once for each
  Bot's workspace and brings the loopback up in the new namespace. Under
  `unprivileged_userns` that fails with
  `bwrap: loopback: Failed RTM_NEWADDR: Operation not permitted`, and the
  Bot never gets a workspace. Seen on Ubuntu 24.04 with garam
  0.1.0-dev.22.
- Ubuntu 26.04 ships `/etc/apparmor.d/bwrap-userns-restrict`, a profile
  named `bwrap` attached to `/usr/bin/bwrap` whose child profile
  `unpriv_bwrap` carries `audit deny capability`, and stacks everything
  bubblewrap starts under it. The same failure follows, and an explicit
  `deny` is not lifted by a `local/` include.
- A second profile for `/usr/bin/bwrap` (`garam-bwrap`), loaded beside
  Ubuntu's, was tried on 26.04 and Ubuntu's applied. Only a profile of the
  same name, which replaces Ubuntu's for every user of the program, made a
  declared Bot log `workspace":true`; Flatpak and every other user of
  `/usr/bin/bwrap` would have run outside `unpriv_bwrap` with it. That
  form is refused.
- AppArmor attaches a profile to the path a program is executed by and
  follows no symbolic link, so a profile can be attached to a path that
  only garam executes.

## Decision

1. **The `.deb` installs `/etc/apparmor.d/garam-bwrap`:** a profile named
   `garam-bwrap` attached to `/usr/lib/garam/bwrap` alone,
   `flags=(unconfined)`, with `userns,` and the include
   `<local/garam-bwrap>`. No profile of `/usr/bin/bwrap` is added, replaced
   or edited. The `.rpm` and the Arch package carry none; their
   distributions do not restrict the namespace.
2. **`/usr/lib/garam/bwrap` is a hard link of `/usr/bin/bwrap`, or a copy
   where the two are on different file systems,** made by the package's
   postinstall. It is made again whenever its content differs from
   `/usr/bin/bwrap`'s, and removed when bubblewrap is gone. A dpkg file
   trigger on `/usr/bin/bwrap` runs the postinstall's refresh after an
   install, upgrade or removal of bubblewrap, so the copy does not stay at
   an old version.
3. **The daemon runs that path.** The daemon takes `--sandbox-bwrap=PATH`,
   naming the bubblewrap program (empty, `bwrap` on `PATH`), and the
   `.deb`'s drop-in for `garam-bot-daemon.service` sets it to
   `/usr/lib/garam/bwrap` through `DAEMON_SANDBOX_FLAGS`.
4. **The package's postinstall loads the profile** with `apparmor_parser
   -r` where AppArmor is enabled. A removal unloads it and deletes the
   copy; a purge deletes the profile's file.

## Consequences

- A Bot of the class `standard` gets its workspace on Ubuntu 24.04 and
  26.04 with no manual step, and every other user of `/usr/bin/bwrap`
  stays under whatever profile Ubuntu gives it.
- The copy is a file the package makes outside its file list, so the
  package's removal and the trigger keep it; a copy left by a failed
  removal is harmless, since no profile of `/usr/bin/bwrap` refers to it
  and only garam executes it.
- The garam sandbox's own limits are the host sandbox's, bubblewrap's
  mounts and Landlock (ADR 0220), as before; the profile adds none.
- A person naming another program in `--sandbox-bwrap` gets the profile of
  that path, which is Ubuntu's rule for it.

## Rejected

- **A profile named `bwrap`, replacing Ubuntu's:** it works, and takes
  `unpriv_bwrap` away from Flatpak and every other user of the program
  while garam is installed.
- **A `local/` include in Ubuntu's profile:** its `deny capability` is
  explicit and cannot be lifted by an include.
- **A profile of another name on `/usr/bin/bwrap`:** tried on 26.04; the
  one of Ubuntu's applied.
- **A profile on the daemon's binary:** the `bwrap` it starts attaches to
  the profile of its own path, not its parent's.
- **A symbolic link:** AppArmor follows it and attaches to the target.

## Signs the decision was wrong

- A hard link or copy that AppArmor does not attach `garam-bwrap` to, found
  by a Bot with no workspace after an install.
- A bubblewrap upgrade that leaves the copy at the old version, which the
  trigger should have refreshed.
- An Ubuntu release whose own profile lets a program not its own bring the
  loopback up, which would let this profile go.
