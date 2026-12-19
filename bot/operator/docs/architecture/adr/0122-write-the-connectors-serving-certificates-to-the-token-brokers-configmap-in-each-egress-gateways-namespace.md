# ADR 0122: Write the connector's serving certificates to the token broker's ConfigMap in each egress gateway's namespace

> Status: accepted; amends ADR-0091 decision 1
> Date: 2026-12-19

Decided for garamsh/garam#3131, on the lead's decision there: the connector writes the CA ConfigMap into the gateway's namespace, so the operator needs no tool such as trust-manager.

## Context

- The connector serves the app connection token broker on interface 6's listener and certificate (garam root ADR-0344). Its serving certificates are signed by itself and published under `ca.crt` of the trust ConfigMap in the release namespace (ADR 0097), and replaced before they expire, the successor published beside the current one before it is served.
- mvmd's egress gateway verifies the broker against `--token-broker-ca-file` (sluice ADR 0008), which mvmd's chart fills from a ConfigMap it mounts (garamsh/mvmd#1239). A Pod mounts a ConfigMap of its own namespace alone, and mvmd's gateway runs in `gateway.namespace` (`mvmd-gateway`), not in garam's release namespace.
- ADR 0091 decision 1 gives the chart's programs Roles in the release namespace and the watched namespaces alone.

## Decision

1. **The connector publishes its serving certificates to `<release>-token-broker` under `ca.crt` in each namespace `connector.tokenBroker.caNamespaces` names** (`--token-broker-ca-namespaces`, `--token-broker-ca-configmap`), beside the trust ConfigMap, each time it publishes them there, and before it serves the certificate they name. mvmd's `tokenBroker.ca.configMap` takes that name and `tokenBroker.ca.key` `ca.crt`.
2. **The chart creates each such ConfigMap**, holding the gateway's `token-broker` value and `audience` as the release namespace's does, and the connector only gets and updates it: a Role `<release>-connector-token-broker-ca` in that namespace grants `get` and `update` on that one ConfigMap by `resourceNames`, bound to the connector's ServiceAccount alone. No ClusterRole writes a ConfigMap, and nothing else in that namespace is readable.
3. **Each namespace must be a sender's** (`connector.tokenBroker.senders[].namespace`), where a gateway mounts the copy, and never the release namespace, whose gateway reads the trust ConfigMap itself. The chart and the connector refuse any other. The default is `[mvmd-gateway]`, mvmd's `gateway.namespace` default.
4. **ADR 0091 decision 1 is amended** for this one ConfigMap in each named sender's namespace.

## Consequences

- An install of mvmd and garam's connector in their default namespaces needs no copy step: mvmd's gateway mounts `garam-token-broker` (for release `garam`) from its own namespace.
- A copy that cannot be written holds back the publish, as a failed write of the trust ConfigMap does: the connector publishes again after a back-off, and keeps serving the current certificate meanwhile. The first certificate is served only once every copy holds it.
- Each named namespace must exist before the chart is installed, so mvmd's chart, which makes `gateway.namespace`, goes first.
- The pinned sluice reads `--token-broker-ca-file` once, at start, and the connector issues a new certificate each time it starts and replaces it two thirds into its 90 days. A gateway started before either trusts the new certificate only after it restarts, until garamsh/sluice#23 has it read the file again.
- `test/chart` checks the copy, its arguments, and that the Role in the gateway's namespace is that one rule alone; `internal/bottoken/kube` checks the copies follow a replaced bundle against envtest's API server.

## Rejected

- **Have the operator copy the ConfigMap, or install trust-manager.** Every replacement of the serving certificate would need the copy again, by hand or by another controller in the cluster.
- **Let the connector create the copy.** RBAC cannot narrow `create` by name, so the connector would be able to create any ConfigMap in the gateway's namespace.
- **A ClusterRole on ConfigMaps.** It would let the connector write ConfigMaps in every namespace.
