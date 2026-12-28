# The daemon on Linux

This file governs how a person installs, configures, runs and removes `garam-bot daemon` from the `garam` package. How the daemon behaves is [runtime.md](../architecture/runtime.md) §A host of several Bots.

The daemon has no package of its own: the `garam` package carries it with the desktop app ([garam ADR-0465](../../../docs/architecture/adr/0465-the-garam-package-is-the-only-linux-package.md)), for x86-64, on a machine with systemd. No image is published.

## What the package installs for the daemon

| Path | What it is |
|---|---|
| `/usr/bin/garam-bot` | A launcher, which starts the binary of the version it picks ([garam desktop-update.md](../../../docs/architecture/desktop-update.md)) |
| `/usr/lib/garam/garam-bot` | The binary |
| `/usr/lib/garam/claude-adapter` | The `claude-code` adapter each host sandbox workspace starts |
| `/usr/lib/garam/acp-adapter` | The adapter of the `codex`, `opencode` and `antigravity` harnesses, started with the harness's name |
| `/usr/lib/systemd/user/garam-bot-daemon.service` | The user unit, `garam-bot-daemon.service`, each person's own |
| `/usr/lib/systemd/user/garam-bot-runner@.service` | The user unit of one Bot's workspace, which the daemon starts and stops |
| `/usr/lib/systemd/user/garam-bots.slice` | The slice that holds every Bot's workspace |
| `/etc/garam-bot/daemon.env` | The daemon's flags, for every person; `~/.config/garam-bot/daemon.env`, read after it, is a person's own |
| `/etc/garam-bot/declarations/workspaceclass-standard.yaml` | The WorkspaceClass `standard`, provider `host-sandbox`, the class the app's forms give a Bot |
| `/etc/garam-bot/declarations/workspaceclass-container.yaml` | The WorkspaceClass `container`, provider `container` |
| `/etc/garam-bot/bindings/` | The daemon's bindings directory, empty |
| `/etc/garam-bot/admit.d/` | Who a system daemon admits: one file per uid; a person's own daemon reads none |
| `/usr/lib/tmpfiles.d/garam-bot.conf` | The directories under `/etc` `systemd-tmpfiles` makes |
| `/usr/share/polkit-1/actions/sh.garam.bot.admit.policy` | The polkit actions that let `pkexec` run `garam-bot admit`, `developer-mode` and `system-state` |

The daemon is the signed-in person's own `systemd --user` service ([ADR 0100](../architecture/adr/0100-the-pc-daemon-runs-as-the-signed-in-users-own-service.md)), so the package makes no account. It keeps its state in `$XDG_STATE_HOME/garam-bot` (`~/.local/state/garam-bot`) and serves interface 12 on `$XDG_RUNTIME_DIR/garam-bot/api.sock`, each folder mode 0700, and its socket admits the person's own uid alone (T-3, T-4). A Bot's engine runs on an account the person signed in to for their Bots, in the desktop app's settings, or on a model key, and not on the login they use in a terminal ([ADR 0109](../architecture/adr/0109-an-engine-account-has-one-login-folder-on-the-pc-and-each-bot-an-engine-folder-of-its-own.md)); opencode alone runs on the person's own. Each Bot's host sandbox, not the daemon's account, keeps the person's home from it. Bots run while the person's session does, unless they turn lingering on (`loginctl enable-linger`).

No connector reaches a person's socket: garam ships no host connector (garam ADR-0331, garam#3017), and a PC runs its person's own Bots only.

## Build and install

