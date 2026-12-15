# ADR 0100: The PC daemon runs as the signed-in user's own service

> Status: accepted; decided and not built (garam#3006)
> Date: 2026-12-16

Decided for garam#3006, which ADR 0099 needs first.

## Context

The packaged daemon is the system account `garam-bot` with `ProtectHome=yes`. It kept a person's files from the daemon, and it also keeps the engine's login from it, so logins were copied in through an administrator's action (ADR 0089).

## Decision

1. **On a Linux PC the daemon is a `systemd --user` service**, started and stopped by the desktop app. Its state is in `$XDG_STATE_HOME/garam-bot` and its sockets in `$XDG_RUNTIME_DIR/garam-bot`, both 0700.
2. **Its sockets admit the same uid alone**, by the peer check the daemon already makes.
3. **The person's home is protected by each bot's sandbox** (ADR 0099), not by the daemon's account. Developer mode is the only way to run a bot with no sandbox.
4. **A PC with the system service is moved once, after the person agrees.** The old state is copied with an administrator's rights, the old service is turned off, and the old state is left in place.

## Consequences

- The login import through `pkexec` (garam ADR-0306, ADR 0089) has no use and is removed (garam#2994).
- Bots run while the person's session does, unless they turn lingering on.
- A fault in the daemon itself now has the person's rights, so a parser of a bot's output there is reviewed as one that runs on the person's files.

## Rejected

- **Keep the system account and bind the person's login folder into it.** The account would need rights in every person's home, and files an engine renews would end up owned by another account.

## Signs the decision was wrong

- People expect their bots to run while nobody is signed in, and lingering does not answer it.
