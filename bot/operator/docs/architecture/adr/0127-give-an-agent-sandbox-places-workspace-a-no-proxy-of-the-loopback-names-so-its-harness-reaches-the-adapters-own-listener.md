# ADR 0127: Give an agent-sandbox place's workspace a NO_PROXY of the loopback names, so its harness reaches the adapter's own listener

> Status: accepted; supersedes in part ADR 0123 decision 2, which gave the workspace no `NO_PROXY`
> Date: 2026-12-21

Decided for the e2e run on garam-dev (garamsh/garam#3231 deployed, operator `v0.1.0-dev.25`), where a chat message reached a bot and its answer was `Failed to authenticate. API Error: 403 the destination is not one of the workspace's hosts`.

## Context

- The claude adapter points its harness at a loopback reverse proxy of its own (`internal/harnessproxy`), which listens on `127.0.0.1` at a port the kernel picks, and sets `ANTHROPIC_BASE_URL` to it. In the failing Sandbox `/proc/net/tcp` shows that one listener, `127.0.0.1:46143`, and the adapter is its only process.
- The adapter passes its own `HTTPS_PROXY` to the harness (`harnessproxy.EgressEnv`). Under ADR 0123 that is the egress gateway's forward proxy, and `NO_PROXY` is unset.
- The gateway logged `egress refused ... method=POST host=127.0.0.1 port=46143 status=403 reason="the destination is not one of the workspace's hosts"`: the harness sent its call for the adapter's loopback listener to the gateway, which cannot reach the VM's loopback and admits only the Sandbox's hosts.
- ADR 0123 left `NO_PROXY` unset because a name the workspace dials directly, such as a ClusterIP, it cannot reach. A loopback name is the one kind it always reaches directly.

## Decision

1. **The workspace of a place that gives gateway hosts is given `NO_PROXY` and `no_proxy` of `127.0.0.1,localhost,::1`,** beside `HTTPS_PROXY` and `https_proxy`. Nothing else is in the list.
2. **Everything else of ADR 0123 decision 2 stands:** the proxy, the gateway hosts of the tool proxy URL, and no name of the cluster in `NO_PROXY`.

## Consequences

- A harness that honours `NO_PROXY` reaches the adapter's listener directly and the model through it, and the tool proxy still goes through the gateway.
- A harness that ignores `NO_PROXY` for loopback fails as before.

## Signs the decision was wrong

- A harness that sends loopback calls to its proxy whatever `NO_PROXY` holds.

## Rejected alternatives

- **Setting it in the adapter's `EgressEnv` instead:** it would cover only that adapter, and the place is where the proxy is given, so the pair is kept in one place.
- **`NO_PROXY` holding `.svc`:** ADR 0123 rejected it, and still does.
