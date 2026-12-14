# ADR 0089: An administrator gives the packaged daemon the owner's Codex or opencode login through a polkit action that takes the login on standard input

> Status: accepted
> Date: 2026-12-14

## Context

`garam-bot engine-login import HARNESS` copies the login the owner made with the engine's own command into the daemon's `--engine-login-dir` (ADRs 0064 and 0068). The folder is the daemon's account's, so the owner ran the import into a folder of their own and moved the copy as root, and the desktop app could only show that command (garam#2642). The package gave the daemon no engine login folder at all: an owner added `--engine-login-dir` to `daemon.env` by hand, and the folder the documentation named, `/var/lib/garam-bot/engines`, is read-only to the unit under `ProtectSystem=strict`.

The app's privileged calls are polkit actions bound to one subcommand of `/usr/bin/garam-bot` (ADRs 0057 and 0078). pkexec binds the program and its first argument and nothing after it, and it runs the program as root: run that way, the import as it stood would read root's home, run root's `opencode`, and write wherever `--dir` named.

Rejected: having root read the caller's engine folder from the home `PKEXEC_UID` names, or run `opencode auth export` as the caller, since either has root follow paths and programs the caller controls; a polkit action per harness, which pkexec cannot bind past the first argument either; and a call of interface 12, which would hand a login over the daemon's socket to any admitted peer, not to an administrator.

## Decision

1. **The package names an engine login folder.** The start script passes `--engine-login-dir=/var/lib/garam-bot-daemon/engines`, in the unit's state directory, which the daemon's account owns and may write; an `--engine-login-dir` in `daemon.env` comes after it and replaces it. The daemon makes the folder at its start where the host sandbox is linked (ADR 0068), and the import makes it where it is not there.
2. **Run by pkexec, the import takes the login on standard input and no flag.** Where `PKEXEC_UID` is set, which pkexec always sets and a caller cannot clear, `garam-bot engine-login import codex|opencode` refuses every flag, reads one `auth.json` of at most 1 MiB from standard input (Codex's file, or what `opencode auth export` printed), and imports it as ADR 0064's import does, refusing what no account reader proves to be a login. Root reads no path of the caller's and runs none of their programs.
3. **It writes the packaged daemon's folder alone.** The folder is the last `--engine-login-dir` that `daemon.env`'s `DAEMON_WORKSPACE_FLAGS` and `DAEMON_EXTRA_FLAGS` give, in the order the unit passes them, else the start script's. The copy, and a folder the import made, are given the unit's account and group, `garam-bot:garam-bot-users`, without following a link; the modes stay 0700 and 0600, and nothing of the login is printed.
4. **A polkit action of its own.** `sh.garam.bot.engine-login`, in the package's policy file beside the admit and developer-mode actions, is bound to `/usr/bin/garam-bot` and the argument `engine-login`, and asks for an administrator. The install tests run it through `pkexec` with a login on standard input, check the copy's owner and modes, and check that it refuses a flag.
5. **Outside pkexec nothing changes.** Run as the owner, the import still requires `--dir` and takes `--from`, `--as-account` and `--label`.

## Consequences

The desktop app gives the daemon the owner's login with one administrator's password and no terminal (garam ADR-0306). A packaged daemon whose host sandbox is linked now offers Codex's and opencode's device sign-in through the app as well, since it has an engine login folder by default. An import replaces the engine's first login; a further account is still added from the command line. An owner who named a folder in `daemon.env` keeps it, and the pkexec import writes there.

## Signs the decision was wrong

Owners want the app to add further accounts, which wants the action to take a label; a harness gains a login of more than one file, which standard input as one file cannot carry; or the settings file grows flags the import's reading of `daemon.env` misreads, which wants the daemon to report its folder instead.