A release is installed as [garam.sh/download](https://garam.sh/download) says. To build one, at the repository root ([packaging/README.md](../../../packaging/README.md)):

```sh
make package
sudo apt-get install ./packaging/out/dist/*.deb   # Debian, Ubuntu
sudo dnf install ./packaging/out/dist/*.rpm       # Fedora
sudo pacman -U ./packaging/out/dist/*.pkg.tar.zst # Arch
```

Installing does not start the daemon for every person: the desktop app does, for the person who opens it, or the person themselves:

```sh
systemctl --user enable --now garam-bot-daemon
systemctl --user status garam-bot-daemon
journalctl --user -u garam-bot-daemon
```

## Moving from the system service

A release before this one ran the daemon as the system account `garam-bot`, with its state in `/var/lib/garam-bot-daemon`. An upgrade leaves that state, and the old service until it stops, as they are. When the desktop app is opened and finds that state while the person's own state folder holds nothing, it tells them, and starts nothing until they answer:

- **Move.** The app runs `pkexec garam-bot system-state move ~/.local/state/garam-bot`, under the polkit action `sh.garam.bot.system-state`, which asks for an administrator's password once. Run as root, the command copies the old state into that folder, which must be the caller's own, empty and mode 0700, gives every copy to the caller, stops the old service and takes away its start at boot. The old state is not deleted, so the move can be made again into an empty folder. The app then starts the person's daemon.
- **Start without it.** The app starts the person's daemon with an empty state. The old state stays; once the new daemon has written its own, the app no longer offers the move.

From a terminal the move is `pkexec garam-bot system-state move "${XDG_STATE_HOME:-$HOME/.local/state}/garam-bot"`, with the person's daemon stopped and that folder made empty with mode 0700 first.

## The host sandbox

Every Bot's workspace runs on this computer in a sandbox by default ([garam ADR-0220](../../../docs/architecture/adr/0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)): bubblewrap and Landlock, as the person whose daemon it is. The Bot writes only in its own folder under the daemon's state folder, sees the system's folders (`/usr`, `/etc`, `/opt`) read-only and nothing else of the host, no home folder among them, and reaches the network only through the daemon's proxy, which lets out what its rules allow. A sandbox refuses io_uring, so a program that asks for it goes another way or fails. It refuses the kernel's key calls, so a program in it that keeps its credentials in a kernel keyring, such as `kinit` with a `KEYRING:` cache, is to keep them in a file. What it does not stop is in [security.md](../architecture/security.md).

It needs three things of the computer, and needs no flag:

1. **bubblewrap**, which the package recommends (it depends on git, with which each Bot's home is made): `sudo apt-get install bubblewrap`, `sudo dnf install bubblewrap` or `sudo pacman -S bubblewrap`.
2. **Unprivileged user namespaces for bubblewrap.** Ubuntu 23.10 and later refuse them to a program AppArmor does not allow. Check, as yourself:

   ```sh
   sysctl kernel.apparmor_restrict_unprivileged_userns   # 1 on such an Ubuntu
   bwrap --unshare-all --die-with-parent --ro-bind / / true && echo works
   ```

   The `garam` `.deb` installs a profile, `/etc/apparmor.d/garam-bwrap`, for its own copy of bubblewrap, `/usr/lib/garam/bwrap`, and makes the daemon run that copy, so the daemon's Bots get their workspaces while every other program keeps the profile Ubuntu gives it. The second line above runs `/usr/bin/bwrap` and may still fail there; that is Ubuntu's. The other formats install none. Where the daemon's log says `bwrap: loopback: Failed RTM_NEWADDR` or `setting up uid map: Permission denied`, make such a copy and profile yourself, and name it with `--sandbox-bwrap=/usr/local/lib/garam-bot/bwrap` in `DAEMON_EXTRA_FLAGS`:

   ```sh
   sudo install -D -m 0755 /usr/bin/bwrap /usr/local/lib/garam-bot/bwrap
   sudo tee /etc/apparmor.d/garam-bot-bwrap <<'PROFILE'
   abi <abi/4.0>,
   include <tunables/global>
   profile garam-bot-bwrap /usr/local/lib/garam-bot/bwrap flags=(unconfined) {
     userns,
   }
   PROFILE
   sudo apparmor_parser -r /etc/apparmor.d/garam-bot-bwrap
   ```

   Make the copy again after each upgrade of bubblewrap. The profile lets that one copy make user namespaces, which is what bubblewrap is for, and changes no other program's.
3. **Claude Code where the sandbox sees it.** The adapter runs the `claude` command it finds on `/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin`. Where none is there, your own daemon gives each `claude-code` workspace the file your `~/.local/bin/claude` names, read-only, and the adapter runs that one. The link is followed when a workspace starts, so a workspace started after Claude Code updated itself runs the new file. Any other `claude` in a home folder is hidden from the sandbox. To use one installed elsewhere, outside `/home`, name its folder with `--sandbox-read-only=PATH` in `DAEMON_EXTRA_FLAGS`, and link it into `/usr/local/bin`.

At its start the daemon also builds one sandbox as a workspace's is, with the same namespaces and a new `/proc`. Where one of these is missing, or the kernel or the unit refuses that sandbox, the daemon starts all the same, logs `the host sandbox is not linked` with the reason, bubblewrap's or the sandbox helper's last line where it was refused, and reports the provider `host-sandbox` not ready with it; a Bot of the class `standard` then waits with no workspace. A user unit can hold only the hardening that needs no privilege, its seccomp filters and `NoNewPrivileges`; the unit sets no `RestrictSUIDSGID`, because systemd's filter for it answers `openat2` with `ENOSYS`, which the sandbox's file helper and the bubblewrap of Debian 13 and Arch (0.12 and 0.13) call ([garam ADR-0360](../../../docs/architecture/adr/0360-the-daemons-user-unit-does-not-restrict-set-user-id-and-set-group-id-files-because-that-filter-stops-openat2.md)), so a drop-in that adds it, or one that narrows `SystemCallFilter` or `RestrictNamespaces`, stops the host sandbox the same way. The filter lets `@pkey` through for the Bots' browser, which ends as it starts without it.

The daemon logs at its start whether it is on. `--no-host-sandbox` turns it off.

**Limits.** A Bot of the host sandbox runs under ceilings on memory and CPU ([garam ADR-0469](../../../docs/architecture/adr/0469-a-bots-conversation-and-its-commands-are-limited-apart-each-command-in-a-group-of-its-own-that-is-ended-first.md)), set with no root on your own user manager: all Bots together have half the computer's memory, a Bot 8 GiB and 4 CPUs, its conversation 1 GiB, a command of its engine 3 GiB and 2 CPUs, and a browser's unit 2 GiB. A Bot's stated memory and CPU lower these, its memory and its conversation's to no less than 1 GiB or the limit of all Bots, whichever is less. The 2 CPUs and 4Gi of the package's `standard` class lower nothing where the Bot states none itself, since nobody chose them. A command past its ceiling ends and the Bot's conversation goes on. No ceiling reserves anything, and disk is not bounded. A build that needs more than 3 GiB fails until the Bot puts `garam-big` before it, which gives that command up to 8 GiB and 4 CPUs within the Bot's own ceiling.

Short of memory, the kernel ends a command or a browser before a conversation, and a conversation before the daemon and your own programs. The Bot reads which limit ended its command, and the message's answer says that a command was ended for memory, or that the task failed for it (MSG-18). The order is not a wall: what a Bot runs can lower its own score to the one it inherited, and what holds it is the ceilings. A command's temporary files stay in the sandbox's `/tmp`, which is on disk in the Bot's workspace folder and is emptied each time the Bot's workspace starts.

**Waiting for room.** A command of the engine's shell tool starts when it fits: all Bots together stay within their memory, and the computer keeps a reserve of 4 GiB, or an eighth of its memory where that is less. The daemon decides, and any command starts where no command it admitted is running. A command waits up to a minute and is then not run, and the Bot is told to try again. A `garam-big` command asks for all of its ceiling, waits its turn up to 30 minutes and says what it waits for. Tool servers and hooks never wait. With no daemon running, nothing waits.

The limits need a user manager that delegates the memory controller and the package's runner unit, which has `Delegate=yes`. Where they cannot be had, Bots run without them, and the daemon logs why at its start and answers it in its place (PLACE-3), as it does where one Bot's unit could not be limited. The limit of all Bots is set on the Bots' own slice alone, `garam-bots.slice` unless you name another: where the runner unit is put under a slice the daemon did not choose, each unit is limited and all together are not. The daemon gives the user manager 15 seconds to take the limits at its start. You change it in the app under Settings › This computer, or with `PUT /daemon/v1alpha1/place/memory` (PLACE-4), and it is kept in the state folder as `bots-memory`. A limit below what the Bots use takes hold as their use falls; one that stands is raised only by your change. A runner that was running when the package was upgraded goes on without limits until it ends, and the slice's ceiling is set once no such runner is left. Developer mode puts on the same ceilings, but there they are no wall: a Bot can start a unit outside them.

**Your own slice.** `--bots-slice=work.slice` in `DAEMON_EXTRA_FLAGS` puts the Bots' units under `work.slice`, so that whatever counts your heavy work there counts theirs. They stand in a slice of their own below it, `work-garambots.slice`, which alone holds their limit and is all the daemon reads as what the Bots use; nothing of `work.slice` is set. A name that is not a slice's is logged and the Bots stay in `garam-bots.slice`. The daemon does it with a drop-in of the runner template under `$XDG_RUNTIME_DIR` and a `daemon-reload`. A Bot already running stays where it is until it next starts, and until then neither the limit nor the wait for room counts it.

```sh
systemctl --user show garam-bots.slice -p MemoryMax -p CPUWeight
systemd-cgls --user-unit garam-bots.slice
```

**Developer mode.** `--sandbox-developer-mode` runs the host sandbox's workspaces with no sandbox: every file and network address the person's account reaches is open to each Bot's harness, their home included, which runs with its permission prompts off. It is off unless the flag is given, no declaration can turn it on, and the daemon logs a warning at every start while it is on. It is for developing garam itself, not for getting a Bot's work done. `garam-bot developer-mode on` and `garam-bot developer-mode off`, run as root, write or remove `/etc/garam-bot/developer-mode`, which the unit names to `--developer-mode-file`, and restart the daemon of the person who ran them through `pkexec` or `sudo`, which ends its workspaces' processes and starts them again; the package's polkit action `sh.garam.bot.developer-mode` lets an administrator run them through `pkexec`, as the desktop app does (ADRs 0057 and 0078). Removing the package deletes that file, so a reinstall starts with the sandbox on. A flag given in `daemon.env` is not undone by `off`. The daemon answers whether it is on in its place (PLACE-2).

**Where a Bot's workspace is made.** A Bot that names a WorkspaceClass gets it from that class's provider. One that names none keeps the class it has, and a new one gets the provider `--workspace-provider` names, `host-sandbox` by default or `container`, at 2 CPU, 4Gi of memory and 20Gi of disk where nothing states otherwise. The daemon keeps each Bot's provider and sizes in its state, so a class file removed later moves no Bot. A Bot that names a class the place never had gets no workspace, and its `Available` condition says which class is missing. In this release, state the class in every Bot and Workspace of a file in `/etc/garam-bot/declarations`: a file is read again at each start, so one that names none gets whatever class the daemon would give it then.

**Upgrading from a release that ran `standard` in a container.** The package's `standard` class now names the host sandbox, where the old class file was not changed by hand; one changed by hand is kept, and the new one is written beside it as the package manager does for a changed configuration file. A Bot of the class gets a new, empty workspace at its next task, and where the container flags are still given the daemon deletes its container and the container's volume, with the Bot's files in it. To keep a Bot in its container, give it the class `container` before the upgrade, and keep the container flags below.

**An engine's login** is not your own folder of that engine ([Engine logins](#engine-logins)).

## Give the daemon containers

A Bot whose class is `container` runs in a container instead. The daemon runs the images of the engine it reaches, so build them on that machine, from a clean checkout:

```sh
make local-images
```

It ends by printing a `DAEMON_WORKSPACE_FLAGS=` line. Put that line in `/etc/garam-bot/daemon.env` in place of the commented one. The line names both images by digest, as interface 3 requires, which an image that was never pushed has only on Docker's containerd image store (`docker info` lists `io.containerd.snapshotter.v1`); on another store `make local-images` fails and says so.

The daemon reaches the engine's socket as the person does: a rootless Podman's socket under `$XDG_RUNTIME_DIR`, or Docker's where the person is in `docker`. A member of `docker` can act as root on the machine, so a Bot that escapes its host sandbox can too; without containers, the person's account needs no such group. `--container-host` in `DAEMON_WORKSPACE_FLAGS` names the socket.

Without that line the daemon starts, and a Bot whose class is `container` has no workspace.

A workspace has no network. To give it the public internet, uncomment `DAEMON_EXTRA_FLAGS=--workspace-network` in the same file; what that reaches and what it needs of the host kernel is [runtime.md](../architecture/runtime.md) §A host of several Bots.

The internet reaches only a Bot that declares `permissions.egress`: the daemon runs a second provider beside each, the host sandbox and the container, with no network, and a Bot that declares none has its workspace there, even with the flag on. A Bot that declares egress has its workspace narrowed to the hosts it names: the daemon resolves them and writes the addresses the place's rule allows into the workspace's spec, and its `EgressNarrowed` condition is `True` with the reason `HostsEnforced`, naming any host the rule drops. Where every declared host is outside the rule the daemon acquires no workspace, and the condition is `False` with the reason `NoAllowedHosts`. Changing whether a Bot declares egress, or which hosts it declares, replaces the workspace and keeps its data; so does the first start after an upgrade of a Bot that declares none, where the flag is on. Where the provider cannot keep the data through a replacement, a naru Machine, the workspace is deleted and made again and its data is lost, and the condition says the workspace was remade.

A Bot reaches the tools the owner's app serves it, the hub's among them, with or without a network: the daemon binds a directory under `$XDG_RUNTIME_DIR/garam-bot/tools` into each workspace it makes, at `/run/garam-tools`, and serves each of the Bot's `garam`-mode tools there on a Unix socket named by it (ADR 0063). `--tool-socket-dir` names another directory, and `--tool-socket-dir=` turns it off. The first start after an upgrade to this release replaces every workspace made before it and keeps its data, so each Bot reaches those tools at once; where the provider cannot keep the data through a replacement, a naru Machine, the workspace is deleted and made again and its data is lost, and the daemon logs a warning, `a workspace made without the tool socket directory is made again`, naming each Bot. Starting it with another `--tool-socket-dir` does the same.

## Engine logins

No Bot is shown your own engine folder (`~/.claude`, `~/.codex`, `~/.local/share/opencode`), and none runs on a login you made with an engine's own command ([ADR 0109](../architecture/adr/0109-an-engine-account-has-one-login-folder-on-the-pc-and-each-bot-an-engine-folder-of-its-own.md)). You sign in once for each engine account on this PC, in the desktop's settings, and every Bot of the account runs on that login. Your own daemon keeps it in `~/.local/state/garam-bot/logins/`; the engine writes it and garam reads none of it. Do not copy a login in or out of there: the provider takes each renewal once, so of two copies one is signed out. Where you switched an engine's statistics or error reports off in your own `~/.claude/settings.json` or `~/.codex/config.toml`, they are off for what the daemon and the Bots run too.

The first start after the update keeps what your Bots have:

- **Your conversations with a Bot and its memory** stay where they are.
- **The engine's own records of a Bot's runs** are copied from your engine folder to the Bot's. Those the daemon cannot tell are a Bot's stay where they are, and the desktop's settings say how many and where.
- **A further Claude account** keeps its login. The rest of its folder is moved to `~/.local/state/garam-bot/set-aside/`.
- **Your own `~/.claude` and `~/.codex`** are read and not changed, and the login in them is not used: sign in to the default account once.

opencode keeps its login in the database of its conversations, so an opencode Bot without an API key still runs on your own opencode folder and reads what is in it. Where there is none yet, such a Bot waits, and goes on by itself once you signed in to opencode on this PC.

A Bot that was given no model key and declares no `auth` waits until the desktop has said once which Bots have one. Where no desktop runs, declare `auth: subscription`.

Two flags name what an earlier daemon gave its Bots, from which the records and the accounts are taken over.

| Flag | What it names |
|---|---|
| `--user-login-dir` | the Claude Code folder of the default account, by default `~/.claude` for your own daemon |
| `--claude-accounts-dir` | the folder of the further accounts, by default `~/.local/state/garam-bot/claude-accounts` for your own daemon |

`--login-uid` names the uids a login is served to in place of your own; it is never the `garam-connector` account's, which the daemon refuses. A daemon that shares its socket (`--socket-group`, `--admit-dir`) takes no folder and no uid by itself. It keeps login folders only where `--login-uid` and one of the two flags above are given, and else no Bot of it runs on a login, which it logs at its start: a Bot with no model key waits there with its messages, but for an opencode Bot whose model needs neither.

`--sandbox-read-only` shows no Bot a path that is, holds or lies in an engine's own folder in the daemon's home (`~/.claude`, `~/.codex`, `~/.local/share/opencode`), there or not yet, nor in the folder `CLAUDE_CONFIG_DIR` or `CODEX_HOME` names in the daemon's environment. One you set in `~/.bashrc` alone is not in the service's environment, so the daemon does not know that folder and cannot leave it out: do not name it to `--sandbox-read-only`. The daemon leaves such a path out for every Bot, since the flag names none, and logs it at each start as an error; the Bots go on without it, and a Bot that needs what is there fails at that alone until the flag names another folder. In developer mode the path stays, since a Bot there sees your folders anyway and could write in one the flag does not cover. One that is, holds or lies in a folder of the daemon's own is refused, and no Bot of the host sandbox runs until the flag is changed.

**Stopping, restarting and updating.** Each Bot's workspace is a unit of its own, `garam-bot-runner@<id>.service`, so a Bot goes on working while the daemon restarts or is updated, and the next daemon takes it over. A Bot's browser, where it uses one, is such a unit too. With no daemon back, each ends two minutes after the last one stopped. To stop every Bot at once, stop the daemon and, once that command has returned, the Bots' units: a daemon that still runs starts the Bots again.

```sh
systemctl --user stop garam-bot-daemon.service
systemctl --user stop 'garam-bot-runner@*' garam-bots.slice
```

`systemctl --user status garam-bots.slice`, or that of your own slice's, lists the workspaces, and `journalctl --user -u 'garam-bot-runner@*'` holds what their runners logged.

A stop of the daemon waits up to 55 seconds for an engine of its own that is renewing its login, and so does the stop of a workspace, and as long again before it ends the engine: one ended meanwhile would lose the login. Beside the first wait it lets the tool calls in hand end, up to two minutes. Both units give a stop 210 seconds (`TimeoutStopSec=`), and systemd's signal goes to the daemon or the runner alone (`KillMode=mixed`). The daemon tells systemd when it is ready and then every 10 seconds that it still answers (`Type=notify`, `WatchdogSec=30`), and one that hangs is ended and started again. A start on a slow PC may take longer than the unit's 30 seconds: each step it finishes, a workspace taken over among them, gives it 30 more (`EXTEND_TIMEOUT_USEC=`). A program of a Bot's that the kernel ends for want of memory ends alone (`OOMPolicy=continue`). A unit of your own that runs the daemon needs `KillMode=mixed` and the 210 seconds. Without `--sandbox-runner-unit` and `--sandbox-runners-dir` each workspace is the daemon's child and ends with it.

## The browser target's pin

A Bot that declares an enabled `browser` screen target (interface 1 `spec.screenTargets`) makes the daemon read the pin of its Chromium (garam ADR 0366 §2, bot ADR 0106 decision 4). Set in `DAEMON_EXTRA_FLAGS`:

| Flag | Meaning |
|---|---|
| `--browser-pin-url` | the address of `browser-pin.json` in garam's release storage, by default `https://dl.garam.sh/garam/browser/browser-pin.json`, which each release tag writes (garam ADR 0368); its detached signature is at the same address plus `.sig`. Empty, the daemon reads no pin and a browser target has no browser |
| `--browser-pin-keys` | a file of armored OpenPGP public keys, the garam packages key, by default `/usr/share/garam/packages-key.asc`, which the `garam` package installs; a pin whose signature is not one of them is refused. Where the file is missing the daemon starts and reads no pin |
| `--browser-dir` | where the build is unpacked and the pin last read is kept; by default `browser` in the state directory |

- The pin holds `version`, `sha256` of the Chrome for Testing `linux64` `chrome-headless-shell` zip, and `notAfter` (RFC 3339), and nothing else. The daemon fetches the zip from Chrome for Testing's public storage at the address its version names, so a pin cannot name another host.
- It reads the pin when a browser target is first declared and then every 24 hours; a read that fails is tried again after a minute, doubling to an hour. It keeps the last verified pin, with its signature in one file, across a restart, and verifies it again at the start.
- A pin older than the one held, by version or by `notAfter`, is refused, and one identical to it is ignored. A failed read, a bad signature or an expired pin leaves the held pin and its build as they were.
- A build the pin no longer names is removed once no task runs it.
- Past the pin's `notAfter`, or with no pin read, there is no browser, and the daemon says which.

## Who reaches the socket

The socket admits the person whose daemon it is, by the peer's uid, and nobody else: no group shares it and no `--admit-dir` is given (T-3, T-4). Check it with:

```sh
curl --unix-socket "$XDG_RUNTIME_DIR/garam-bot/api.sock" http://localhost/daemon/versions
```

`garam-bot admit`, its polkit action and `/etc/garam-bot/admit.d/` serve a daemon run as a system service with `--admit-dir` ([ADR 0057](../architecture/adr/0057-people-are-admitted-to-the-daemon-by-a-directory-of-uids-and-reach-its-socket-by-acl.md)), which the package no longer installs.

## Uninstall

Removing the package removes the desktop app with the daemon.

```sh
sudo apt-get remove garam   # Debian, Ubuntu; purge also removes /etc/garam-bot
sudo dnf remove garam       # Fedora
sudo pacman -R garam        # Arch
```

Removal stops the daemon and every Bot of each person signed in. A purge of the Debian package, and the removal of the rpm or the Arch package, also forget who a system daemon admitted. Each person's state folder, login folder and `systemctl --user enable` link, and the workspaces' containers and volumes, stay. To remove a person's state, as them: `rm -rf ~/.local/state/garam-bot`.

An earlier release's system account and state stay too. To remove them, once moved or not wanted:

```sh
sudo rm -rf /var/lib/garam-bot-daemon
sudo rm -f /etc/systemd/system/multi-user.target.wants/garam-bot-daemon.service
sudo rm -rf /etc/systemd/system/garam-bot-daemon.service.d
sudo userdel garam-bot
sudo groupdel garam-bot-users
sudo groupdel garam-bot   # where userdel did not already remove it
```
