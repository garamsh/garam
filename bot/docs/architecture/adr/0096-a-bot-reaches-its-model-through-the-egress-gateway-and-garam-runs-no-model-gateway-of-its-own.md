# ADR 0096: A bot reaches its model through the egress gateway, and garam runs no model gateway of its own

> Status: accepted; in progress (garam#2993); decision 3's binding of a route by name built by garam-bot-operator ADR 0120 (garam#2715)
> Date: 2026-12-17

Decided by sauce on 2026-12-16 for garam#2993: an organization's API keys and model routes are registered in the organization's cluster alone, and garam knows their names only. The egress gateway is garamsh/sluice, which owns the way out and putting an API key into a request, and knows none of its callers (garam discussion #10 §1). This record replaces interface 5 of ADR 0044 (the place's model gateway), and the gateway parts of garam ADR-0190, ADR-0195 and ADR-0312. ADR 0092 and garam ADR-0314 bind a model key as the egress gateway's control API takes it, as below.

## Context

- **garam ran a model gateway of its own at a cluster:** `operator/cmd/model-gateway` over `operator/internal/modelgateway`, interface 5, run by the `garam-connector` chart, which issued its own short-lived model tokens, held the organization's provider key and counted usage. The connector's Pod place obtained each Bot's model token from it (`internal/workspaceaccess/gatewayissuer`).
- **sluice already does what that gateway did, for every caller.** It opens a model key sealed to its own key, puts it in a model request only at its LLM listener and only for the models the key allows, holds the key's limits, and records each workspace's usage, a limit reached and a request a limit refused (`egressapi` `LLMUsage`, `LLMLimit`, `Records`). Its control API and its `sealed` format are bound to one release (sluice ADR 0001).
- **On a cluster** mvmd runs sluice on each node and reads its table from mvmd's `EgressPolicy`, which names a model route only by name; the route, its hosts, its models and the `Secret` that holds its key are the cluster administrator's (garamsh/mvmd#1147). The operator holds no right on `Secret` (ADR 0095 decision 5).
- **On a PC** a desktop bot runs in garam's OS sandbox (ADR 0099), with no mvmd. sluice runs on its own as the user's process and takes its whole table on a control socket (sluice `docs/egress-gateway.md` §Run the gateway on its own).

## Decision

1. **garam runs no model gateway.** No program of garam's takes a model request: the operator's model gateway, its image, its chart objects and the connector's issuer of its tokens are gone. A model request leaves a workspace for the egress gateway's LLM listener, which puts the key in.
2. **garam does three things about models.**
   - It gives an organization's bot the **name** of the model route it uses. It never takes or passes a key's value at a cluster.
   - It gives each bot the **models it may use**, the workspace access protocol's allowed models, which become the models the gateway allows that bot.
   - It **reads the gateway's records** of usage, a limit reached and a request a limit refused, and shows them; no count enters a plan limit.
3. **At a cluster** garam writes the route's name in the bot's `EgressPolicy` and nothing else of it: no sealed value, no `Secret`. The route, its hosts, its models and its key are the cluster administrator's (garamsh/mvmd#1147). A workspace reaches its model at the gateway's LLM listener, the place's `--pod-model-gateway-url` or `--agent-sandbox-model-gateway-url`, with the placeholder the route's binding gives it as its key. Until a place binds a route by name (garam#2715) the connector has no model issuer, and a Bot that reaches its model with an API key waits for one, as the agent-sandbox place's did.
4. **The gateway's records reach garam through the connector.** The gateway sends usage, a limit reached and a request a limit refused as CloudEvents to the connector in the cluster, which reports them to garam on its own way out; the connector is the one program of the cluster that speaks to garam (garam#2998). garam drops an event whose id it has kept and puts the rest in the event log of garam ADR-0304. The first release has no query API for them.
5. **On a PC the desktop runs sluice on its own** as the user's process, from the `sluice` binary of the release whose `egressapi` and `sealed` modules it links, since the control API holds within one release. It sets the whole table with `PUT /v1/table` on the control socket: each bot a workspace with its own proxy and LLM sockets, its allowed hosts and bindings, and each secret sealed with `sealed` to a key `GET /v1/keys` answers, with a model key's models and limits. The PC's own proxy for a bot (`pkg/hostworkspace`) forwards the bot's traffic from the bot's network namespace to its socket. The desktop reads usage with `GET /v1/records` and forgets what it has kept with `Forget`; no CloudEvents sink runs on a PC.
6. **A host no secret is bound for is a tunnel.** A subscription login's hosts and a model API's hosts reached with a subscription pass through unopened, so the gateway counts no subscription traffic, and garam shows no usage for it.
7. **The desktop holds no mvmd caller certificate for the gateway.** The control socket is the user's own, in a directory of mode 0700, so there is no certificate to renew while the app runs; the renewal at the app's start that garam#3035 left goes with the desktop's Machine API client.

## Consequences

- The garam repository has no server that takes a model request. The `garam-connector` chart renders no model gateway, and the release publishes no `operator-model-gateway` image.
- Until garam#2715 binds a model route by name, an organization's bot that reaches its model with an API key waits at both cluster places.
- Interface 5's specification (`bot/api/model-gateway/v1alpha1`) is still what the agent specification's model token and its conformance fake follow; garam#3050 retires it, and the model token with it, once a workspace's model key is the gateway's placeholder.
- The desktop runs sluice in `$XDG_STATE_HOME/garam/egress` and names each bot's sockets and the list of its destinations the gateway serves by `bot/api/egresssocket`, which the daemon's host sandbox reads too (`hostworkspace.Config.EgressGateway`, the daemon's `--egress-gateway-dir`): the sandbox's proxy sends a destination on that list through the bot's proxy socket, an absolute `http://egress/` URL to its LLM socket, and everything else by its own rules as before. Every bot binds `StandIn` of the hub to each copy, a model key's included, so the table, not the daemon, chooses the placeholder.
- A bot does not yet trust the CA the gateway makes for it (`GET /v1/workspaces/{id}/ca`) nor hold its stand-ins, so a secret put in over TLS waits for that hand-off (garam#3059), and the app's packages do not yet ship `sluice`: the app finds it on PATH until they do.
