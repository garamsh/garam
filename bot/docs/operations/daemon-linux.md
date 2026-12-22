# The daemon on Linux

This file governs how a person installs, configures, runs and removes `garam-bot daemon` from the Linux packages. How the daemon behaves is [runtime.md](../architecture/runtime.md) §A host of several Bots.

The packages are built from a checkout of this repository and installed on a machine with systemd. No package and no image is published.

## What the package installs

| Path | What it is |
|---|---|
| `/usr/bin/garam-bot` | The binary |
| `/usr/lib/garam-bot/claude-adapter` | The `claude-code` adapter each host sandbox workspace starts |
| `/usr/lib/garam-bot/acp-adapter` | The adapter of the `codex`, `opencode` and `antigravity` harnesses, started with the harness's name |
| `/usr/lib/systemd/user/garam-bot-daemon.service` | The user unit, `garam-bot-daemon.service`, each person's own |
| `/etc/garam-bot/daemon.env` | The daemon's flags, for every person; `~/.config/garam-bot/daemon.env`, read after it, is a person's own |
| `/etc/garam-bot/declarations/workspaceclass-standard.yaml` | The WorkspaceClass `standard`, provider `host-sandbox`, the class the app's forms give a Bot |
| `/etc/garam-bot/declarations/workspaceclass-container.yaml` | The WorkspaceClass `container`, provider `container` |
| `/etc/garam-bot/bindings/` | The daemon's bindings directory, empty |
| `/etc/garam-bot/admit.d/` | Who a system daemon admits: one file per uid; a person's own daemon reads none |
| `/usr/lib/tmpfiles.d/garam-bot.conf` | The directories under `/etc` `systemd-tmpfiles` makes |
| `/usr/share/polkit-1/actions/sh.garam.bot.admit.policy` | The polkit actions that let `pkexec` run `garam-bot admit`, `developer-mode` and `system-state` |

The daemon is the signed-in person's own `systemd --user` service ([ADR 0100](../architecture/adr/0100-the-pc-daemon-runs-as-the-signed-in-users-own-service.md)), so the package makes no account. It keeps its state in `$XDG_STATE_HOME/garam-bot` (`~/.local/state/garam-bot`) and serves interface 12 on `$XDG_RUNTIME_DIR/garam-bot/api.sock`, each folder mode 0700, and its socket admits the person's own uid alone (T-3, T-4). A Bot's engine runs on the person's own login, and each Bot's host sandbox, not the daemon's account, keeps the rest of their home from it. Bots run while the person's session does, unless they turn lingering on (`loginctl enable-linger`).

No connector reaches a person's socket: garam ships no host connector (garam ADR-0331, garam#3017), and a PC runs its person's own Bots only.

## Build and install

Building needs Go, at the version `go.mod` names, and a container engine for the images.

```sh
make packages
sudo apt-get install ./dist/packages/*.deb   # Debian, Ubuntu
sudo dnf install ./dist/packages/*.rpm       # Fedora
sudo pacman -U ./dist/packages/*.pkg.tar.zst # Arch
```

The packages are for the building machine's architecture. Installing neither enables nor starts the service: the desktop app does, for the person who opens it, or the person themselves:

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

Every Bot's workspace runs on this computer in a sandbox by default ([garam ADR-0220](../../../docs/architecture/adr/0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)): bubblewrap and Landlock, as the person whose daemon it is. The Bot writes only in its own folder under the daemon's state folder, sees the system's folders (`/usr`, `/etc`, `/opt`) read-only and nothing else of the host, no home folder among them, and reaches the network only through the daemon's proxy, which lets out what its rules allow. What it does not stop is in [security.md](../architecture/security.md).

It needs three things of the computer, and needs no flag:

1. **bubblewrap**, which the package recommends: `sudo apt-get install bubblewrap`, `sudo dnf install bubblewrap` or `sudo pacman -S bubblewrap`.
2. **Unprivileged user namespaces for bubblewrap.** Ubuntu 23.10 and later refuse them to a program AppArmor does not allow. Check, as yourself:

   ```sh
   sysctl kernel.apparmor_restrict_unprivileged_userns   # 1 on such an Ubuntu
   bwrap --unshare-all --die-with-parent --ro-bind / / true && echo works
   ```

   The `garam` `.deb` installs a profile, `/etc/apparmor.d/garam-bwrap`, for its own copy of bubblewrap, `/usr/lib/garam/bwrap`, and makes the daemon run that copy, so the daemon's Bots get their workspaces while every other program keeps the profile Ubuntu gives it. The second line above runs `/usr/bin/bwrap` and may still fail there; that is Ubuntu's. The separate `garam-bot-daemon` package and the other formats install none. Where the daemon's log says `bwrap: loopback: Failed RTM_NEWADDR` or `setting up uid map: Permission denied`, make such a copy and profile yourself, and name it with `--sandbox-bwrap=/usr/local/lib/garam-bot/bwrap` in `DAEMON_EXTRA_FLAGS`:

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

