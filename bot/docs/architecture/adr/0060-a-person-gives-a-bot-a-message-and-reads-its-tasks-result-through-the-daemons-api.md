# ADR 0060: A client gives a Bot a message and reads its task's result through the daemon's API

> Status: accepted
> Date: 2026-12-11

## Context

garam's desktop app is to let the owner of a place chat with a Bot of that place (garam ADR-0219). Interface 12 declared Bots and reported their activity, but no call gave a Bot a message or answered what its task said. A host writes each task's outcome and the text of its `message` events under `/run/garam-bot`, which no client of the daemon reaches, and interface 10 serves them as A2A to a party that holds the Bot's inbox.

The alternatives were to have the host report results over interface 9, to have the app run `garam-bot send` and read the host's files, or to keep a record in the daemon's state directory that the daemon and its host child share.

## Decision

1. **Interface 12 release 0.5.0 adds messages.** `PUT`, `GET` and `DELETE` on `/daemon/v1alpha1/objects/Bot/{name}/messages/{id}` give a Bot a message, read how its task ended, and take it (MSG-1 to MSG-8). The client chooses the identifier, which follows the inbox's rule for a task's.
2. **The record is a file the daemon and its host child share.** The daemon writes a waiting record under its state directory before it puts the message in the Bot's inbox. The driver adds the outcome and the text of the task's `message` events before it acknowledges the message, so a message whose record is done is acknowledged without running again. Interface 9 is unchanged.
3. **A record is kept until the client takes it,** across restarts of the daemon, and is dropped with its Bot. A result is at most 1 MiB, the rest cut. Taking a message drops its content and result and keeps its identifier, which is not given to that Bot again: a task that ran under it would end the new message with no run.

## Consequences

A client chats with a Bot with no access to the host's files, and a result a client was not running to read is still there. A client that never takes its messages grows the state directory without bound, and each taken one leaves a small record until its Bot is deleted. A client chooses a new identifier for each message. A result is one text, so a client sees nothing of a task until it ends. A host that does not share the daemon's state directory, a cluster's, keeps no record by this path.

## Signs the decision was wrong

A client needs a task's output while it runs, or a controller's connector needs results from a host on another computer, and a second path beside this one is built for either.
