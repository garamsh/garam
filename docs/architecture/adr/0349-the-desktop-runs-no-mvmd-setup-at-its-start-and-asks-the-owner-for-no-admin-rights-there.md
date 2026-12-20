# ADR 0349: The desktop runs no mvmd setup at its start and asks the owner for no admin rights there

> Status: accepted
> Date: 2026-12-20

Drafted for the cleanup of decisions that outlived their code (cupa's
check of 2026-12-20). 0348 is the last on `dev` when this is written,
so this takes 0349.

## Context

- **ADR-0263 decision 1** had the app run `pkexec /usr/bin/mvmctl setup
  single-host` once, at its first start with mvmd installed, and keep
  what it came to in `hub.db` (`mvmd_host`).
- **Its reason is gone.** The app runs the egress gateway on its own
  (garam-bot ADR 0096), calls no Machine API and holds no caller
  certificate (#3035, #3060), and no workspace kind is mvmd's (#3034).
  The setup had nothing left to set up for the app.
- **The owner's decision of 2026-12-16** is that the desktop runs bots
  in the OS sandbox (bubblewrap, hostworkspace) by default and that a
  microVM comes in the next edition.
- **Rule 2 of the index** says a changed decision means a new ADR that
  supersedes the old one.

## Decision

1. **The desktop runs no mvmd setup and no `mvmctl`.** At its start, and
   at no other time, it runs no program through `pkexec` for mvmd, keeps
   no record of what a setup came to, and offers the page no way to turn
   one on. The `mvmd_host` table is dropped (store migration 0057).
2. **The app's start asks the owner for no admin rights.** The admin
   prompts that remain are the bot daemon's own (`pkexec garam-bot ...`
   in `internal/app/daemon.go`), each asked where the owner acts on the
   daemon.
3. **ADR-0263 decision 1 is retired.** Its decisions 2 to 4 stand as
   ADR-0296, ADR-0297 and ADR-0314 amend them.

## Consequences

- `internal/mvmd/`, `app.MvmdService` and `app.StartMvmd` are gone; the
  app's start runs the egress gateway and brings it in step with the
  hub.
- A microVM returns as a provider of its own (garam-bot ADR 0095,
  #3007), under an ADR of its own.

## Signs the decision was wrong

- A microVM provider comes back and needs the host set up by the app
  rather than by its package.

## Options considered

- **Keep the setup behind a settings button.** Nothing the app runs
  needs the setup now, so the button would turn on nothing.
