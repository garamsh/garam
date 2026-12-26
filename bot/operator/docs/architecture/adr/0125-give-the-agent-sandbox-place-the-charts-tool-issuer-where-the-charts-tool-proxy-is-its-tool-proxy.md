# ADR 0125: Give the agent-sandbox place the chart's tool issuer where the chart's tool proxy is its tool proxy

> Status: accepted; amends ADR-0123
> Date: 2026-12-21

Decided on garam-dev, where the g10 Bots moved to the agent-sandbox place.

## Context

- ADR 0123 gave the agent-sandbox place the chart's tool proxy, reached through the egress gateway, and left the place without a tool issuer "in v1".
- The session tokens call answers `waiting_for_gateway` (503) for a Bot that declares tools when its place has no tool issuer. `g10-bot` declares one tool, so on the agent-sandbox place it is refused at every call, though the proxy is reachable and would serve it.
- The reason for the omission was that a credential of the chart's tool proxy's audience is not sent to a proxy the chart does not run. That holds for a `workspaces.agentSandbox.toolProxyURL` of the installer's own. It does not hold where the place's tool proxy is the chart's.

## Decision

1. **The agent-sandbox place has the tool issuer of the chart's proxy where `--agent-sandbox-tool-proxy-url` equals `--pod-tool-proxy-url`,** which is what the chart renders for both where `toolProxy.enabled` is set and `workspaces.agentSandbox.toolProxyURL` is empty. The issuer is the one the Pod place has, so the credential stays in the connector and a workspace is given a token only.
2. **A tool proxy of the installer's own leaves the place without one,** as before.

## Consequences

- A Bot that declares tools gets its tool tokens on the agent-sandbox place under the chart's proxy.
- No chart value changes.
- `cmd/connector`'s test holds both cases.

## Rejected

- **An issuer for every agent-sandbox place.** A credential would be sent to a proxy the chart does not run.
- **A flag for it.** The two URLs already say whether the proxy is the chart's.
