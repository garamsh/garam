# ADR 0354: the provider and the operator take the sandbox.garam.sh group, annotations and placeholder, and the chart names no executor in its defaults

> Status: accepted
> Date: 2026-12-20

Drafted for bundle 4 of #3174. 0353 is the last in an open pull request
when this is written, so this takes 0354.

## Context

- **ADR 0353** makes the cluster-connection spec and the public API name
  no VM executor. The provider (`bot/pkg/sandboxworkspace`) and the
  connector (`bot/operator`) still write and read the executor's own API
  group and annotations, and the chart binds its ClusterRole and
  audience.
- The names are agreed on #3174 (Leo and Theo, 2026-12-20): the group
  and annotations are `sandbox.garam.sh`, the node API's audience and
  ClusterRole are `sandbox-node-api` (garamsh/sandbox-capabilities
  v1.0.0-rc.1), and the gateway's placeholder for a route's key is
  `{sandbox-route:<name>}`. The executor reads these names from its
  v0.1.0-dev.11 on.

## Decision

**Decision (sauce, 2026-12-20, cupa cleanup):**

1. **The provider's annotations are `sandbox.garam.sh/{node-endpoint,
   principal, egress-policy, plugins, plugins-status, restart-requested,
   restart-observed}`**, and the kinds `EgressPolicy`, `EgressRoute` and
   `TrustPolicy` the provider and the connector read are of group
   `sandbox.garam.sh`, `v1alpha1`.
2. **A workspace names a route's key by `{sandbox-route:<name>}`.**
3. **The chart's node API audience and ClusterRole are
   `sandbox-node-api`, the credential is mounted under
   `/var/run/secrets/sandbox-node-api`, and `connector.tokenBroker.caNamespaces`
   has no default**: the gateway's namespace is the operator's to name.
4. **garam keeps no executor operating name and renames none**: node
   labels and taints, the RuntimeClass names and the gateway's namespace
   are the operator's to set.
5. **No old name is kept** (nothing is released).

## Consequences

- The provider and the connector run against an executor from
  v0.1.0-dev.11; against an earlier tag they find no policy, route or
  node endpoint, so this pull request is merged when that tag is out.
- A chart install that serves token broker senders and wants the CA copied
  to the gateway's namespace sets `caNamespaces` itself.

## Signs the decision was wrong

- An operator's install fails for lack of a value the chart used to
  default, in more than one cluster.

## Options considered

- **Keep `mvmd-gateway` as the `caNamespaces` default.** It is the
  executor's own operating name, which the rule of this decision keeps out
  of garam.
