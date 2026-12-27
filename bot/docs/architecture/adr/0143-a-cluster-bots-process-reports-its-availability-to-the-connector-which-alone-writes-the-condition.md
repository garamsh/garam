# ADR 0143: A cluster Bot's process reports its availability to the connector, which alone writes the condition

> Status: accepted
> Date: 2026-12-27

## Context

- ADR 0046 decides that a Bot's place writes interface 1's `Available` condition from what the Bot's process reports, and ADR 0047 gives the report a call, interface 9's `PUT .../bots/{name}/availability`. The daemon serves it at a PC.
- At a cluster the manager gives each Bot a Pod of its own and its Bot as a file, so such a process reads no assignment. Interface 9 had no host of that form.
- Only the process knows that its workspace, its model or its messages keep it from working. Only the place knows that the process ended or fell silent.
- A workspace no node has room for was pending with the scheduler's words, which name nodes and count them, and its Bot read `WaitingForWorkspace` like one that starts in a minute.

## Decision

1. **A host given its one Bot as a file reports that Bot's availability and calls nothing else of interface 9** (HOST-2, release 0.13.0). `garam-bot run` takes `--hosting-url` beside `--bot-file` for it. No answer of the server, and no missing one, keeps the Bot from running.
2. **The connector serves that call and alone writes the condition of a Bot garam declared.** The manager writes `NotFromGaram` on the others, as before.
3. **The credential alone says whose report it is.** It is the Pod's ServiceAccount token for the audience `garam-hosting`, bound to the Pod and proved by the process's key. A report under another name is refused `unknown_bot`, and nothing is written.
4. **The condition ages at the connector** by interface 9's REP-3: `Unresponsive` where the latest report is more than 60 seconds old, `Starting` before a container's first and `Unresponsive` where none came in 120 seconds, and the termination's reason or `Stopped` where the container ended. A report counts for the container that sent it. A connector that starts again leaves a condition as it is for 120 seconds from its first pass over the Bot, since a process whose reports failed tries again up to 60 seconds apart. It counts them by its own clock and not from the container's start, which is its node's.
5. **A Pod that was given no such credential is not judged.** Its process says nothing, which is no word on whether it works, so the Bot carries no `Available`.
6. **A workspace no node has room for is pending with the reason `no-room`** (interface 3 LIFE-9, release 0.18.0), and its Bot reads `Queued`, which STA-2 widens to it (release 0.19.0). Neither repeats the scheduler.
7. **A writer of the condition says so to the reader suite** (`Readers.SetsAvailable`), which then fails it where the condition is absent. The connector's own implementation runs the suite.

## Rejected

- **The connector reading the process's status file through `exec`:** it would hold `pods/exec` in the Bots' namespaces, which operator ADR 0099 keeps from it.
- **The manager judging from the Pod's readiness:** it learns no reason, and takes no call from a Bot.
- **A reason of its own for `no-room`:** a reader of an earlier release does not know it, and `Queued` already says that the Bot waits for room.

## Consequences

- An upgrade of the manager changes each Bot's Pod template, so every running Bot starts again once.
- The connector lists Pods in the Bots' namespaces and reads them in the agent-sandbox namespace, for the reasons of decisions 4 and 6.
- A process of this release beside a connector of an earlier one is answered 404, runs on and tries again.
- `DiskFull` is still written by no connector: no provider measures a full data volume.
