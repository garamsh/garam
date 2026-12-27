# ADR 0351: The desktop offers no container as a workspace kind and shows no choice while the host sandbox is the only one

> Status: accepted; amended by
> [ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)
> (a bot's isolation is a choice the page shows), not built
> Date: 2026-12-20

Drafted for #3161, which carries the cleanup of decisions that outlived
their code (cupa's check of 2026-12-20, bundle B). 0350 is the last on
`dev` when this is written, so this takes 0351.

## Context

- **ADR-0220 decision 2** names the host sandbox as the default and a
  container or a microVM as a choice, set per bot and for the PC.
- **The owner's decision of 2026-12-16** is that the desktop runs bots
  in the OS sandbox (bubblewrap, hostworkspace) by default and that a
  microVM comes in the next edition. Of the two choices, the microVM
  returns as a provider of its own (garam-bot ADR 0095, #3007) and
  ADR-0349 and #3034 took the mvmd kind out; the container is the one
  left that no edition plans to keep.
- **The choosing device is not the container.** `SetWorkspaceKind`, the
  PC's default kind, the workspace kind a registered bot's offer
  carries and the isolation display are what a microVM kind will use;
  deleting them and writing them again would buy nothing.
- **Rule 2 of the index** says a changed decision means a new ADR that
  supersedes the old one.

## Decision

1. **The desktop's workspace kinds are the host sandbox alone.**
   `place.Kinds` and `participant.WorkspaceKinds` list `host-sandbox`;
   the container kind, its runtime name and the class a container bot
   was declared in leave the app. A bot or a registered bot that named
   a container follows the PC's default, and a default of a container is
   the host sandbox again (store migration 0058).
2. **The choosing device stays.** The core keeps `SetWorkspaceKind`, the
   PC's default, the offer's `workspaceKind` and the isolation display.
3. **Where one kind is all there is, the page shows no choice.** The
   bot's workspace setting, the default's select in Settings and the
   kind choice of a registered bot's offer are not drawn; Settings >
   This PC says that bots work in an OS sandbox, and the isolation
   display reads "OS sandbox". The choices return with a second kind,
   with no further change to the page.
4. **ADR-0220 decision 2 is superseded in its container choice.** Its
   host sandbox default, its developer mode and its microVM choice
   stand.

## Consequences

- A bot that was declared in the daemon's `container` class keeps that
  class there until it is re-declared; the app lists it as a bot of a
  class it did not make and sends its requests as such, with no gateway
  (`place.ThroughGateway`).
- The login place of a bot that works apart from the PC is derived from
  the kind not being the host sandbox, so a microVM kind signs in inside
  its workspace with no further change.

## Signs the decision was wrong

- A person asks for a container on a desktop PC, and the host sandbox
  cannot do what they ask of it.

## Options considered

- **Delete the choosing device with the kind.** Rejected: the microVM
  needs it again in the next edition.
- **Keep the container kind and hide it.** Rejected: a kind no page
  offers still has to be run, tested and kept in step with the daemon.
