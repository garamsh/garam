# ADR 0386: Every bot of a connected cluster is served `hub`, declared or not, and garam tells every bot who it is

> Status: accepted
> Date: 2026-12-23

Supersedes
[ADR-0383](./0383-a-bot-declared-on-a-cluster-works-tasks-through-its-places-connector-which-holds-its-garam-token-and-gives-the-workspace-a-tool-token.md)
decision 2's "declared as the Bot's controller-mode tool `hub`". The rest
of ADR-0383 stands. ADR-0377 holds no sentence this changes: its
decision 13 has the tools served by the hub, and names no declaration.

## Context

A bot declared on a cluster was given the task tools only where its
declaration named `hub`. The web's forms wrote it, so a bot declared
before them had none until someone saved it again. A bot asked its name
answered with the name of the program that runs it.

A change of the bot image empties `/workspace` (garam#3319).

## Decision

1. **The connector serves `hub` to every bot it applied from a
   declaration of its record**, whether or not the declaration names it.
   Nobody turns it on, and a bot already declared is not written again.
   A declaration that names it is answered one entry.
2. **The name `hub` is garam's at a connected cluster.** A declared tool
   of that name with a server of its own is not reached there. A cluster
   with no garam connection is as before.
3. **garam replaces no Pod for it.** Replacing a bot's Pod cuts the
   work it is doing, which may then run twice, and a bot with no
   controller binding loses its message inbox. A running bot takes `hub`
   up when its Pod is next made, and the manager's Pod template is the
   previous version's, which a test holds. The workspace outlives its
   Pod.
4. **The connector says it does.** A report carries `connector.hub`
   (cluster-connection REP-17), and where a cluster's does not, the web
   goes on naming `hub` in the declarations it writes, as an earlier
   connector serves it only to those.
5. **The connector may name the record to its bots.** A declarations
   answer carries the organization's and the cluster's names
   (cluster-connection release 0.19.0). A bot declared on a cluster has
   no name but its declared one: it holds no bot record, which is what
   renaming writes.
6. **garam tells each bot who it is as the instructions of the `hub` MCP
   server**: its name, role, organization, owner and where it runs, that
   it is in garam, its garam tools and that it has no tool that makes a
   bot. `bot/api/tasktool` words it for a cluster and a PC alike. The
   bot's own instructions are not touched. What a person wrote is given
   as values of a JSON object, on one line each, cut to 256 characters,
   and a value that reads as an address or an email is left out.
7. **A PC's daemon takes the words with the tool list** (interface 12
   release 0.27.0), from the desktop, which puts the list again where a
   name or a role changes.
8. **No bot image changes.** The connector, the manager, the tool proxy's
   relay, the daemon and the apps carry the whole of it.

## Rejected alternatives

- **The forms go on writing `hub`, and a migration adds it to the bots
  that lack it.** It writes declarations a person did not change, and a
  bot declared by the CLI is missed again.
- **The manager adds `hub` to each Bot's tool catalogue.** An earlier
  connector refuses a catalogue entry of a mode it does not know, which
  takes the bot's other tools with it.
- **The identity in the bot's instructions.** They are what a person
  wrote, and garam's words in them would be edited and saved back.
- **The identity in the bot image.** A new image empties every bot's
  workspace.

## Consequences

- A bot already running reads no new tool until its Pod is next made,
  for whatever reason that is.
- A server of its own named `hub` stops being reached at a connected
  cluster.
- A harness that ignores a server's instructions does not learn who it
  is. Claude Code reads them; no run against a model has confirmed that
  it then answers with its name.
- A bot is told a changed name or role from its next task.

## Signs the decision was wrong

- A bot asked its name still answers with its program's.
- An organization needs a bot with no garam tools, which would ask for a
  setting that turns them off.
