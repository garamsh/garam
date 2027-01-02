# ADR 0503: A daemon that fetches the engines turns no bot's isolation off

> Status: accepted, not built; supersedes in part, where the daemon
> fetches the engines,
> [ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)
> (that a bot's owner turns its isolation off at that PC)
> Date: 2027-01-01

## Context

A daemon that fetches the engines
([ADR-0502](./0502-on-macos-the-daemon-fetches-each-engine-from-its-maker-when-the-person-asks-by-a-list-garams-release-carries.md))
keeps one copy of each, which every bot of the place runs and none is
checked again before it runs. A bot in a sandbox is shown that copy
read-only. A bot with no sandbox runs as the daemon's own account, and
so could rewrite what the others run.

## Decision

1. **A daemon given a folder of engines turns no bot's isolation off.**
   It answers each bot as one whose isolation cannot be turned off
   (ENGINE-7).
2. **A bot whose owner turned it off before does not run,** and its
   messages answer the reason `isolationRefused`, until the owner turns
   its isolation on. It is not run in a sandbox in silence.
3. **It applies to a PC whose daemon is given the folder,** which is
   garam's Linux on a Mac (ADR-0502). On a Linux PC the daemon is given
   none, and ADR-0451 stands as it is.

## Consequences

- A person who wants a bot with no isolation cannot have one where
  engines are fetched.

## Signs the decision was wrong

- Each bot is given its own copy of the engines, or an engine's files
  are kept where the daemon's account cannot write them, and the refusal
  guards nothing.
