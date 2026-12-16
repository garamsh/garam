# The daemon on Linux

This file governs how a person installs, configures, runs and removes `garam-bot daemon` from the Linux packages. How the daemon behaves is [runtime.md](../architecture/runtime.md) §A host of several Bots.

The packages are built from a checkout of this repository and installed on a machine with systemd. No package and no image is published.

## What the package installs

| Path | What it is |
|---|---|
| `/usr/bin/garam-bot` | The binary |
| `/usr/lib/garam-bot/claude-adapter` | The `claude-code` adapter each host sandbox workspace starts |
| `/usr/lib/garam-bot/acp-adapter` | The adapter of the `codex`, `opencode` and `antigravity` harnesses, started with the harness's name |
| `/usr/lib/garam-bot/daemon-start` | The unit's start script, which gives the daemon its socket group and the uids of the group's members |
| `/usr/lib/garam-bot/docker-group` | The step the install and every upgrade run that keeps `garam-bot` out of `docker` in `/etc/group` |
| `/usr/lib/garam-bot/containers.conf` | The unit drop-in that gives the daemon the `docker` group, for an owner who gives Bots containers; inert until installed |
| `/usr/lib/systemd/system/garam-bot-daemon.service` | The system unit, `garam-bot-daemon.service` |
| `/etc/garam-bot/daemon.env` | The daemon's flags |
| `/etc/garam-bot/declarations/workspaceclass-standard.yaml` | The WorkspaceClass `standard`, provider `host-sandbox`, the class the app's forms give a Bot |
| `/etc/garam-bot/declarations/workspaceclass-container.yaml` | The WorkspaceClass `container`, provider `container` |
| `/etc/garam-bot/bindings/` | The daemon's bindings directory, empty |
| `/etc/garam-bot/admit.d/` | Who is admitted: one file per uid |
| `/usr/lib/sysusers.d/garam-bot.conf` | The account and groups `systemd-sysusers` makes |
| `/usr/lib/tmpfiles.d/garam-bot.conf` | The directories under `/etc` `systemd-tmpfiles` makes |
| `/usr/share/polkit-1/actions/sh.garam.bot.admit.policy` | The polkit action that lets `pkexec` run `garam-bot admit` |

It creates the system account `garam-bot` and the groups `garam-bot` and `garam-bot-users`, and admits `garam-connector`, the account of garam's host connector, where that account exists already, on the first install alone. The daemon keeps its state in `/var/lib/garam-bot-daemon` and serves interface 12 on `/run/garam-bot-daemon/api.sock`.

The daemon is in no `docker` group: the host sandbox, every Bot's default, needs no engine, and a member of `docker` can act as root on the machine. An owner who gives Bots containers adds the group ([Give the daemon containers](#give-the-daemon-containers)).

## Build and install

Building needs Go, at the version `go.mod` names, and a container engine for the images.

```sh
make packages
sudo apt-get install ./dist/packages/*.deb   # Debian, Ubuntu
sudo dnf install ./dist/packages/*.rpm       # Fedora
sudo pacman -U ./dist/packages/*.pkg.tar.zst # Arch
```

The packages are for the building machine's architecture. Installing neither enables nor starts the service.

## The host sandbox

Every Bot's workspace runs on this computer in a sandbox by default ([garam ADR-0220](../../../docs/architecture/adr/0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)): bubblewrap and Landlock, as the `garam-bot` account. The Bot writes only in its own folder under `/var/lib/garam-bot-daemon/host-sandbox`, sees the system's folders (`/usr`, `/etc`, `/opt`) read-only and nothing else of the host, no home folder among them, and reaches the network only through the daemon's proxy, which lets out what its rules allow. What it does not stop is in [security.md](../architecture/security.md).

It needs three things of the computer, and needs no flag:

