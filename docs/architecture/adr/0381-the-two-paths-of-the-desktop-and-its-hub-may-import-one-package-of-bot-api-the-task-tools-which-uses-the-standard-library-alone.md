# ADR 0381: The two paths of the desktop and its hub may import one package of bot/api, the task tools, which uses the standard library alone

> Status: accepted; decision 1 added to by
> [ADR-0389](./0389-a-bot-on-a-cluster-sends-reads-and-writes-by-the-hub-tools-a-registered-bot-of-a-pc-has-from-one-package-of-bot-api.md)
> Date: 2026-12-22

Adds an exception to
[ADR-0202](./0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md)
decision 3 and
[ADR-0219](./0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)
decision 2.

## Contents
- Context
- Decision
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

A bot works tasks with nine tools
([ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
decision 13), served by the desktop's hub and by a cluster's connector,
which is under `bot/`. The code that quotes what others wrote, so that
no bot reads it as an instruction, is a security boundary, and both need
it.

`bot/` imports no package of garam outside itself, and garam outside
`bot/` imports `bot/api` alone
([ADR-0218](./0218-garam-absorbs-garam-bot-under-bot-and-the-daemon-boundary-becomes-a-module-boundary.md)
decision 3), so `bot/api` is the one place both can import. ADR-0202
keeps the account's path from importing `bot`, so that no token of one
path reaches the other, and ADR-0219 keeps the hub's packages from it,
so that they hold no type of the daemon.

## Decision

1. **`internal/account` and the hub's packages may import
   `bot/api/tasktool`**, that package by its exact name: neither a
   package under it nor any other of `bot/api`.
2. **`bot/api/tasktool` imports the standard library alone.** Nothing
   that carries a token, a connection or a type of the daemon can come
   with it, which is what both rules are for.
3. **Both are held where the rules are**, by the tests of
   `garam-desktop/internal/boundary`.

## Rejected alternatives

- **The package in `lib/cowork`.** The cluster's connector could not
  import it.
- **A copy on each side.** A fix to the quoting in one would leave the
  other open.
- **Letting all of `bot/api` through.** It holds the daemon's own types,
  which the two rules keep out.

## Consequences

- A tool that needs more than the standard library takes it through the
  package's `Tasks` interface, which each side implements.
- The bounds the tools' schemas state are `lib/cowork`'s, which the
  package cannot import: a test of the hub holds the two together.

## Signs the decision was wrong

- A second package of `bot/api` asks for the same exception.
- What the tools need no longer fits an interface each side implements.
