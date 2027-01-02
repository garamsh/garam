# ADR 0445: A bot's engine is what its declaration names, and a new bot's default is the server's setting

> Status: accepted, not built; superseded in part by
> [ADR-0526](./0526-a-new-clusters-bot-takes-the-default-engine-only-where-its-cluster-runs-it-and-garam-says-which-engine-takes-skills.md)
> (decisions 2 and 3: where the setting is applied, and what a client
> reads)
> Date: 2026-12-27

## Context

- **garam may come to run another engine on a cluster.** Its owner wants
  new bots to be able to take it by default, and no bot already made to
  change by that.
- **A declaration names its engine** in `spec.agent.harness`, which
  interface 1 requires and admits as any label, with no list. Screens
  read one that names none as `claude-code`.
- **The default for a new bot was written into each client**, so
  changing it meant releasing every client.

## Decision

1. **A declaration's engine is what it names.** Where one names none, it
   is `claude-code`, and that reading does not change.
2. **The default for a new bot is one setting of the server**,
   `claude-code` where the operator sets none. It is applied once, when a
   Bot is declared anew and its `agent` names no `harness`: the server
   writes it into the object it keeps. A later generation is never
   filled in.
3. **A client reads the default** from `defaultEngine` of
   `listModelRoutes`, the read a form that makes a bot already asks, and
   preselects it.
4. **An engine's name is open.** No schema, screen or store lists the
   names a server or a client accepts. One that does not know a name
   shows it as it stands and keeps it on a write.

## Consequences

- Changing the default is a setting of one server, and no bot already
  declared moves.
- A cluster that has no workspace image for the engine runs no workspace
  for the bot, and the bot says it cannot be used (bot ADR 0140). An
  operator sets the default only to an engine the clusters can run.
- A desktop bot's engine is chosen on its PC and does not read this
  setting.

## Signs the decision was wrong

- Organizations need different defaults, and ask for the setting on the
  organization.
- A client that makes bots and lists no model routes needs the default.

## Options considered

- **An absent engine means the server's current default.** Rejected:
  changing the setting would change bots already made.
- **The default on an operation of its own.** Rejected for now: one
  value does not earn an operation and its authorization, and the form
  that needs it already reads the model routes.
- **A value of each client's own.** Rejected: clients released at
  different times would make different bots.
