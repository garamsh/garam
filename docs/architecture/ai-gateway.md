# AI gateway

How a bot reaches AI models: through the egress gateway's LLM
listener, with no model gateway of garam's own
([bot ADR 0096](../../bot/docs/architecture/adr/0096-a-bot-reaches-its-model-through-the-egress-gateway-and-garam-runs-no-model-gateway-of-its-own.md)),
and what garam's deployment at `ai.garam.sh` would hold, route and
record (ADR-0126).

Bot ADR 0096 replaced garam-bot's interface 5, the model gateway at
the place, and the gateway parts of
[ADR-0190](./adr/0190-ai-gateway-is-an-interface-deployable-at-garam-or-in-the-organizations-own-environment-and-a-session-has-one-brain.md),
[ADR-0195](./adr/0195-a-places-model-gateway-issues-its-own-token-and-adr-0190s-exchange-stays-the-form-at-ai-garam-sh.md)
and
[ADR-0312](./adr/0312-the-default-cluster-manager-binds-a-bots-machine-to-its-organizations-model-key-under-a-token-it-draws-for-that-machine-and-leaves-the-gateway-address-to-the-runtime-inside.md).
Interface 5 is retired and its specification,
`bot/api/model-gateway/v1alpha1`, is removed (garam#3050). ADR-0190
decision 3, a session's one brain, stands.

**`ai.garam.sh` is not built.** No `ai-gateway/` folder exists. Its
keys, routing, records and billing below are ADR-0126's, and whether
garam still runs it beside bot ADR 0096 is an open question below.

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
- **What a bot asks for at `ai.garam.sh`'s OpenAI-compatible
  endpoint** (ADR-0126). `https://ai.garam.sh/v1/chat/completions`,
  streaming included, takes the model name `auto` to ask the gateway
  to route. Any other name asks for that model, which is refused
  unless the organization's pool allows it.
- **Keys at `ai.garam.sh`** (ADR-0126).
  - The platform's OpenRouter key is the deployment's, read from the
    deployment's secret store.
  - An organization's own OpenRouter key (BYOK) is held encrypted
    under OpenBao Transit in a store the platform operates. The
    gateway's database holds its reference, and only the gateway's
    process reads the value. The console shows that a key is set, its
    last four characters, and when it was set, and nothing else.
- **Routing at `ai.garam.sh`.**
  - `auto` resolves through OpenRouter's `typesafe/jev-router`, with
    its pool narrowed to the organization's allowed models that are
    also on the gateway's list of models whose tool calling works.
  - The first call of a turn chooses the model, and later calls
    carrying the same turn identifier reuse it. A call carrying none
    is routed by itself.
  - A router error, or no answer within the gateway's deadline, sends
    the call to the organization's default model.
  - An organization can turn Jev off, and `auto` then means its
    default model.
- **Records at `ai.garam.sh`.** Each call records the organization,
  the bot's GRN, the turn identifier, the model asked for and the
  model chosen, tokens in and out, cost, latency, and whether a
  fallback was taken. The
  gateway's own database holds them, and the console reads them
  through the gateway's management API.
- **Billing.** Calls are billed by API through a gateway, never by a
  subscription login. Calls on the platform's key are metered and
  billed to the organization. Calls on an organization's key bill
  nothing for the model.
- **Deployment.** `ai.garam.sh` is a runtime endpoint, deployed apart
  from the management endpoints (`structure.md` §Services).

## Rationale

- The egress gateway rather than a model gateway of garam's, because
  sluice already opens a model key sealed to its own key, puts it in
  only at its LLM listener and only for the models the key allows,
  holds the key's limits and records each workspace's usage, for
  every caller (bot ADR 0096).
- One place for model settings, keys and spend at `ai.garam.sh`,
  because organizations, policies and audit are the platform's, and a
  setting spread across runtimes can be neither enforced nor measured
  (ADR-0126).
- OpenRouter at launch rather than our own provider routing: routing
  across providers is commodity, and keeping it up costs more than it
  differentiates (#1655).
- `typesafe/jev-router` for `auto`, chosen per turn and not per call,
  because switching models inside a turn discards the prompt cache
  (ADR-0126).
- A provider key may sit in a store the platform operates, which
  ADR-0126 decides in place of ADR-0036's "a store the organization
  operates". The rest of ADR-0036 stands: no surface serves a
  secret's value.

## What other repositories owe

- garamsh/sluice serves the LLM listener a workspace reaches and the
  records garam reads (bot ADR 0096 decisions 4 and 5; garam#2993).
- garamsh/mvmd binds a model route by name at a cluster
  (garamsh/mvmd#1147, garam#2715).

## Open questions

- **Whether garam runs `ai.garam.sh` at all.** Bot ADR 0096 decision 1
  says no program of garam's takes a model request, and ADR-0126 still
  governs `ai.garam.sh`; which of the two holds for garam's own
  deployment is sauce's to decide (garam#3139).
- **Where the turn identifier comes from.** The runtime has to send
  one for the choice to stay fixed across a turn. Its header name and
  who mints it are settled with garamsh/sherlock#1161 or the first
  implementation pull request.
- **Direct providers and custom endpoints.** ADR-0126 names the shape:
  the gateway asks `typesafe/jev-1.14` for a tier and maps it to a
  model in the organization's own connections. Nothing is decided
  beyond that, and nothing binds until a later ADR takes it up.
