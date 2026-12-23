# ADR 0132: Name the Bot of a usage event by the UID of its workspace's Pod, from the release's Pods the connector lists

> Status: accepted; supersedes in part ADR-0119
> Date: 2026-12-23

It replaces the form of a workspace's name in ADR-0119 decision 3, and
adds to its answers to a post in decision 1. What ADR-0119 decides about
which events are kept, the reports and the senders stands.

## Context

- The gateway, garamsh/sluice v0.1.0-dev.6, names a workspace in an
  event's `subject` and `data.workspace` by the UID of its Pod.
- ADR-0119 decision 3 read `<namespace>/<name>` alone, so the connector
  dropped every event the gateway sent.
- The API server reads a Pod by its namespace and name, not by its UID.
- The gateway posts a record after the minute it counts, and posts it
  again after a failure, so an event can arrive when its Pod is gone.

## Decision

1. **A workspace named by no `/` is a Pod's UID.** The connector lists
   the Pods that carry this release's labels in the agent-sandbox
   namespace and the Pod place's, matches the UID, and takes the Bot
   from the Pod's `bot-namespace`, `bot-name` and `bot-uid` labels. The
   rest of ADR-0119 decision 3 applies to that Bot. A workspace named
   `<namespace>/<name>` is read as before.
2. **It lists them every 30 seconds, and again for a UID it does not
   remember.** A Pod is seen before its first event where it lives that
   long, and 30 seconds is well under the 5 minutes between two
   reports. An event of a newer Pod is answered by a list begun after
   the event arrived.
3. **Two lists begin at least 5 seconds apart**, so events of unknown
   UIDs do not repeat lists. A UID that such a list does not hold is
   remembered as naming no Pod.
4. **It remembers a Pod for an hour after a list last held it**, and a
   UID that names none for an hour, at most 10,000 of each, the longest
   unseen dropped first.
5. **It holds no `watch` on Pods.** The chart adds `list` on `pods` to
   the agent-sandbox Role, where `connector.usage.senders` is set. The
   Pod place's Role grants it already.
6. **The log counts the dropped events by why**: a type it does not
   take or an event that does not read, a workspace it does not hold,
   and a Bot it holds no declaration of.

7. **A post whose workspace it could not read is answered 503**, after
   it holds the events it could name. The gateway posts the batch again,
   waiting 1 second doubling to 1 minute. One failed list answers the
   whole post.
8. **It remembers the source and id of the last 10,000 events a report
   garam accepted carried**, and does not hold one of them again, as
   REP-14 asks of a client.

## Consequences

- The usage the gateway sends reaches the reports.
- While the API server does not answer a read, the gateway's later
  batches wait behind the one refused, and it drops its oldest records
  past 10,000.
- An event that waits for a list holds its post for at most the time to
  the next list and the list's 10-second bound, within the gateway's 30
  seconds.
- A Pod that lives and goes between two lists, its events arriving
  after it went, is not named, and they are dropped.
- The memory is in the process: a restarted connector does not name the
  Pods that went before it started.
- Where `connector.usage.senders` is set, the connector lists the
  release's Pods every 30 seconds, whether or not a sender posts.

## Signs the decision was wrong

- The log counts events of unknown workspaces for Bots the connector
  applied.
- The gateway names a workspace by the Bot, or by another key the
  connector can read without a list.
