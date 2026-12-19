# AI gateway

How a bot reaches AI models: through the egress gateway's LLM
listener, with no model gateway of garam's own
([bot ADR 0096](../../bot/docs/architecture/adr/0096-a-bot-reaches-its-model-through-the-egress-gateway-and-garam-runs-no-model-gateway-of-its-own.md)).

Bot ADR 0096 replaced garam-bot's interface 5, the model gateway at
the place, and the gateway parts of
[ADR-0190](./adr/0190-ai-gateway-is-an-interface-deployable-at-garam-or-in-the-organizations-own-environment-and-a-session-has-one-brain.md),
[ADR-0195](./adr/0195-a-places-model-gateway-issues-its-own-token-and-adr-0190s-exchange-stays-the-form-at-ai-garam-sh.md)
and
[ADR-0312](./adr/0312-the-default-cluster-manager-binds-a-bots-machine-to-its-organizations-model-key-under-a-token-it-draws-for-that-machine-and-leaves-the-gateway-address-to-the-runtime-inside.md).
Interface 5 is retired and its specification,
`bot/api/model-gateway/v1alpha1`, is removed (garam#3050). ADR-0190
decision 3, a session's one brain, stands.

**`ai.garam.sh` is retired.** garam runs no model gateway and no
program of its takes a model request;
[ADR-0347](./adr/0347-garam-runs-no-model-gateway-at-ai-garam-sh-and-a-hosted-model-waits-for-an-adr-of-its-own.md)
supersedes ADR-0126, which decided one. A hosted model, if garam comes
to offer one, is decided by an ADR of its own.

## Contents
- Current decisions
- Rationale
- What other repositories owe
- Open questions

## Current decisions

- **A workspace reaches its model at the egress gateway's LLM
  listener** (bot ADR 0096 decisions 1 and 3). The egress gateway is
  garamsh/sluice. The workspace's key is the placeholder its place's
  model route binding gives it (interface 2's MODEL-1, interface 7's
  TOK-1), and the gateway puts the route's own key in its place, so
  no provider key reaches a workspace, a harness or a response.
  - At a cluster, the route, its hosts, its models and its key are
    the cluster administrator's, and garam writes only the route's
    name in the bot's `EgressPolicy` (garamsh/mvmd#1147,
    [ADR-0341](./adr/0341-an-organizations-model-routes-and-keys-are-registered-on-its-cluster-and-garam-knows-each-route-by-name-and-state-and-seals-no-key.md)).
  - At a PC, the desktop runs sluice on its own as the user's process
    and sets its whole table on the control socket (bot ADR 0096
    decision 5). A bot that uses the PC's own login (bot ADR 0099)
    reaches its model through the gateway unopened, and garam shows no
    usage for it (bot ADR 0096 decision 6).
- **What garam does about models** (bot ADR 0096 decision 2). It gives
  a bot the name of its model route and the models it may use, and
  reads the gateway's records of usage, a limit reached and a request
  a limit refused. It takes, passes and seals no key's value at a
  cluster, and no count enters a plan limit.
- **A session has one brain**, the bot harness chosen when the work
  starts. Every other capability, another bot among them, reaches it
  as an MCP tool (ADR-0190 decision 3).

## Rationale

- The egress gateway rather than a model gateway of garam's, because
  sluice already opens a model key sealed to its own key, puts it in
  only at its LLM listener and only for the models the key allows,
  holds the key's limits and records each workspace's usage, for
  every caller (bot ADR 0096).

## What other repositories owe

- garamsh/sluice serves the LLM listener a workspace reaches and the
  records garam reads (bot ADR 0096 decisions 4 and 5; garam#2993).
- garamsh/mvmd binds a model route by name at a cluster
  (garamsh/mvmd#1147, garam#2715).

## Open questions

None. What a hosted model would need is for the ADR that offers one to
decide.
