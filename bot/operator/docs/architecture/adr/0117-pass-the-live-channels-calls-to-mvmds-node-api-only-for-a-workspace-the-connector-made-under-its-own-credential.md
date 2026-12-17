# ADR 0117: Pass the live channel's calls to mvmd's node API only for a workspace the connector made, under its own credential

> Status: accepted; amends ADR-0091 decision 1
> Date: 2026-12-17

Decided for garamsh/garam#2998, with garam root
[ADR-0338](../../../../../docs/architecture/adr/0338-a-connector-dials-garam-a-live-channel-that-carries-fixed-workspace-calls-garam-authorizes-the-person-and-the-connector-checks-the-workspace.md),
which decides the channel. The wire is
`bot/api/cluster-connection/v1alpha2/README.md`.

## Context

- garam root ADR-0338 has the connector open a channel to garam and
  answer, on it, a fixed table of calls on a bot's workspace: wake,
  pause, terminal, files, ports and a port's preview.
- A workspace on the agent-sandbox place is a Sandbox the connector
  made in the agent-sandbox namespace, from a Bot it applied from a
  declaration (ADR 0099). mvmd runs it on a node, records that node's
  node API endpoint on the Sandbox as `mvmd.garam.sh/node-endpoint`,
  and serves the calls there (mvmd ADR 0125) to a ServiceAccount bound
  to the `mvmd-node-api` ClusterRole, which mvmd ships bound to nobody.
- garam is trusted to authorize the person, not to name what the
  connector may touch: a call garam sends must not reach anything the
  connector did not make for garam.

## Decision

1. **The connector serves a call only on a workspace it made.** It
   resolves the bot's declaration identifier to the Bot it applied from
   a declaration it still holds, with the UID of the object it made,
   derives the attachment's Sandbox name and labels as `internal/workspaceaccess`
   names them, reads that Sandbox live, and serves the call only where
   the Sandbox carries all of those labels. Anything else is answered
   `unknown-workspace`, a Bot that does not exist among them.
2. **It calls the node named on the Sandbox, with its own credential.**
   It reads `mvmd.garam.sh/node-endpoint`, an `https` URL with no path,
   and calls the node API there over TLS 1.3, verifying the node against
   the CA the chart names, through no proxy, with a ServiceAccount token
   projected for the node API's audience. A Sandbox with no endpoint yet,
   or a node that does not answer, is `workspace-unreachable`.
3. **It passes only what the call needs.** The query parameters the
   table names, `Content-Type` and `Accept`; the port's proxy passes the
   end-to-end headers but `Authorization`. garam's token never reaches
   the node. It logs a call's bot, attachment, call and status, never a
   body, a query value or a header value.
4. **The chart turns it on where `workspaces.agentSandbox.nodeAPI.caConfigMap.name`
   is set**, with garam and the agent-sandbox place on. It then renders
   the projected token (audience `nodeAPI.audience`, `mvmd-node-api` by
   default, 600 seconds), the CA's mount, a RoleBinding of
   `nodeAPI.clusterRole` to the connector's ServiceAccount in the
   agent-sandbox namespace alone, and the connector's egress to
   `nodeAPI.cidr` on `nodeAPI.port`, which it requires. Without the name
   the connector opens no channel.
5. **ADR 0091 decision 1 is amended for that binding alone.** It binds
   a ClusterRole in one namespace, so it grants nothing cluster-wide;
   the connector gains no other right and the manager none.
6. **The channel runs beside everything else.** Its end, or a failure to
   open it, never stops applying declarations, reporting, interface 6 or
   the workspaces' service; the connector opens it again, waiting 1
   second doubling to 60, and the Retry-After of a 429.

## Consequences

- With the value set, a person garam allows reaches the terminal, files
  and ports of the workspaces this connector made, and nothing else in
  the cluster, from garam.
- Someone running code in the connector's Pod can call the node API for
  any Sandbox in the agent-sandbox namespace, as mvmd's ClusterRole
  allows; the connector's own check is what keeps garam's calls to its
  own workspaces.
- `test/chart` checks the binding, the token and the egress render only
  with the value set; `internal/livechannel`'s tests check the calls and
  the refusals against a fake garam and a fake node API.

## Rejected

- **Trusting garam's naming of the Sandbox.** A garam that erred, or a
  taken channel, would reach every Sandbox the binding allows.
- **Binding the ClusterRole cluster-wide.** The workspaces live in the
  agent-sandbox namespace alone.
- **Exec and restart.** Neither is in the channel's table (root
  ADR-0338 decision 3).
