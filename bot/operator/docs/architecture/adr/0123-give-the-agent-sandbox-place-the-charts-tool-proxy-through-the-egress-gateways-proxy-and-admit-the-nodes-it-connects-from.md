# ADR 0123: Give the agent-sandbox place the chart's tool proxy through the egress gateway's proxy, and admit the nodes it connects from

> Status: accepted; amends ADR-0101
> Date: 2026-12-20

Decided for the first organization cluster (garam-dev) to run Sandboxes, on mvmd's egress gateway and garam-bot ADR 0095 and 0104.

## Context

- ADR 0101 has the chart run interface 8's tool proxy for the Pod place alone and leaves the agent-sandbox place with `workspaces.agentSandbox.toolProxyURL`, a proxy of the installer's own, which the chart requires wherever the place is on. A cluster that runs the chart's tool proxy therefore could not turn the place on without running a second proxy.
- A mvmd microVM cannot connect to a ClusterIP. It leaves by the egress gateway alone, which the Sandbox's `EgressPolicy` configures: the workload sets `HTTPS_PROXY` to the gateway's forward proxy and sends `CONNECT <host>:<port>`, and the gateway admits a destination its policy's `spec.hosts` names, as `<name>.<namespace>.svc:<port>` for a Service, the port required where it is not 443. A name the workload's `NO_PROXY` holds is dialled directly and is unreachable, so `NO_PROXY` holds neither `.svc` nor `cluster.local`.
- The gateway makes the connection from the node, so the tool proxy sees the node's address (Cilium's `host` and `remote-node` entities), after the Service's address has been translated to the Pod's, on the Pod's port 8443. The proxy's NetworkPolicy admits the connector and the Pod workspaces alone.
- Interface 3's `Spec.GatewayHosts` already names the `host:port` destinations a workspace reaches through its egress gateway (GATE-1), and the agent-sandbox provider refused it, since a route names its own hosts.

## Decision

1. **The agent-sandbox place has the chart's tool proxy where `toolProxy.enabled` is set and `workspaces.agentSandbox.toolProxyURL` is empty.** The chart gives the connector the proxy's complete Service name, `https://garam-tool-proxy.<toolProxy.namespace>.svc`, as `--agent-sandbox-tool-proxy-url`. A `toolProxyURL` that is set is used as it is, and the chart then opens nothing to the nodes. Where `toolProxy` is off, `toolProxyURL` is required as before.
2. **The place's workspaces reach it through the gateway's proxy.** `workspaces.agentSandbox.egressProxyURL` (`--agent-sandbox-egress-proxy-url`, `http://<host>:<port>`, no credential, path or query) is the gateway's forward proxy. Where it is set and the provider reports `GatewayHosts`, acquire gives the workspace `HTTPS_PROXY` and `https_proxy` naming it, no `NO_PROXY`, and `GatewayHosts` of the tool proxy URL's lower-case DNS name and its port, 443 where it names none. The connector refuses to start with a tool proxy URL that is not an https URL of a DNS name, or a proxy URL not of that form. The chart requires `egressProxyURL` where the place uses its own tool proxy, and accepts it beside a `toolProxyURL` of the installer's, which is then reached the same way.
3. **The agent-sandbox provider serves gateway hosts.** It reports `GatewayHosts` and writes `spec.hosts` of the Sandbox's `EgressPolicy` from `Spec.GatewayHosts`, beside `spec.routes`. A workspace with hosts and no route has the policy and the Pod's annotation naming it too, and one with neither has none, as before. A replace rewrites both, and the policy stays owned by its Sandbox.
4. **The proxy admits the nodes on its tool surface's port.** Its NetworkPolicy gains an ingress rule for the CIDR of `workspaces.agentSandbox.toolProxyNodes.cidr`, which defaults to `nodeAPI.cidr`, on 8443; where `toolProxyNodes.cilium` is set it gains a `CiliumNetworkPolicy` admitting the `host` and `remote-node` entities on 8443 instead. The chart refuses a render that uses its own proxy for the place without one of them.

## Consequences

- An organization's cluster runs the agent-sandbox place and the chart's tool proxy together with `toolProxyURL` empty, as aurora's values do: `egressProxyURL` and `toolProxyNodes` (or `nodeAPI.cidr`) are the added values.
- The Sandbox's `EgressPolicy` lets a workspace CONNECT to the tool proxy and nothing else of the cluster's names. The proxy still serves a call only with a tool token, which the agent-sandbox place does not obtain yet (it has no tool issuer in v1).
- A node of the cluster can connect to the tool surface, on the same terms as a workspace: a call needs a tool token that the proxy verifies.
- `test/chart` renders the place's URL, the node rule and the Cilium policy, and refuses the incomplete ones. The provider's tests hold `spec.hosts`, and `cmd/connector`'s and `workspaceaccess`'s hold the proxy's validation and the workspace's environment.

## Rejected

- **A rule for the workspace namespace's Pods.** A Sandbox's Pod does not connect to the proxy: the gateway does, from the node, so a rule by Pod selector would admit nothing.
- **`NO_PROXY` holding `.svc`.** A name in it is dialled directly, and a microVM cannot reach a ClusterIP.
- **Reading the gateway host from a new value.** The tool proxy URL names it already, and a second value would let them disagree.
