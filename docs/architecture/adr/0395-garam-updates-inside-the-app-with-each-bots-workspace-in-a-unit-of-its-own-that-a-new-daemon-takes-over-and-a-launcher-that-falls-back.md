# ADR 0395: garam updates inside the app, with each bot's workspace in a unit of its own that a new daemon takes over, and a launcher that falls back

> Status: accepted, not built; supersedes decision 10 of [ADR-0376](./0376-each-release-tag-publishes-signed-apt-dnf-and-pacman-repositories-under-garam-on-the-release-storage-built-from-what-they-list-and-checked-before-they-are-signed.md) in part
> Date: 2026-12-22

The owner asked on 2026-12-22 for an update pressed in the app that
takes the newest version with no break in the work. The number was
reserved by the PM. The finished shape is in
[desktop-update.md](../desktop-update.md); this record holds the choices
and what they rest on. The code read is garam's at
47a07f865574a70b9e7dcfcc0c86ed80b5e74549.

## Context

- The app only says a newer version exists
  (`garam-desktop/internal/app/update.go`). `packaging/postinstall.sh`
  restarts each person's daemon at an upgrade.
- A restart of the daemon ends every bot's work: a sandbox is the
  daemon's child with a parent-death signal, bubblewrap runs with
  `--die-with-parent`, and systemd ends the daemon's control group.
- The answer being written is not in the daemon. The adapter in the
  sandbox numbers and keeps a session's events and knows the tasks it
  was given, and the bot's inbox is on disk. What is in the daemon is
  the sandbox's life and its way out to the network.
- The app is a window and the hub in one process. The hub answers the
  bots' tools and runs `sluice`, through which a bot reaches a model
  with an API key.
- Ubuntu 23.10 and later refuse a user namespace to a program no
  AppArmor profile names, and garam's two profiles name paths in `/usr`.
- Orca (stablyai/orca at bfd37b4fd9cd63f8991ef011d953b285177e2da8, MIT)
  replaces only its window: terminals belong to a daemon of their own
  that runs from a copy kept per version, and it holds back a version
  whose daemon protocol is lower. Its one-button install is for the
  AppImage; a `.deb` or `.rpm` is installed by hand. The way is taken
  here and no code is.

## Decision

1. **Each bot's workspace is run by a runner in a systemd user unit of
   its own,** which holds the sandbox and the egress proxy. A bot's
   browser has one of its own, which holds the browser's pipe. A new
   daemon connects to them and a new host child reads the answer from
   its first event.
2. **The runner ends itself two minutes after it lost its daemon,** and
   its unit carries the daemon's hardening. These and the unit's control
   group take the place of the parent-death signal between the daemon
   and a sandbox; inside the runner the signal stays.
3. **The runner's protocol is numbered, and a daemon speaks its own
   number and the one before.** Three calls are the same in every
   number, so that a daemon put back can keep a newer runner alive until
   its task ends. A runner the new daemon could not speak to makes the
   update wait until that bot's task has ended. There is one daemon at a
   time.
4. **Versions lie side by side in the person's data folder, and a
   launcher at the paths the package has now runs the newer of the
   package's and the one the person turned on.** A version downloaded
   and not turned on is never run. The launcher checks the signature and
   every file at each start, and refuses a version below the highest
   that ran. The package keeps the launcher, the units, the profiles and
   one whole version.
5. **A new version is on trial for ten minutes of running, and its
   second bad end brings the version before back.** This holds for a
   version from the button and one from the package manager. At a press
   the app has 20 seconds to confirm while the old process waits.
6. **The launcher alone copies the data before a version's first start
   and puts it back.** Once the new version was ready the data stays
   where the version before can read it, which a change of form over two
   releases makes the rule. Where a package skipped a release, the copy
   is put back and what was written since is kept aside, unmerged.
7. **What is downloaded is named by a manifest signed with the packages
   key,** with its product, architecture and the oldest version it may
   follow. An urgent release shows its reason and waits for the owner's
   press like any other.
8. **`sluice` runs under a keeper in a unit of its own** and outlives
   the app's replacement, not the app's quitting.
9. **A password is asked for only when the numbered system part
   changes,** and the prompt says what. The signing key is of that part,
   and a new one goes out six months before the old one expires.
10. **A PC that takes garam from a repository has the button too.** This
    supersedes
    [ADR-0376](./0376-each-release-tag-publishes-signed-apt-dnf-and-pacman-repositories-under-garam-on-the-release-storage-built-from-what-they-list-and-checked-before-they-are-signed.md)
    decision 10 in part: that PC's notice names the system update alone
    only where an administrator turned in-app updates off. The system
    update goes on working, the newer of the two runs, and neither ends
    a working bot.
11. **Moving to this design cuts the bots once.**

## What was tried

On 2026-12-22 and 23, with a stand-in program of a launcher, a daemon, a
runner and a guest in place of garam's, in virtual machines of a stock
cloud image. Three versions of it were laid side by side; the third
never reports that it is ready. One guest wrote an answer drawn from a
local server through the runner's socket, the other ran a shell command,
each 300 lines over 30 seconds. No garam program was changed or run, and
the window's own change was not tried.

- **The work goes on.** On Ubuntu 24.04.5 (kernel 6.8.0-155, systemd
  255, bubblewrap 0.9.0), Ubuntu 26.04.1 (kernel 7.0.0-48, systemd 259,
  bubblewrap 0.11.1) and Fedora 45 (kernel 7.2.11, systemd 262,
  bubblewrap 0.13.1, SELinux enforcing) the daemon was restarted from
  version 1 to 2 in 24, 30 and 31 ms, then to the broken 3, which
  systemd timed out twice before the launcher went back to 2. Both
  runners kept their process through all of it, and both guests' 300
  lines arrived once each and in order.
