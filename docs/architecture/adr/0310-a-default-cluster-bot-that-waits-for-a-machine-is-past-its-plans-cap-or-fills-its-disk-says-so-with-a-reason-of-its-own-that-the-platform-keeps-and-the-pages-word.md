# ADR 0310: A default-cluster bot that waits for a machine, is past its plan's cap or fills its disk says so with a reason of its own, which the platform keeps and the pages word

> Status: accepted
> Date: 2026-12-15

Drafted for #2743, #2744 and #2747. It completes what
[ADR-0247](./0247-the-default-cluster-runs-on-plan-settings-keeps-the-home-ip-and-the-hosts-clean-and-holds-an-organizations-ai-key-sealed-for-its-gateway.md)
decision 1 decided and
[ADR-0283](./0283-the-default-cluster-manager-hosts-each-bot-in-one-mvmd-machine-of-its-own-under-a-cap-of-six-with-a-queue-and-a-refusal-that-creates-nothing.md)
left without a producer the pages can read: the cluster's queue, the
plan's cap of concurrent bots and the plan's disk for each bot.

## Context

- **The queue was built and named nothing of its own.** ADR-0283 holds
  the cluster at its cap and orders the rest, and reports a queued Bot as
  interface 1's `WaitingForWorkspace` with its position in the message.
  That reason also means a workspace that is not ready for any other
  cause, the pages read reasons and never the message (REP-9 makes the
  message display data), so neither the desktop nor the console could
  say that a bot waits in a queue, nor where. A freed place reached the
  next Bot only on its 15-second poll.

## Decision

1. **A queued Bot reports STA-2's `Queued`.** Interface 1's release
   0.12.0 adds the reason `Queued`: the place holds the Bot back until
   its cluster has room for its workspace, and the condition's message
   carries its place as `position N of M`. The manager writes it on
   `Available` and on `Running`; the platform takes it as a reason
   STA-2 names; the desktop words it in English and Korean with the
   position read from that phrase, and the console words it without. A
   reader of an earlier release acts on the condition's `status` alone
   (VER-2). This supersedes ADR-0283 decision 7's use of
   `WaitingForWorkspace` and its declined "a new condition reason".
2. **A freed place wakes the queue.** A pass of the manager that
   deletes a Machine wakes every Bot whose `Running` reason is `Queued`
   through a channel source of the Bot controller, so the first of the
   queue takes the place at once; the order stays ADR-0283's, derived at
   each pass. The 15-second poll stays for a process that ended.

## Consequences

- The queue's position is part of interface 1's contract, in the
  message's words `position N of M`, so a reader may parse it; the rest
  of the message stays display data.

## Declined

- **A structured field for the position.** A Kubernetes condition has
  none, and a status field of the Bot would be a new member of
  interface 1 for one reason's sake.
