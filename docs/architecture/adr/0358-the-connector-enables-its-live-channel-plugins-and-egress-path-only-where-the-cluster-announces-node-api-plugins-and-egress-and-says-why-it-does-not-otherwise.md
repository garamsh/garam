# ADR 0358: the connector enables its live channel, plugins and egress path only where the cluster announces node-api, plugins and egress, and says why it does not otherwise

> Status: accepted
> Date: 2026-12-20

Drafted for bundle 8 of #3174. 0357 is the last on `dev`; no open pull
request holds 0358.

## Context

[ADR 0356](./0356-a-cluster-announces-its-sandbox-capabilities-on-its-runtimeclass-and-the-connector-reports-them-so-garam-enables-only-the-capabilities-and-versions-it-knows.md)
has the connector report what the cluster's RuntimeClass announces and
leaves the connector's own functions ungated: its Consequences say the
live channel's `node-api` gate and the provider's `plugins` and `egress`
gates are left to a later decision. A cluster that announces no
`node-api/v1` then still has a live channel that fails on the node, and
one that announces no `plugins/v1` or `egress/v1` still has plugins and
the egress path called on a node that cannot serve them, each failing
without a word about why.

## Decision

**Decision (sauce, 2026-12-20, cupa cleanup):**

1. **The connector gates its own functions on the capabilities it read.**
   Without `node-api/v1` the live channel (terminal, file, ports) is not
   turned on: a call to it answers the problem `unknown-call` with the
   reason (CH-6). Without `plugins/v1` plugins are not given to the node
   and their state is not synced. Without `egress/v1` the egress path is
   not turned on: no model route is written into a workspace, no secret is
   bound, and a session-token call answers `waiting_for_gateway`.
2. **Not read means on.** Where the connector did not read the class
   (the report's `capabilities` is absent), it does not know what is
   announced, so every function stays on and behaves as before. Read and
   empty means every gated function is off. A capability counts as
   announced when its name is announced at a version garam knows.
3. **A function that is off says why.** The first time a function is
   found off, and each time it changes state, the connector logs the
   capability and the reason (what the class announces, and that the
   function is off for it); it logs again when the function comes back. A
   function is never off without a line saying so.
4. **ADR 0356's last Consequence is superseded** as to the connector:
   it reports and also gates. Everything else in ADR 0356 stands.
5. **No old-name compatibility** (nothing is released yet).

## Consequences

- A cluster whose class announces what it serves gets the same behavior
  as before; a cluster that does not announce a capability no longer has
  calls failing on a node that cannot serve them.
- The gate follows the declarations domain's last pass, so a change of
  the annotation takes effect on the next pass, with no restart.
- The reason reaches the operator through the connector's log and, for the
  live channel, through the problem's detail. No new report member is
  added, so the cluster-connection interface is unchanged.

## Signs the decision was wrong

- Operators leave `capabilities` unset or set it to `[]` to get a function
  back, because the class is not the thing that knows what the node
  serves.
- The connector's own log is where an operator is expected to learn why a
  function is off, and they read it from the server's UI instead.