- **The lease must be longer than the way back.** An earlier run gave
  the runner a lease of 8 seconds against 12 for the way back, and both
  runners ended in between. Two starts of 30 seconds and the pauses
  between them fit in the two minutes decided here.
- **Nothing is left behind.** After `kill -9` of a runner no process of
  its sandbox was left. With the daemon stopped, the runner ended at the
  end of its lease and left none.
- **The runner works under the daemon's hardening.** bubblewrap started
  in a unit with `NoNewPrivileges`, `RestrictNamespaces`, the
  system-call filter and the rest.
- **AppArmor.** With the restriction on, in both releases of Ubuntu, a
  program in the person's folder could not mount in a user namespace,
  from a shell or a unit. Started by a launcher at a path in `/usr` that
  a profile names, it could, and carried the launcher's label.
- **SELinux.** On that Fedora the program in the person's folder, typed
  `data_home_t`, started from a shell and from a unit, and mounted in a
  user namespace.
- **A folder mounted `noexec`** refuses the program with "Permission
  denied", which the launcher can tell and answer with the package's own
  version.
- **The copy kept at a package upgrade.** A pre-install script that
  hard-links the installed folder to a second name left version 1 there
  and version 2 installed with `dpkg` on Debian 13, `rpm` on Fedora 44
  and `pacman` on Arch Linux, in containers.
- **Sizes.** The app, daemon, adapters and `sluice` of 0.1.0-pre.3 are
  131 MB unpacked and 49.5 MB under `zstd -19`. Hashing them all took
  0.07 seconds with the files already in memory.
- **Not tried:** Debian 13 and Arch Linux as running systems, two
  windows of the app at once, `sluice` under its keeper, and a system
  that is suspended in the middle. The checks in
  [desktop-update.md](../desktop-update.md) §How it is verified cover
  the distributions and the parts once they are built.

## Consequences

- The window, the daemon and each bot's workspace are replaced at three
  different moments, so each pair must work across one version. That is
  a test every release owes.
- A bot may work for up to two minutes with no daemon, under the rules
  last in force. Until now it stopped at once. A stop pressed in that
  time takes effect when a daemon is back or the time is up. The owner's
  way to stop at once is `systemctl --user stop
  garam-bot-daemon.service` and then `systemctl --user stop
  garam-bots.slice`: a daemon that runs starts the bots again.
- A bot may go on running the version before for the length of its task,
  and new runners do for the trial's ten minutes, so a fix to the
  sandbox reaches a bot late, an urgent one too. The app names the bots
  still on the version before, and the owner can stop them.
- The launcher's check keeps out what was damaged, changed by the server
  or older. It does not hold against code that runs as the person, which
  can change a file after the check, and a bot is kept out by its
  sandbox and not by the check.
- A release server that was broken into can hide a release or offer one
  that is newer than the installed one and not the newest. The app
  cannot tell.
- A version undone after the package skipped a release leaves up to ten
  minutes of writing in a folder aside.
- A person without an administrator's password can update garam for
  themselves. An administrator can turn that off, and the PC then runs
  the package's version alone.
- Two versions take some 260 MB in each person's folder.
- Stopping the daemon's unit by hand stops the bots two minutes later.
- Putting back a package from before this design ends the bots' tasks,
  since its daemon would start each bot again beside the one at work.
- The AppImage of the app alone is not updated this way: it carries no
  daemon.

## Rejected

- **Wait until every bot is idle, then restart everything.** A long task
  holds the update for hours, and an upgrade from a terminal does not
  wait at all.
- **Two daemons, the old one finishing its work.** Both would write the
  place's state, the message records and one socket. Waiting for the one
  bot that cannot be taken over costs less and is rare, since an idle
  bot moves to the new version by itself.
- **`KillMode=process` and no unit per bot.** The sandboxes would stay
  in the daemon's control group with nothing to end them, and systemd's
  manual advises against it.
- **Passing the sandbox's descriptors to the new daemon by exec.** It
  works for a planned change alone: a daemon that crashes, or one the
  package manager restarts, still ends the bots.
- **The hub split from the window into a third long-lived process.** The
  hub's calls can be held for the seconds it is away, so the split buys
  nothing here.
- **An AppArmor profile naming the versions' folder in a home.** A
  person can move their data folder, which the profile would have to
  follow, and any file put there would gain what Ubuntu withholds with
  no version around it. The launcher's label reaches the same programs
  without it.
- **An urgent release that ends the running tasks.** The owner's work is
  the owner's to stop.
- **The newest version on disk run as soon as it is there.** A daemon's
  restart would then update without the press and without the copy of
  the data.
- **The package manager run by the app for every update.** It asks for a
  password each time and keeps no version to go back to.
- **An AppImage of everything, as Orca's button needs.** garam's units,
  profiles and polkit actions need a package, and an AppImage has none.

## Signs the decision was wrong

- Tasks end at an update though the runner's process went on, which
  would put the break in the host child or the adapter and not in the
  sandbox.
- Runners are found with no daemon and more than two minutes old.
- Versions are undone that were good, because a PC lost power or was
  slow twice in ten minutes.
- Updates often wait for a bot that cannot be taken over, which would
  mean the protocol's number is raised too freely.
- The system part's number is raised in most releases, so the password
  is asked for as often as before.
- A distribution ends the inheritance of a profile across exec, and the
  app in the person's folder no longer starts.