At its start the daemon also builds one sandbox as a workspace's is, with the same namespaces and a new `/proc`. Where one of these is missing, or the kernel or the unit refuses that sandbox, the daemon starts all the same, logs `the host sandbox is not linked` with the reason, bubblewrap's or the sandbox helper's last line where it was refused, and reports the provider `host-sandbox` not ready with it; a Bot of the class `standard` then waits with no workspace. A user unit can hold only the hardening that needs no privilege, its seccomp filters and `NoNewPrivileges`; the unit sets no `RestrictSUIDSGID`, because systemd's filter for it answers `openat2` with `ENOSYS`, which the sandbox's file helper and the bubblewrap of Debian 13 and Arch (0.12 and 0.13) call ([garam ADR-0360](../../../docs/architecture/adr/0360-the-daemons-user-unit-does-not-restrict-set-user-id-and-set-group-id-files-because-that-filter-stops-openat2.md)), so a drop-in that adds it, or one that narrows `SystemCallFilter` or `RestrictNamespaces`, stops the host sandbox the same way.

The daemon logs at its start whether it is on. `--no-host-sandbox` turns it off.

**Developer mode.** `--sandbox-developer-mode` runs the host sandbox's workspaces with no sandbox: every file and network address the person's account reaches is open to each Bot's harness, their home included, which runs with its permission prompts off. It is off unless the flag is given, no declaration can turn it on, and the daemon logs a warning at every start while it is on. It is for developing garam itself, not for getting a Bot's work done. `garam-bot developer-mode on` and `garam-bot developer-mode off`, run as root, write or remove `/etc/garam-bot/developer-mode`, which the unit names to `--developer-mode-file`, and restart the daemon of the person who ran them through `pkexec` or `sudo`, which ends its workspaces' processes and starts them again; the package's polkit action `sh.garam.bot.developer-mode` lets an administrator run them through `pkexec`, as the desktop app does (ADRs 0057 and 0078). Removing the package deletes that file, so a reinstall starts with the sandbox on. A flag given in `daemon.env` is not undone by `off`. The daemon answers whether it is on in its place (PLACE-2).

**Upgrading from a release that ran `standard` in a container.** The package's `standard` class now names the host sandbox, where the old class file was not changed by hand; one changed by hand is kept, and the new one is written beside it as the package manager does for a changed configuration file. A Bot of the class gets a new, empty workspace at its next task, and where the container flags are still given the daemon deletes its container and the container's volume, with the Bot's files in it. To keep a Bot in its container, give it the class `container` before the upgrade, and keep the container flags below.

