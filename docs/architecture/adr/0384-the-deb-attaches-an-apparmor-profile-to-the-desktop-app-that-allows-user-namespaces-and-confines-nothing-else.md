# ADR 0384: the `.deb` attaches an AppArmor profile to the desktop app that allows user namespaces and confines nothing else

> Status: accepted
> Date: 2026-12-22

Decided in garam#3312, part A, on a fresh-VM trial for garam#2492.
Extends ADR-0361, which stands: its profile and its copy of bubblewrap
are the daemon's, and this one is the app's. The number was reserved in
the issue.

## Context

- Ubuntu 23.10 and later set `kernel.apparmor_restrict_unprivileged_userns=1`.
- The app's WebKitGTK starts `/usr/bin/bwrap` for its own sandbox. On
  Ubuntu 24.04 the app stopped as it opened, with
  `bwrap: setting up uid map: Permission denied` and
  `Failed to fully launch dbus-proxy`.
- ADR-0361's profile is attached to `/usr/lib/garam/bwrap`, which the
  daemon runs and WebKitGTK does not.
- With the sysctl at 0, or with a trial profile giving the app `userns`,
  the app started.

## Decision

1. **The `.deb` installs `/etc/apparmor.d/garam-desktop`:** a profile
   named `garam-desktop` attached to `/usr/bin/garam-desktop`,
   `flags=(unconfined)`, with `userns,` and the include
   `<local/garam-desktop>`, as Ubuntu does for web browsers. No other
   program's profile and no sysctl is changed. The `.rpm` and the Arch
   package carry none.
2. **It is installed, loaded and removed as ADR-0361's profile is:** the
   postinstall loads it where AppArmor is enabled, a load that fails
   leaves the install done, a removal unloads it, and a purge deletes its
   file.
3. **`make package`, which a release runs, fails where the `.deb` lacks
   either profile.**

## Consequences

- The app starts on Ubuntu 24.04 with the restriction on and no manual
  step.
- The profile confines nothing, so the app may make user namespaces as
  may a program it starts that attaches to no profile of its own.
- On Ubuntu 26.04.1 the app stays up without this profile too:
  WebKitGTK's bubblewrap runs under Ubuntu's profile `bwrap`.
- Debian 12's AppArmor 3.0.8 does not parse `abi <abi/4.0>`, in this
  profile or in ADR-0361's. The postinstall ignores a failed load.
- The separate `garam-desktop` `.deb` and the AppImage carry no profile.

## Rejected

- **Turning the sysctl off:** it lifts the restriction for every program
  on the computer.
- **A profile of `/usr/bin/bwrap`:** refused in ADR-0361; it changes what
  every user of the program may do.
- **Turning WebKitGTK's sandbox off:** the web view would run unsandboxed
  on every distribution.
- **Pointing WebKitGTK at garam's copy of bubblewrap:** WebKitGTK takes
  the path of bubblewrap when it is built, not when it runs.

## Signs the decision was wrong

- The installed app stopping as it opens on an Ubuntu release with the
  restriction on.
- An Ubuntu release whose profiles let the app start without this one.
