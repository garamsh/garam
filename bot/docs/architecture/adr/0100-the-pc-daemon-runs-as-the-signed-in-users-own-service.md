# ADR 0100: The PC daemon runs as the signed-in user's own service

> Status: accepted; built (garam#3006); the sentence of decision 1 that has the app enable the service and the package enable it for nobody superseded, for the `garam` package, by garam ADR-0359; `RestrictSUIDSGID` in the hardening of Built superseded by garam ADR-0360
> Date: 2026-12-16

Decided for garam#3006, which ADR 0099 needs first.

## Context

The packaged daemon is the system account `garam-bot` with `ProtectHome=yes`. It kept a person's files from the daemon, and it also keeps the engine's login from it, so logins were copied in through an administrator's action (ADR 0089).

## Decision

1. **On a Linux PC the daemon is a `systemd --user` service**, which the desktop app enables and starts (`systemctl --user enable --now garam-bot-daemon.service`). Its state is in `$XDG_STATE_HOME/garam-bot` and its sockets in `$XDG_RUNTIME_DIR/garam-bot`, both 0700. The package installs the unit under `/usr/lib/systemd/user/`, makes no account and enables it for nobody. Where the environment names `XDG_RUNTIME_DIR`, the daemon's own defaults are these folders and interface 12's socket defaults to `$XDG_RUNTIME_DIR/garam-bot/api.sock` (T-2, release 0.21.0), so a client of the same person finds it with no setting; where it names none, as for a system unit, they stay the system folders.
2. **Its sockets admit the same uid alone**, by the peer check the daemon already makes.
3. **The person's home is protected by each bot's sandbox** (ADR 0099), not by the daemon's account. Developer mode is the only way to run a bot with no sandbox.
4. **A PC with the system service is moved once, after the person agrees.** The old state is copied with an administrator's rights, the old service is turned off, and the old state is left in place. Where the app would start the daemon, finds `/var/lib/garam-bot-daemon` and the person's own state folder holds nothing, it starts nothing and asks. On a yes it runs `pkexec garam-bot system-state move <state folder>` under the polkit action `sh.garam.bot.system-state`: as root, the command copies into that folder only where it is the caller's own (`PKEXEC_UID`), empty and mode 0700, opened before it is checked so that it cannot be swapped, gives the caller every copy, stops the old unit and removes its `multi-user.target.wants` link. On a no the app starts the daemon empty, and once that daemon has written its state the app no longer asks.

## Built

- **Developer mode stays an administrator's choice.** The unit names `/etc/garam-bot/developer-mode` to `--developer-mode-file`, which the daemon reads once at its start, and only root writes the file (ADR 0078). `garam-bot developer-mode`, run through `pkexec` or `sudo`, restarts the user unit of the caller that `PKEXEC_UID` or `SUDO_UID` names, with `systemctl --user --machine=<account>@`.
- **The unit holds only the hardening that needs no privilege:** `NoNewPrivileges`, the system call, address family and namespace filters, `RestrictRealtime`, `RestrictSUIDSGID` and `LockPersonality`. A user manager cannot give it a mount namespace of its own, and `ProtectHome` would hide the login it exists for.
- **The start script, the `garam-bot` account and groups, and the containers drop-in are gone.** The socket admits the daemon's own uid alone, so no group or admitted uid is given. A container workspace reaches an engine the person reaches already, such as their rootless Podman.
- **garam's host connector does not reach the socket.** It is a system service of its own account; garam#3017 moves it.
- **The `pkexec` engine login import** still writes the system service's folder until garam#2994 removes it; the person's daemon reads `$XDG_STATE_HOME/garam-bot/engines`, where a moved state brings the logins the old service held.

## Consequences

- The login import through `pkexec` (garam ADR-0306, ADR 0089) has no use and is removed (garam#2994).
- Bots run while the person's session does, unless they turn lingering on.
- A fault in the daemon itself now has the person's rights, so a parser of a bot's output there is reviewed as one that runs on the person's files.

## Rejected

- **Keep the system account and bind the person's login folder into it.** The account would need rights in every person's home, and files an engine renews would end up owned by another account.

## Signs the decision was wrong

- People expect their bots to run while nobody is signed in, and lingering does not answer it.
