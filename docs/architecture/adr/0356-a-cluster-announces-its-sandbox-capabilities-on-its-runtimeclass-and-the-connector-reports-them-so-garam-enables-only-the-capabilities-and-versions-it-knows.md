# ADR 0356: a cluster announces its sandbox capabilities on its RuntimeClass, and the connector reports them so garam enables only the capabilities and versions it knows

> Status: accepted; its last Consequence is superseded by [ADR 0358](./0358-the-connector-enables-its-live-channel-plugins-and-egress-path-only-where-the-cluster-announces-node-api-plugins-and-egress-and-says-why-it-does-not-otherwise.md)
> Date: 2026-12-20

Drafted for bundle 5 of #3174. 0352 is the last on `dev`; 0353 to 0355
are in open pull requests of the same issue (#3177, #3178, #3179), so
this takes 0356.

## Context

- **#3174** makes garam independent of one VM executor. A second
  implementation of the workspace node API serves a cluster, and it does
  not serve every function the first does: growing a disk, pausing with
  memory, a snapshot, a plugin.
- garamsh/sandbox-capabilities v1.0.0-rc.2 names what a cluster says of
  itself: the annotation `sandbox.garam.sh/capabilities` of its
  RuntimeClass, comma-separated `<name>/v<N>` entries (ANN-1 to ANN-4),
  with lower-case kebab-case names, and several versions of one name
  announced together.
- garam today offers each function whatever the cluster serves, and
  learns that it is missing from a failed call.

## Decision

**Decision (sauce, 2026-12-20, cupa cleanup):**

1. **The connector reads the annotation `sandbox.garam.sh/capabilities`
   of the RuntimeClass its agent-sandbox place runs on and reports it** as
   `capabilities` of the cluster-connection report (REP-16, release
   0.16.0): each valid entry once, as announced. An entry that is not
   `<name>/v<N>` is dropped. Where the connector does not read the class
   (no class, no right) it leaves the member out, which is not the same
   as an empty one: absent is "not known", empty is "announces none".
2. **garam enables only what it knows.** A server ignores a name and a
   version it does not know; for a known name it enables the highest
   announced version it also knows; for a capability not announced it
   offers no function that needs it. Without `grow-disk` a disk is not
   grown, and without `suspend-memory` a workspace is suspended rather
   than paused. Absent `capabilities`, only the basic functions are
   offered.
3. **The names of version 1 are** `node-api`, `suspend-memory`,
   `snapshot`, `template-restore`, `node-wake`, `plugins`, `display`,
   `grow-disk`, `egress`, `trust-policy` and `multi-container`, in
   `bot/api/cluster-connection/v1alpha1/capabilities.go`.
4. **The connector's right is a `get` of that one RuntimeClass by name,**
   a ClusterRole the chart renders where the agent-sandbox place and
   garam are on.
5. **No old-name compatibility** (nothing is released yet).

## Consequences

- The server's UI and its calls follow the announcement instead of the
  executor's name. garam-server follows `REP-16`: it accepts the member,
  reads only the names and versions it knows, and gates its functions.
- A connector that does not read the class reports no member, and a
  server then offers the basic functions alone, which is the safe
  direction.
- The connector reports; it does not gate its own calls on the
  announcement. The live channel's `node-api` gate and the provider's
  `plugins` and `egress` gates are left to a later decision.

## Signs the decision was wrong

- A cluster serves a function without announcing it, or announces one it
  does not serve, often enough that operators set the annotation to
  match the server's UI instead of the cluster.
- The report's member is read as "known to be none" where the connector
  merely could not read the class.

## Options considered

- **Probe each function with a call and read the failure.** Rejected: a
  probe is a side effect, and the answer arrives after the user asked.
- **Report only the names garam knows.** Rejected: the server would not
  see a name or version it learns later, and the connector would need a
  release for each.
