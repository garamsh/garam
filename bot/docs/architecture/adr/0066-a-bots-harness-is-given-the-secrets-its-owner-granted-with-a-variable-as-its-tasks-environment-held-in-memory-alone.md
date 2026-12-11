# ADR 0066: A Bot's harness is given the secrets its owner granted with a variable as its task's environment, held in memory alone

> Status: accepted
> Date: 2026-12-12

## Context

garam's hub keeps an owner's secrets in the system keyring, and the owner gives one to a Bot either to use through the hub alone or with an environment variable its own code reads (garam#2507). The second needs the value inside the processes the Bot's harness starts. No interface carried it there: a message reaches the host child through the inbox, a file under the daemon's state directory, and a session's spec is fixed when it opens, so neither can carry a value that must never be written and must stop with the grant.

The alternatives were to put the variables in the message's inbox file or the daemon's state, which writes the value to disk; to give them in the session's spec, which outlives a grant taken back until the session is opened again; or to have the host child ask the hub, which interface 9 does not reach and a cluster's host could not.

## Decision

1. **A message carries its environment.** Interface 12 release 0.8.0 adds `environment` to the body that gives a message (MSG-9). The client reads its Bot's granted variables from the keyring when it gives each message, so a grant taken back or a secret removed is in no message given after, and a message given before keeps its own.
2. **The daemon holds it in memory alone.** It keeps a message's variables from the `PUT` until the message's task is done, the message is taken or its Bot deleted, and writes none to its state directory, the inbox, a log, an event or an answer. A daemon that restarts holds none, and a message given before runs without them.
3. **The host child reads it before each give.** Interface 9 release 0.4.0 adds `GET .../bots/{name}/messages/{message}/environment` (ENV-1 to ENV-3), keyed by the message's identifier, since a task's identifier on interface 9 is the host's own. The host gives no task while the call fails, reads a server of an earlier release's 404 as none, and holds the answer only until the task is given.
4. **The adapter gives it to the harness alone.** Interface 2 release 0.8.0 adds `environment` to a task (ENV-1, ENV-2). The adapter puts it in the harness process's scrubbed environment before its own variables, so one of its own of the same name wins, and keeps it with no task it holds or answers. An adapter whose harness runs on, as the ACP adapter's agent, starts it again for a task of another environment. A task given again with another environment is the same task (TASK-1). The host gives no task with an environment to an adapter before 0.8.0, which would refuse the member, and rejects the message instead.

## Consequences

A Bot's code reads a granted key as an ordinary variable, and the hub's grant decides it at each message. The value passes three processes in memory and touches no file of garam-bot's. A daemon restart between a message's give and its task's run loses the variables; the task then runs without them. The ACP agent loses its conversation when a task's environment differs from the last one's. The harness's own processes, and anything they write, hold the value as any variable of theirs: what the Bot's code does with it is the owner's grant to make.

## Signs the decision was wrong

A Bot's tasks commonly run without variables after a daemon restart, and a client gives each message again to recover them; or a cluster's host needs the variables, and a second path to them is built beside this one.
