# ADR 0149: A run's processes, and its way to the place's own tools, end before another run begins

> Status: accepted
> Date: 2026-12-31

## Context

- garam ADR-0480 decision 12 has whatever a run started end with it, so that no process acts in a turn it does not belong to.
- A task's processes were found by an entry of their environment alone. A process that cleared its environment and left its parent was not found, and nothing told whether one was left.
- A workspace runs one adapter and one task at a time, and a harness may be kept for the next task.
- The same decision has a run reach the place's own tools by a way of its own, which ends with it. The token of such a tool named the bot and the tool alone, and stood until it expired, so one kept from a run was taken in the next.
- At a cluster a bot runs one task at a time: its process is a StatefulSet of one replica that takes one message after another, and its adapter answers a second task `busy`. At a PC a bot's runs may overlap.

## Decision

1. **The adapter is the parent of what its processes detach.** On Linux it asks the kernel for that (`PR_SET_CHILD_SUBREAPER`) before it starts any process. So all of a task's processes descend from the adapter, whatever they do to their environment, their group or their session. They run as its user, so it also has the kernel keep its memory from them (`PR_SET_DUMPABLE`), whatever the computer lets one process attach to.
2. **A task's processes are the descendants of the adapter but for those that carry the entry of a run that goes on.** The adapter drew that entry, so one a process wrote itself saves nothing. The adapter itself and, where the harness stays for the next task, the harness with what still descends from it are left too.
3. **Nothing begins while one is left.** The session's state is `ending`, a new state of interface 2 (release 0.21.0, LEFT-1). The adapter tries again each second, starts no task, forgets no conversation and takes no new session until none is left. A list of processes in which the adapter does not find itself says nothing, and counts as one left. So does a list that shows a process the one before did not, one that has ended included: a process that starts the next and ends is in no list while it runs, and what it leaves is.
4. **The end of a task is told before that.** `taskDone` comes as soon as the harness has ended, since a stop must be told at once. A caller that has to know that nothing runs any more reads the state.
5. **A session with a home has an agent of its own for each task,** which ends with the task as Claude Code does.
6. **What does not end for five minutes ends with its sandbox,** where every process of the sandbox ends with the adapter: in a container, whose first process it is, and in a sandbox at a PC, which says so to it (`GARAM_BOT_OWN_PROCESSES`). A bot whose isolation is off shares the computer's processes, so there the state alone says it.
7. **An adapter says whether it can know** (`info`'s `seesLeft`). One that cannot see processes reads `idle` as before, and a caller does not take that for the end of a task's processes.
8. **What the adapter hands a harness in the session's own folder is written anew before each run:** the list of tool servers, the services' placeholders and the git identity. So a run cannot choose there what the next one's harness starts.
9. **A run reaches the tools the place serves itself by a way of its own** (interface 7 release 0.20.0, WAY-1 to WAY-3). The bot's process draws a way's name for each run, opens it once nothing of the run before is left, writes its tokens in the workspace, and ends it when the run has ended. The connector refuses each of its tokens from then on, though none has expired, and looks once more just before it hands a call on, so a call whose body comes late is not made.
10. **An end names the way it ends.** It leaves the bot's other ways open, though a cluster has one at a time, so the same calls serve a place whose runs overlap. Opening a way ends none.
11. **The connector holds the ways that are open, in memory, and never those that ended.** A token names a value drawn when its way was opened. So a start of the connector ends every way, and a name used again opens a new one. Nothing an ended way had is taken again, and no record of ended ways has to be kept.
12. **A bot's process that starts ends every way of the bot first,** since the way of a process before it is unknown to it. It does so at the end of a run that a process before it gave, too. A run it finds going on is given a new one.
13. **A tool that manages an organization is offered only by a way.** Where the connector does not know ways, or the adapter cannot say when a run's processes have ended (before interface 2's 0.21.0, or where the system shows it none), the bot has the tools it had, by the tokens of before, and none that manages an organization. No such tool is served yet, and the first one brings the check.
14. **The tools of servers a bot declares are not reached by a way.** Their tokens are the tool proxy's (interface 8's TOKEN-2), live an hour at most as before, and manage nothing of the organization.
15. **A way says which run of garam's it is** (garam ADR-0481 decision 18, interface 7 release 0.21.0). The bot's process passes the ID garam gave with the message as it opens the way, and nothing in the workspace ever says one. The connector puts it, as the claim `bot_run`, in each assertion it signs for the run:
    - for a tool of `hub`, the run of the way the call came by;
    - for a service the egress gateway asks a token for, the run of the bot's open way, since the gateway names a workspace and no run. Where one names a run and another none, or two name different ones, no token is asked for.
16. **garam alone decides whether a call of no run is served.** The connector asks for its token without the claim and passes garam's answer on. garam takes such a token until the cluster first names a run, and refuses it from then on (`bot.no_run`) until an administrator lets the cluster go back. A connector that remembered it too would go on refusing after that. The bot's process is no run, and its own token, which it asks garam for its next message with, names none. garam answers that same token to a call of `hub` that names no run and sends or reads messages, and refuses it at their routes. The connector keeps no token past the call it was asked for.
    - A bot whose calls never name a run is refused for good once another bot of its cluster names one: its place issues no tools of the connector, or its adapter cannot say when a run's processes have ended (decision 13). It is not told to wait for the next message, and the connector's log warns once of each bot garam refuses so.
17. **The gateway is given a run's token for ten seconds.** It keeps a token by its workspace, up to five minutes, and would send one run's in the next, where garam refuses it. The token itself lives as garam says. So a request may be refused within ten seconds of a run's end.
18. **A refusal for the run is never told as a missing right.** Where no token can be had for the run, the token broker answers the gateway `UNAVAILABLE` and not `PERMISSION_DENIED`. A tool that garam answers `bot.run_over` tells the bot that its work has ended. A service that asks garam of a run passes that reason on to its client.

## Consequences

- A process that cannot be killed holds its bot until it goes, or its sandbox ends. The session reads `ending`, also while a task waits, the adapter's log names the process, and after ten seconds the bot's status and availability say that no task runs.
- This ends processes and not what a run wrote. A script, a note of the bot's memory or a repository's git configuration that a run left on the volume is there for the next run, which may start it. What marks such a run's work is garam ADR-0481's.
- Where the system has neither, as macOS has not, the harness's process group is ended and nothing else is known. There a process that left the group outlives its task, and the adapter says that it cannot know.
- A kept harness's own tool servers go on between tasks, as the harness's are.
- A run costs the bot's process one call to open its way, one write and one call to end it. While the connector cannot be reached no run begins that has such a tool, as none began without its session's tokens.
- An end that cannot be delivered is tried again until it is, and before the next run. Until then the way's tokens stand, ten minutes at most past the last answer.
- A connector that starts again leaves a run in hand without its tools until its way's tokens are written anew, as it did the session's. The services it reaches through the gateway are refused meanwhile, where garam takes no token of no run: about 400 seconds at most, two thirds of a token's life.
- `garam-bot daemon` marks no tool as reached by a way, and its runs' tools at a PC are as before.
- A service a bot uses all through a run costs garam an exchange each ten seconds. A run that begins within ten seconds of the end of the one before may have a request refused that takes the token kept from it; the gateway asks for another after that. sluice v0.1.0-dev.15 has a call by which the gateway is told to drop a bot's tokens, and the connector does not make it yet.
- The ten seconds are a time the connector's clock gives and the gateway's clock reads. A gateway ten seconds ahead refuses every token of a run as expired, and one behind keeps it longer by as much. Their clocks have to agree within a few seconds.