1. **bubblewrap**, which the package recommends: `sudo apt-get install bubblewrap`, `sudo dnf install bubblewrap` or `sudo pacman -S bubblewrap`.
2. **Unprivileged user namespaces for bubblewrap.** Ubuntu 23.10 and later refuse them to a program AppArmor does not allow. Check, as the daemon's account:

   ```sh
   sysctl kernel.apparmor_restrict_unprivileged_userns   # 1 on such an Ubuntu
   sudo -u garam-bot bwrap --unshare-all --die-with-parent --ro-bind / / true && echo works
   ```

   Where the second line fails with `setting up uid map: Permission denied`, give bubblewrap a profile that allows them, and check again:

   ```sh
   sudo tee /etc/apparmor.d/bwrap <<'PROFILE'
   abi <abi/4.0>,
   include <tunables/global>
   profile bwrap /usr/bin/bwrap flags=(unconfined) {
     userns,
     include if exists <local/bwrap>
   }
   PROFILE
   sudo apparmor_parser -r /etc/apparmor.d/bwrap
   ```

   The profile lets every account's bubblewrap make user namespaces, which is what bubblewrap is for; the package does not install it for you.
3. **Claude Code where the sandbox sees it.** The adapter runs the `claude` command it finds on `/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin`, so install Claude Code system-wide, for example with Node.js and `sudo npm install -g @anthropic-ai/claude-code`, which puts it under `/usr/local`. One installed in a home folder is hidden from the sandbox. To use one installed elsewhere, outside `/home`, name its folder with `--sandbox-read-only=PATH` in `DAEMON_EXTRA_FLAGS`, and link it into `/usr/local/bin`.

At its start the daemon also builds one sandbox as a workspace's is, with the same namespaces and a new `/proc`. Where one of these is missing, or the kernel or the unit refuses that sandbox, the daemon starts all the same, logs `the host sandbox is not linked` with the reason, bubblewrap's or the sandbox helper's last line where it was refused, and reports the provider `host-sandbox` not ready with it; a Bot of the class `standard` then waits with no workspace. The unit leaves out the hardening that refuses it, and its comments say which; a drop-in that sets `ProtectKernelTunables`, `ProtectKernelLogs` or `ProtectHostname`, or narrows `SystemCallFilter`, stops the host sandbox the same way.

The daemon logs at its start whether it is on. `--no-host-sandbox` turns it off.

**Developer mode.** `--sandbox-developer-mode` runs the host sandbox's workspaces with no sandbox: every file and network address the `garam-bot` account reaches is open to each Bot's harness, which runs with its permission prompts off. It is off unless the flag is given, no declaration can turn it on, and the daemon logs a warning at every start while it is on. It is for developing garam itself, not for getting a Bot's work done. `garam-bot developer-mode on` and `garam-bot developer-mode off`, run as root, write or remove `/etc/garam-bot/developer-mode`, which the daemon's start script turns into the flag, and restart the daemon, which ends its workspaces' processes and starts them again; the package's polkit action `sh.garam.bot.developer-mode` lets an administrator run them through `pkexec`, as the desktop app does (ADRs 0057 and 0078). Removing the package deletes that file, so a reinstall starts with the sandbox on. A flag given in `daemon.env` is not undone by `off`. The daemon answers whether it is on in its place (PLACE-2).

**Upgrading from a release that ran `standard` in a container.** The package's `standard` class now names the host sandbox, where the old class file was not changed by hand; one changed by hand is kept, and the new one is written beside it as the package manager does for a changed configuration file. A Bot of the class gets a new, empty workspace at its next task, and where the container flags are still given the daemon deletes its container and the container's volume, with the Bot's files in it. To keep a Bot in its container, give it the class `container` before the upgrade, and keep the container flags below.