**The Claude login** is a Claude Code configuration folder you sign in to, bound into each Bot of that account ([Claude accounts](#claude-accounts)).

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

## Codex and opencode

A Bot on Codex or opencode runs at the PC on your own login for it, the one you made with the engine's own command (`codex login`, `opencode auth login`) ([ADR 0099](../architecture/adr/0099-a-desktop-bots-engine-runs-unmodified-on-the-pcs-own-login-with-the-whole-process-in-an-os-sandbox.md)). Where the daemon runs on your login (`--user-login-dir`), each workspace of the engine sees the engine's own folder in your home, `~/.codex` or `~/.local/share/opencode`, read-write, and the engine renews its login there as it does when you run it. Its configuration in that folder (`config.toml`, `AGENTS.md`, `prompts/`, `skills/`) is read-only, and opencode's configuration folder is not bound. The daemon copies, reads and renews no login, and signs no engine in: sign in with the engine's command in your own account.

## Claude accounts

A Claude account is a Claude Code configuration folder you sign in to with Claude Code's own `claude auth login`. The daemon never reads, copies, stages or renames a file in it, and keeps no Claude token of its own (bot ADR 0077). A `claude-code` Bot's workspace sees the one folder of the account the daemon chose for it, read-write, at `.claude` below the Bot's own home, where Claude Code looks for it, so Claude Code writes its sign-in and its sessions there itself.

The default account is your own Claude login. Your own daemon, the packaged unit, whose socket admits your account alone, takes `~/.claude` as that folder, making it where you have not signed in yet, keeps the further accounts in `~/.local/state/garam-bot/claude-accounts`, and serves the login to your own uid, with no flag ([ADR 0099](../architecture/adr/0099-a-desktop-bots-engine-runs-unmodified-on-the-pcs-own-login-with-the-whole-process-in-an-os-sandbox.md) decision 1). Sign in from the desktop app or with `claude auth login`; either way a Bot uses the login at its next start. A daemon that could make no folder logs `no Claude login is found` and its `claude-code` Bots are refused their sessions.

On the default account the Bot's workspace can read and write the whole of `~/.claude`, your sign-in and your sessions included, except its settings, instructions, skills, plugins and hooks, which it can read and not change (ADR 0099).

To give the Bots another folder as the default account, sign in to it and name it in `~/.config/garam-bot/daemon.env`:

```sh
install -d -m 0700 ~/.local/state/garam-bot-login
CLAUDE_CONFIG_DIR=~/.local/state/garam-bot-login claude auth login
```

```sh
DAEMON_EXTRA_FLAGS="--user-login-dir=/home/<you>/.local/state/garam-bot-login"
```

`--login-uid` names the uids a login is served to in place of your own; it is never the `garam-connector` account's, which the daemon refuses. A daemon that shares its socket (`--socket-group`, `--admit-dir`) takes no folder and no uid by itself: name both. Restart the daemon where it runs already.

Further accounts are folders of `--claude-accounts-dir`, which needs no `--user-login-dir`: a place with accounts alone has no default folder. The daemon makes each folder (mode 0700, a random name) and you sign in inside it the same way, with `CLAUDE_CONFIG_DIR` set to the folder. A login session of Claude runs `claude auth login` in the folder for you (it needs `claude` on the daemon's PATH): a new account's folder is made first, you finish the login in your browser, and a sign-in that does not complete removes the folder it made. Removing an account deletes a folder the daemon made, and sets one you made aside as `<id>.kept` instead, with your sign-in in it.

The order, the on and off of each account and the switch at a usage limit are the same as an engine's (bot ADR 0070): at a limit or a refusal the daemon ends the Bot's run, and the retry starts on the next enabled folder. A running workspace keeps its folder until that run ends.

Know what this grants:

- Every process of a `claude-code` Bot that gets a folder can read and change the sign-in in it, and use your account with it. A Bot that a prompt turns can send it off this computer, where its workspace has a network. If you suspect that, sign out in the folder (`claude auth logout`) and sign in again.
- A Bot sees only its own account's folder, never another's.
- The daemon reads nothing in a folder, so it cannot report whether one is signed in; a Bot whose account is not signed in fails its task, and the daemon treats a refusal as the account's end (bot ADR 0070).
- A container workspace (`--no-host-sandbox`) gets no Claude login.
- A workspace whose account's folder is gone is refused at its start rather than started without it.
- An older install holds `oauth-token` or `.credentials.json` in the login folder: the daemon no longer reads either. Remove the token file and sign in with `claude auth login`.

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

```sh
sudo apt-get remove garam-bot-daemon   # Debian, Ubuntu; purge also removes /etc/garam-bot
sudo dnf remove garam-bot-daemon       # Fedora
sudo pacman -R garam-bot-daemon        # Arch
```

Removal stops the daemon of each person signed in. A purge of the Debian package, and the removal of the rpm or the Arch package, also forget who a system daemon admitted. Each person's state folder, login folder and `systemctl --user enable` link, and the workspaces' containers and volumes, stay. To remove a person's state, as them: `rm -rf ~/.local/state/garam-bot`.

An earlier release's system account and state stay too. To remove them, once moved or not wanted:

```sh
sudo rm -rf /var/lib/garam-bot-daemon
sudo rm -f /etc/systemd/system/multi-user.target.wants/garam-bot-daemon.service
sudo rm -rf /etc/systemd/system/garam-bot-daemon.service.d
sudo userdel garam-bot
sudo groupdel garam-bot-users
sudo groupdel garam-bot   # where userdel did not already remove it
```

## Test the packages

`make test-packages` installs the .deb and .rpm in a privileged Debian and Fedora container that boot systemd, verifies the user unit, starts it as a person with lingering on, checks the modes of their state and runtime folders and of the socket, reaches the socket as that person and not as another account, checks the polkit actions, and removes the package.

`make test-package-arch` installs the Arch package in an unprivileged container that runs no systemd, and checks the files, that it makes no account, and the user unit, without starting the service. A privileged Arch container, or systemd inside one, is not run on this host. It configures no workspaces.
