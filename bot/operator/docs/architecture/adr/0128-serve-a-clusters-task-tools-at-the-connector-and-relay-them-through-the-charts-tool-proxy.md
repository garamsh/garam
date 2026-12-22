# ADR 0128: Serve a cluster's task tools at the connector, and relay them through the chart's tool proxy

> Status: accepted
> Date: 2026-12-22

Append-only: once merged, the body below is not rewritten. A fact later found wrong is corrected in an appended note, not edited out; a revised decision is a new ADR that supersedes this one.

## Context

garam ADR-0383 has a cluster's connector serve a declared bot's task tools and hold its garam token, with the workspace holding a tool token alone. A workspace reaches no connector, and the chart's tool proxy is the one place a workspace calls its tools.

## Decision

1. **The connector serves the tools on a port of its own,** 8445 (`--tool-relay-address`), under the certificate its bot token port serves. It runs `pkg/toolproxy`'s controller mode with a signing key made at each start, issues each token for ten minutes, and for ten minutes after a start answers a token it cannot verify 503 with `Retry-After`.
2. **The proxy relays `controller/hub` there** (interface 8's CTRL-4), to `--relay-url` alone, verified against the connector's published roots, `--relay-trust-configmap`.
3. **The chart renders the relay where garam and the tool proxy are both on,** and opens it in both NetworkPolicies: the connector's admits the proxy's Pods on 8445, and the proxy's egress reaches the connector's Pods on 8445. The proxy's Role gains `get` on the connector's trust ConfigMap by name.
4. **A mixed version loses the task tools alone.** An older proxy answers the relay path 404, and an older connector lists no `hub`.

## Consequences

- The connector gains an inbound port, admitted from the proxy's Pods alone.
- Every Pod's and Sandbox's tool call for `hub` crosses the proxy and the connector, and the connector's own limit per Bot bounds it.
- A connector of one replica holds the tool tokens' key and the hourly counts in memory.

## Signs the decision was wrong

- A second controller-mode entry needs a different program to serve it, which would ask the proxy for more than one relay.
- The connector is run with more than one replica, which would ask for a key and counts they share.

## Rejected alternatives

- **The proxy issues the tool token and passes the bot's name on.** The connector would trust a name a program workspaces reach tells it.
- **A workspace's egress to the connector.** It opens a way from untrusted code to the program that holds every Bot's authority.