**The Claude login** is a Claude Code configuration folder you sign in to, bound into each Bot of that account ([Claude accounts](#claude-accounts)).

## Give the daemon containers

A Bot whose class is `container` runs in a container instead. The daemon runs the images of the engine it reaches, so build them on that machine, from a clean checkout:

```sh
make local-images
```

It ends by printing a `DAEMON_WORKSPACE_FLAGS=` line. Put that line in `/etc/garam-bot/daemon.env` in place of the commented one. The line names both images by digest, as interface 3 requires, which an image that was never pushed has only on Docker's containerd image store (`docker info` lists `io.containerd.snapshotter.v1`); on another store `make local-images` fails and says so.

The daemon reaches the engine's socket as a member of its group, which the package does not give it. Once the engine is installed, its package having made the `docker` group, install the drop-in the package ships and restart the daemon:

```sh
sudo install -D -m 0644 /usr/lib/garam-bot/containers.conf /etc/systemd/system/garam-bot-daemon.service.d/containers.conf
sudo systemctl daemon-reload
sudo systemctl restart garam-bot-daemon
```

A member of `docker` can act as root on the machine. With the drop-in the daemon can, so can whoever takes it over, and so can every Bot in the host sandbox, which runs as the daemon's account and holds its groups: what escapes the sandbox, or reaches the engine's socket through a path given with `--sandbox-read-only`, is root. The unit's hardening does not change that. Without containers, leave the drop-in out. The install and every upgrade take `garam-bot` out of `docker` in `/etc/group`, so a drop-in is the one way to give it the group.

Without that line the daemon starts, and a Bot whose class is `container` has no workspace; without the drop-in, its workspace cannot reach the engine.

**Upgrading from a release that put the daemon in `docker`.** The upgrade takes `garam-bot` out of `docker` in `/etc/group`. Where an uncommented line of `daemon.env` names `--container-host` and `containers.conf` is not installed, it installs the drop-in above first, so the restart keeps those Bots in their containers. Where the container flags are given another way, install the drop-in and restart the daemon after the upgrade.

A workspace has no network. To give it the public internet, uncomment `DAEMON_EXTRA_FLAGS=--workspace-network` in the same file; what that reaches and what it needs of the host kernel is [runtime.md](../architecture/runtime.md) §A host of several Bots.

The internet reaches only a Bot that declares `permissions.egress`: the daemon runs a second provider beside each, the host sandbox and the container, with no network, and a Bot that declares none has its workspace there, even with the flag on. A Bot that declares egress has its workspace narrowed to the hosts it names: the daemon resolves them and writes the addresses the place's rule allows into the workspace's spec, and its `EgressNarrowed` condition is `True` with the reason `HostsEnforced`, naming any host the rule drops. Where every declared host is outside the rule the daemon acquires no workspace, and the condition is `False` with the reason `NoAllowedHosts`. Changing whether a Bot declares egress, or which hosts it declares, replaces the workspace and keeps its data; so does the first start after an upgrade of a Bot that declares none, where the flag is on. Where the provider cannot keep the data through a replacement, a naru Machine, the workspace is deleted and made again and its data is lost, and the condition says the workspace was remade.

A Bot reaches the tools the owner's app serves it, the hub's among them, with or without a network: the daemon binds a directory under `/run/garam-bot-daemon/tools` into each workspace it makes, at `/run/garam-tools`, and serves each of the Bot's `garam`-mode tools there on a Unix socket named by it (ADR 0063). `--tool-socket-dir` names another directory, and `--tool-socket-dir=` turns it off. The first start after an upgrade to this release replaces every workspace made before it and keeps its data, so each Bot reaches those tools at once; where the provider cannot keep the data through a replacement, a naru Machine, the workspace is deleted and made again and its data is lost, and the daemon logs a warning, `a workspace made without the tool socket directory is made again`, naming each Bot. Starting it with another `--tool-socket-dir` does the same.

## Codex and opencode

A Bot on Codex or opencode runs at the PC on your own account for it ([ADR 0064](../architecture/adr/0064-a-host-sandbox-workspace-of-codex-opencode-or-antigravity-runs-the-acp-adapter-on-a-private-copy-of-the-owners-engine-login.md)). The packaged daemon keeps the logins in `/var/lib/garam-bot-daemon/engines`, which its start script names with `--engine-login-dir`; an `--engine-login-dir` in `DAEMON_EXTRA_FLAGS` replaces it, in a folder that must be the daemon account's (`install -d -o garam-bot -g garam-bot-users -m 0700 DIR`) and that the unit may write (a `ReadWritePaths=` drop-in, since the unit's `ProtectSystem=strict` makes the rest of `/var/lib` read-only). With the folder, the app signs Codex and opencode (OpenAI) in through the daemon: it shows an address and a one-time code, you type the code in your browser, and the daemon keeps the login the engine makes once the provider has answered it with the engine's own call ([ADR 0068](../architecture/adr/0068-the-daemon-runs-codexs-and-opencodes-own-device-sign-in-and-keeps-the-login-they-make-in-the-engine-login-store.md)). `codex` and `opencode` must be where its account reads them. The daemon's sign-in runs the host sandbox, so a PC whose host sandbox is off has no sign-in from the app.

To use a login you made yourself instead, sign in with the engine's own command in your own account (`codex login`, `opencode auth login`; opencode 1.x is not supported) and give it to the daemon. The app's new-bot card does it with one administrator password: it reads Codex's `auth.json` (in `$CODEX_HOME`, `~/.codex` by default) or runs `opencode auth export` as you, and hands what it read to `garam-bot engine-login import HARNESS` on standard input through `pkexec`, under the package's polkit action `sh.garam.bot.engine-login` ([ADR 0089](../architecture/adr/0089-an-administrator-gives-the-packaged-daemon-the-owners-codex-or-opencode-login-through-a-polkit-action-that-takes-the-login-on-standard-input.md)). Run by `pkexec` the import takes no flag, writes the folder the daemon's flags name, and gives the copy to `garam-bot:garam-bot-users`; from a terminal it is:

```sh
pkexec garam-bot engine-login import codex <"${CODEX_HOME:-$HOME/.codex}/auth.json"
opencode auth export | pkexec garam-bot engine-login import opencode
```

Run without `pkexec`, the import reads your own folder (`--from` names another than the engine's default; opencode's runs `opencode auth export` for you) into the folder `--dir` names, which you then hand to the daemon's account:

```sh
garam-bot engine-login import codex --dir "$HOME/.garam-engines"
sudo cp -a "$HOME/.garam-engines/codex" /var/lib/garam-bot-daemon/engines/
sudo chown -R garam-bot:garam-bot-users /var/lib/garam-bot-daemon/engines/codex
rm -r "$HOME/.garam-engines"
```

Each workspace then starts with a private copy of its own engine's `auth.json` alone, with every refresh token emptied: the daemon alone holds the refresh token. It renews the login itself before a workspace starts and every ten minutes, keeps the answer only when it names the account you imported, and writes the renewed access token into the copies of the running workspaces ([ADR 0069](../architecture/adr/0069-the-daemon-performs-an-engines-login-refresh-and-no-workspace-holds-a-refresh-token.md)). A workspace's engine cannot renew the login itself, so one that runs while the daemon is down stops working when its access token ends. A Bot on Antigravity runs the adapter but has no login of yours until garam#2574; the app cannot sign it in (garam#2635). The engine's program (`codex-acp`, `opencode`, `agy`) must be where the daemon's account reads it, as `claude` is.

More than one Claude account: add `--claude-accounts-dir=/var/lib/garam-bot-claude-accounts` next to `--user-login-dir` (a folder of the daemon account's, mode 0700, outside the login folder) and restart. The login you already made is the account `default`; the app adds another by signing Claude in again through the daemon, and the daemon keeps each as a token in a folder of its own, named by a digest of the token, and never renews it. A claude-code workspace then sees one folder with the token of the account the daemon chose for its Bot, not the whole login folder, and a Bot moves to the next account at a usage limit or a refusal ([ADR 0073](../architecture/adr/0073-a-claude-code-workspace-reads-its-claude-token-from-a-folder-of-its-own-so-the-daemon-can-keep-more-than-one.md)). The option needs `--user-login-dir` at a PC. A container workspace (`--no-host-sandbox`) gets its folder from the daemon's `.workspaces` folder under the accounts folder, on the engine's host, which the engine must reach by the same path ([ADR 0076](../architecture/adr/0076-a-container-claude-code-workspace-reads-its-claude-token-from-a-folder-of-its-own-the-daemon-replaces-whole.md)).

#### More than one account of an engine

To give an engine more than one login, sign in with the engine's own command as another login and add it beside the first: `garam-bot engine-login import codex --dir /var/lib/garam-bot-daemon/engines --as-account --label "Work"`, as root, then give the folder back to the daemon's account with `chown -R garam-bot:garam-bot-users /var/lib/garam-bot-daemon/engines`. The accounts live in `<engine login folder>/accounts/<harness>/`, owned by the daemon's account and mode 0600, and are never sent to the garam server or the app. A Bot starts on the first account of its `spec.agent.accounts` list that is ready (the place's order where it names none, which `PUT /daemon/v1alpha1/accounts/<harness>/order` changes). When a task fails with the engine's usage-limit words the account rests until the reset the words name (an hour where they name none), and when its provider refuses the login the account is marked expired and the daemon logs an error; the Bot moves on to the next account, and the running workspaces are seeded from it. With none usable the Bot is unavailable with `auth exhausted, resumes HH:MM` and starts again by itself at the reset; an expired account is signed in again by adding the login with `--as-account` again. The task that reached the limit stays failed ([ADR 0070](../architecture/adr/0070-the-daemon-keeps-more-than-one-login-of-an-engine-and-moves-a-bot-to-the-next-at-a-usage-limit-or-a-refusal.md), garam#2644). A paid API key is used only by a Bot that declares `spec.agent.paidKeys: true`.

## Claude accounts

A Claude account is a Claude Code configuration folder you sign in to with Claude Code's own `claude auth login`. The daemon never reads, copies, stages or renames a file in it, and keeps no Claude token of its own (bot ADR 0077). A `claude-code` Bot's workspace sees the one folder of the account the daemon chose for it, read-write, at `/claude-account` with `CLAUDE_CONFIG_DIR` naming it, so Claude Code writes its sign-in and its sessions there itself.

The default account is the folder `--user-login-dir` names. Use a folder made for this, not your `~/.claude`, and keep it outside `/home`; sign in to it as the account that owns it:

```sh
sudo install -d -m 0700 -o garam-bot -g garam-bot /var/lib/garam-bot-login
sudo -u garam-bot env CLAUDE_CONFIG_DIR=/var/lib/garam-bot-login claude auth login
```

In `/etc/garam-bot/daemon.env`, set:

```sh
DAEMON_EXTRA_FLAGS="--workspace-network --user-login-dir=/var/lib/garam-bot-login --login-uid=1000"
```

`--login-uid` names the uids a login is served to; it is the person's own uid, which `id -u` prints, never the daemon's account and never the `garam-connector` account's, which the daemon refuses. `--workspace-network` is needed: without it the harness cannot reach its model. Restart the daemon where it runs already.

Further accounts are folders of `--claude-accounts-dir`, which needs no `--user-login-dir`: a place with accounts alone has no default folder. The daemon makes each folder (mode 0700, a random name) and you sign in inside it the same way, with `CLAUDE_CONFIG_DIR` set to the folder. A login session of Claude runs `claude auth login` in the folder for you (it needs `claude` on the daemon's PATH): a new account's folder is made first, you finish the login in your browser, and a sign-in that does not complete removes the folder it made. Removing an account deletes a folder the daemon made, and sets one you made aside as `<id>.kept` instead, with your sign-in in it.

The order, the on and off of each account and the switch at a usage limit are the same as an engine's (bot ADR 0070): at a limit or a refusal the daemon ends the Bot's run, and the retry starts on the next enabled folder. A running workspace keeps its folder until that run ends.

Know what this grants:

- Every process of a `claude-code` Bot that gets a folder can read and change the sign-in in it, and use your account with it. A Bot that a prompt turns can send it off this computer, where its workspace has a network. If you suspect that, sign out in the folder (`claude auth logout`) and sign in again.
- A Bot sees only its own account's folder, never another's.
- The daemon reads nothing in a folder, so it cannot report whether one is signed in; a Bot whose account is not signed in fails its task, and the daemon treats a refusal as the account's end (bot ADR 0070).
- A container workspace (`--no-host-sandbox`) gets no Claude login.
- A workspace whose account's folder is gone is refused at its start rather than started without it.
- An older install holds `oauth-token` or `.credentials.json` in the login folder: the daemon no longer reads either. Remove the token file and sign in with `claude auth login`.

## Start

```sh
sudo systemctl enable --now garam-bot-daemon
systemctl status garam-bot-daemon
journalctl -u garam-bot-daemon
```

## Admit yourself

The package admits no person. Admit one, by name or uid:

```sh
sudo garam-bot admit "$USER"
```

The running daemon admits them, or takes it back, within about a second: no restart, and no logging out. A request already in flight, a long poll included, still finishes. A desktop app runs `pkexec garam-bot admit <uid>` instead, which asks for an administrator's password. To take it back:

```sh
sudo garam-bot admit --revoke "$USER"
```

An admitted person can do everything the daemon's API does, but sign a login in: a login is the place owner's, and the daemon serves it to the owner uids its configuration names, not to every admitted uid ([interface 12](../../api/daemon/v1alpha1/README.md) T-5).

The command writes or removes the file `/etc/garam-bot/admit.d/<uid>`, whose content is not read. The daemon takes only names that are a uid in decimal, 500 at most, and nobody unless the directory and `/etc/garam-bot` are directories, not links, owned by root or `garam-bot`, that neither group nor others may write. The command refuses uid 0, and a uid no local account has unless `--force` is given, which an account known only to a directory service needs. It lets each such uid reach the socket by a POSIX ACL entry, which `getfacl /run/garam-bot-daemon/api.sock` shows (ADR 0057).

Check the socket, as the admitted person, with:

```sh
curl --unix-socket /run/garam-bot-daemon/api.sock http://localhost/daemon/versions
```

### The group, for scripts

A member of `garam-bot-users` reaches the socket by the group. The unit's start script reads the members once, so add one, restart the daemon, and start a new login session for that account:

```sh
sudo usermod -aG garam-bot-users <name>
sudo systemctl restart garam-bot-daemon
```

A member stays admitted until the next restart after leaving the group, whatever `--revoke` removed. An account whose primary group is `garam-bot-users` is not among the members the script reads.

## Uninstall

```sh
sudo apt-get remove garam-bot-daemon   # Debian, Ubuntu; purge also removes /etc/garam-bot
sudo dnf remove garam-bot-daemon       # Fedora
sudo pacman -R garam-bot-daemon        # Arch
```

Removal stops and disables the service. A purge of the Debian package, and the removal of the rpm or the Arch package, also forget who was admitted. The accounts, the groups, the state directory, the login folder and the workspaces' containers and volumes stay. To remove the state and the accounts:

```sh
sudo rm -rf /var/lib/garam-bot-daemon
sudo userdel garam-bot
sudo groupdel garam-bot-users
sudo groupdel garam-bot   # where userdel did not already remove it
```

A drop-in installed under `/etc/systemd/system/garam-bot-daemon.service.d/` stays; remove it with `sudo rm -r /etc/systemd/system/garam-bot-daemon.service.d`. A release before this one made a `docker` group where no engine was installed; where none is, `sudo groupdel docker` removes it.

## Test the packages

`make test-packages` installs the .deb and .rpm in a privileged Debian and Fedora container that boot systemd, verifies the unit, starts the service, reaches the socket as a member and not as another account, admits and revokes an account whose process was already running, through `pkexec` too, checks that the daemon itself refuses a revoked member of the group, checks that the running daemon holds no `docker` gid where an engine's group exists, checks the polkit action, checks that installing again does not admit `garam-connector` again, and removes the package.

`make test-package-arch` installs the Arch package in an unprivileged container that runs no systemd, and checks the files, the account and groups `systemd-sysusers` makes, that it makes no `docker` group, and the unit, without starting the service. It also upgrades an install whose `garam-bot` is in `docker`, with and without containers in `daemon.env`, and checks that the account leaves the group and that the drop-in is installed, and verifies, only where containers are given. A privileged Arch container, or systemd inside one, is not run on this host. It configures no workspaces.
