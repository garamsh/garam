# ADR 0359: the garam package enables the daemon's user service for every account on install and disables it on removal

> Status: accepted
> Date: 2026-12-20

Decided by sauce (2026-12-20, B12 of garam#3189). 0358 is the last on
`dev`; no open pull request holds 0359. Supersedes the sentence of
garam-bot ADR 0100 decision 1 that has the desktop app enable the
service and the package enable it "for nobody", and the part of
[ADR-0217](./0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md)
that leaves the daemon's enabling to the app; the rest of garam-bot ADR
0100, the daemon being the signed-in person's own service, stands.

## Context

The daemon is each person's own `systemd --user` service (garam-bot ADR
0100). The package installs its unit and enables it for nobody, so the
desktop app runs `systemctl --user enable --now` on first use. That
makes the first screen of the app about a service the person did not
ask to think about. Decision B12 has the service on from the install
and leaves the app Claude's login and the first bot.

## Decision

1. **A first install of `garam` enables `garam-bot-daemon.service` for
   every account** with `systemctl --global enable`, in the `.deb`'s
   and the `.rpm`'s post-install script and in the Arch package's
   `post_install`. The link is under `/etc/systemd/user/`; the command
   needs no running systemd, so an install in a container writes it too.
2. **A removal disables it for every account** with
   `systemctl --global disable`, in the pre-remove script of each
   format, beside the stop of the daemon of each person signed in.
3. **An upgrade does not enable it again.** An administrator who ran
   `systemctl --global disable` keeps that choice; a person who does not
   want the daemon runs `systemctl --user mask garam-bot-daemon.service`.
4. **The package does not start it in a session already open.** The unit
   is wanted by `default.target`, which a user manager reaches at its
   start, so the daemon runs from the person's next login. Starting it
   in the sessions open at install would mean reaching into each
   person's manager with `--machine=<person>@`, which neither
   `deb-systemd-helper` nor rpm's `%systemd_user_post` does; the
   packages keep that for an upgrade's restart of a daemon already
   running.
5. **The desktop app's own start stays** for the case where the service
   is off (a masked or an upgraded install); the app's wording is the
   desktop's, not this decision's.

## Consequences

- A PC with the package has the daemon at the next login with no
  command and no app.
- The separate `garam-bot-daemon` and `garam-desktop` packages are not
  changed: a headless install keeps enabling nothing.
- The package tests assert the link after a first install and its
  absence after a removal in Debian, Fedora and Arch containers.

## Rejected

- **A user preset (`/usr/lib/systemd/user-preset/`).** A preset applies
  only where something runs `systemctl preset`, which Debian's helper
  does not for user units, so the result would differ by distribution.
- **A symlink shipped in the package.** It would be on with no script,
  but an administrator's `--global disable` would then edit a
  package-owned file.

## Signs the decision was wrong

- People mask the service on a PC they installed the package on, because
  they did not want a daemon running.
- A distribution's package manager removes `/etc/systemd/user` links
  itself, leaving the pre-remove step with nothing to do.
