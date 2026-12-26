# ADR 0119: Take the egress gateway's LLM usage and limit events for the Bots the connector applied, and carry them in its reports until garam accepts one

> Status: accepted; amends ADR-0091 decision 4; superseded in part by ADR-0132
> Date: 2026-12-18

Decided for garamsh/garam#3103. The wire is REP-14 of
`bot/api/cluster-connection/v1alpha1/README.md` (release 0.12.0); the
sender is the egress gateway of garamsh/sluice, whose ADR 0006 has it
post its usage and limit records as CloudEvents to one sink.

## Context

- An organization's bots run on its own clusters (garam root
  ADR-0325), and their model calls leave through the egress gateway,
  which counts each workspace's requests and tokens per minute and
  records each limit it refuses a call under (bot ADR 0096 decision 4).
- garam shows an organization's administrator what each bot used, and
  the connector is the only path from the cluster to garam: it dials
  out and garam never dials in (ADR 0087).
- The gateway knows a workspace, not a bot. The connector made each
  workspace from a Bot it applied, and labels it with that Bot
  (ADR 0099 decision 5).

## Decision

1. **The connector serves a receiver for the gateway's events** at
   `/usage/v1alpha1/events`, on the listener and certificate interface
   6 is served on, in the CloudEvents JSON formats, one event or a
   batch. It answers 202 once it holds what it took, 401 to a sender
   it does not admit, 415 to another format and 400 to a body that
   does not read.
2. **It admits only the senders the chart names.** A sender presents a
   projected ServiceAccount token for the audience
   `connector.usage.audience` (`garam-connector-usage` by default),
   verified against the API server's keys as interface 6's are, whose
   subject is one of `connector.usage.senders`. The connector's
   NetworkPolicy lets in those senders' Pods, by namespace and
   labels, on that port alone. That inbound path amends ADR-0091
   decision 4 as ADR 0097 did for the bots' processes.
3. **It keeps only events of a Bot it applied.** An event names a
   workspace, `<namespace>/<name>`; the connector reads that Sandbox,
   in the agent-sandbox namespace, or that Pod, in the Pod place's,
   and takes the event only where the object carries this release's
   labels and names a Bot the connector applied from a declaration it
   holds, with the UID of the object it made. It reports the event as
   that Bot's declaration, with the gateway's secret name as the route
   and its model, and drops any other, logging the count.
4. **It holds the events until a report carrying them is accepted.**
   It holds at most 10,000, once each by source and id, and drops the
   oldest beyond that, counting them. Each report carries up to 1,000
   of them, oldest first, and their dropped count; a report is sent as
   soon as events wait, even where the view did not change. A 204
   forgets what it carried; anything else keeps them for the next.
5. **Nothing is persisted in the cluster.** A restart loses what is
   held, as a gateway restart loses its unsent records; garam counts
   what it received once.

## Consequences

- The connector's reports carry the usage the gateway saw for the
  organization's bots, and garam shows it per bot and per model.
- The chart takes `connector.usage.senders`, each a namespace, a
  ServiceAccount and its Pods' labels, and renders `--usage-senders`,
  `--usage-audience` and the NetworkPolicy's path; it refuses them
  with garam off.
- The gateway is pointed at
  `https://<connector Service>.<release namespace>.svc:8443/usage/v1alpha1/events`
  with `--events-sink`, a projected token for the audience with
  `--events-token-file`, and the trust ConfigMap's `ca.crt` with
  `--events-ca-file`.
- A gateway that names a workspace by another form than
  `<namespace>/<name>` has every event dropped; the node side that
  names workspaces to the gateway is mvmd's.
