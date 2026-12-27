# ADR 0078: The place answers whether the host sandbox runs in developer mode, and an administrator sets it through a polkit action of its own

> Status: accepted; [garam ADR-0451](../../../../docs/architecture/adr/0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md), not built, replaces developer mode with a setting of one Bot
> Date: 2026-12-12

## Context

Developer mode runs the host sandbox's workspaces with no sandbox (ADR 0220 decision 4). It is the start flag `--sandbox-developer-mode`, which the packaged unit takes from `daemon.env`, a file only root writes, and the daemon reads it at its start. No call reported it, so the desktop app could not show whether a PC's daemon runs in it, and the app had no way to change it: its only privileged calls are the polkit actions that start the unit and admit a person (ADR 0057).

Rejected: having the app run `pkexec` on a shell or an editor, which a polkit action cannot bind to one effect; and having a call of interface 12 turn it on, since a flag that removes the sandbox must not be reachable by a declaration or by an admitted peer who is not an administrator (ADR 0220). Also rejected: a systemd drop-in or an `Environment=` line, because writing either needs the same root write plus a `daemon-reload`, and a drop-in the package does not own survives its removal as the flag file would.

## Decision

1. **The place answers it.** Interface 12 release 0.14.0 adds `developerMode` to the place's answer (PLACE-2), written in every answer and true only while the daemon links the host sandbox and was started in developer mode. It is fixed for a run.
2. **A file turns it on at the next start.** The packaged start script adds `--sandbox-developer-mode` where `/etc/garam-bot/developer-mode` exists. Root alone writes the file. A flag given in `daemon.env` stays given when the file is removed.
3. **`garam-bot developer-mode on|off` writes or removes the file and restarts the unit,** run as root, and takes no path. A polkit action of its own, `sh.garam.bot.developer-mode`, bound to the program and its first argument as the admit action is, lets an administrator run it through `pkexec` after authenticating. The call changes nothing else.
4. **The package's removal deletes the file.** The deb and rpm removal script and the Arch one remove `/etc/garam-bot/developer-mode` on a removal, a purge or rpm's final removal, and an upgrade leaves it. The file is not a configuration the person keeps: left behind, it would bring a reinstalled daemon up with no sandbox, so turning the sandbox off stays an explicit administrator choice each install. The install tests check that a removal leaves no such file.

## Consequences

The desktop app reads the state from the place and changes it with one administrator's password. A restart ends every workspace's process of the host sandbox and starts the ones recorded as running again, so a task in progress is interrupted; the app says so before it asks. A daemon of an earlier release is not read for it. No interface call and no declaration can turn it on, as before.

## Signs the decision was wrong

People turn it on and forget it, which wants a limit on how long it lasts; a PC without polkit needs it set too; or a second flag of the daemon needs the same route and the action wants a name per flag.
