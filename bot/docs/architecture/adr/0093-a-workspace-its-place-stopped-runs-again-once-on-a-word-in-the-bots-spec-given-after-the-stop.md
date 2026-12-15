# ADR 0093: A workspace its place stopped runs again once, on a word in the Bot's spec given after the stop

> Status: accepted
> Date: 2026-12-15

Decided for garamsh/garam#2936, the lead's decision on the issue (2026-12-15), after ADR 0090 and garam#2902.

## Context

- ADR 0090 keeps a workspace its place stopped on its own stopped: interface 7's acquire, at the cluster and at the PC, answers it `stopped` with the place's reason and never starts it, so nothing at the place starts it again. garam tells the organization's owners and administrators of the stop (garam#2902), and the Bot stays without a workspace until someone at the place starts it by hand.
- garam reaches a cluster's connector only through declarations, an object's `apiVersion`, `kind`, `metadata` names and `spec` (cluster-connection DECL-7), and reaches a PC's daemon through the same declared Bot.
- A word to start, written once, is still there after the workspace ran again and was stopped again. Interface 3's status carried no time of a stop, so a reader could not tell a word given after the stop from one given before a later stop, and would undo every later stop.
- mvmd's Machine API stamps each event with its `time`, and its `status` event carries `stopReason` from the stop on (MA-64). A list or a read of a Machine carries no time.

## Decision

1. **The word is a Bot field, `spec.workspaceStart`.** Interface 1 release 0.13.0 adds it: the time someone answerable for the Bot last asked that a workspace its place stopped run again (START-1). It survives a restart of the connector or the daemon, since the Bot holds it, and garam's writer keeps it on a later write of the Bot that does not name it, so an edit of the Bot does not drop a word not yet acted on.
2. **A place's stop carries its time, `Status.StoppedAt`.** Interface 3 release 0.16.0 adds it, and the wire's `stopped_at`, a `google.protobuf.Timestamp`. The naru Machine provider takes it from the `time` of the `status` event that first carries the stop reason, and keeps it while the Machine holds the same reason at the same generation. A stop it learns of from a list or a read is stamped with the time it learned it, which is no earlier than the stop, so a stop it cannot time is never taken for an earlier one.
3. **Acquire starts the workspace where the word is after the stop.** Interface 7 release 0.10.0: where the workspace is stopped by its place and the Bot's `workspaceStart` is after its `StoppedAt`, acquire calls the provider's `Start`, at the cluster (`operator/internal/workspaceaccess`) and at the PC (`internal/daemon`). The start clears the stop, so the same word starts it once; a stop after the word has a later time and stays. Where the word is absent or not after the stop, the workspace stays stopped, as ADR 0090 has it.
4. **The connector and the daemon keep nothing of their own.** Each compares two values it reads, the Bot's and the provider's, so neither records which word it acted on.

## Consequences

- garam sets the field on the word of an owner or administrator of the organization alone (garam#2936's route), and a cluster operator who edits the Bot can set it too, which is the same authority over the Bot.
- A cluster whose interface 1 definitions are of a release before 0.13.0 refuses a Bot that carries the field under strict field validation, as for any field newer than the cluster. garam does not yet read a cluster's release, so a start asked for a Bot on such a cluster holds that Bot refused until the cluster moves to 0.13.0.
- A word given after a stop but before the provider learned of it from a list, as after the provider's restart, does not start the workspace: the person asks again.
- The other providers never stop a workspace on their own and answer no time, as before.

## Declined

- **A counter in the Bot's spec that the connector compares with one it records on the Bot's status.** It needs no interface 3 field, but adds a status field that the connector writes and a PC's daemon has no Kubernetes status to keep, and a reset of the status would start a workspace again on an old word.
- **A new call from garam to the connector.** The connector only pulls, and a command channel is a new protocol surface for one word.
