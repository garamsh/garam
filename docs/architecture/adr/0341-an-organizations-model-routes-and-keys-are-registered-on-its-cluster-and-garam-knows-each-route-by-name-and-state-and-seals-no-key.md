# ADR 0341: An organization's model routes and keys are registered on its cluster, and garam knows each route by name and state and seals no key

> Status: accepted; superseded in part by
> [ADR-0442](./0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)
> (decisions 2 and 6 where they name the `EgressRoute`, and decision 5's
> last sentence); supersedes
> [ADR-0307](./0307-the-platform-seals-an-organizations-model-key-for-a-garam-run-clusters-gateway-and-the-default-cluster-connector-binds-each-bot-to-its-own-organizations-key.md),
> [ADR-0312](./0312-the-default-cluster-manager-binds-a-bots-machine-to-its-organizations-model-key-under-a-token-it-draws-for-that-machine-and-leaves-the-gateway-address-to-the-runtime-inside.md),
> [ADR-0247](./0247-the-default-cluster-runs-on-plan-settings-keeps-the-home-ip-and-the-hosts-clean-and-holds-an-organizations-ai-key-sealed-for-its-gateway.md)
> decision 4 for an organization's model keys,
> [ADR-0314](./0314-the-desktop-keeps-a-model-key-for-each-bot-given-it-as-an-llm-secret-of-mvmds-machine-api-and-the-daemon-hands-the-bots-engine-the-llm-gateway-and-a-placeholder-drawn-for-its-machine.md)
> decision 1 where it amends ADR-0247's path 1 for them, and
> [ADR-0324](./0324-a-personal-secret-is-kept-only-in-its-pcs-keychain-and-reaches-a-bot-only-as-a-stand-in-and-the-desktop-reads-an-organizations-api-keys-by-name-alone.md)
> decision 5's `listModelKeys`
> Date: 2026-12-18

Drafted for #2715, which reserved 0341, on sauce's decision of
2026-12-16 on that issue: an organization's API keys and model routes
are registered on its own cluster alone, and garam knows their names
only. mvmd's route is its `EgressRoute` (mvmd ADR 0175, at mvmd commit
`2e7abdb4a74397057ef7a7decb37340b7a9c8e35`), which a workspace uses by
naming it in an `EgressPolicy` (mvmd ADR 0173). The connector's side is
garam-bot-operator ADR 0120; the report member is cluster-connection
release 0.13.0, REP-15. An app connection's OAuth tokens are
[ADR-0342](./0342-garam-server-keeps-an-organizations-app-connection-tokens-sealed-and-renews-them-in-one-place-and-a-gateway-gets-only-a-short-access-token-for-an-allowed-bot.md)'s
(#3120), not this record's.

## Context

- **What garam built for organization keys.** ADR-0247 decision 4 had
  garam seal an organization's secret with its cluster's gateway key
  and keep the sealed value. ADR-0307 built it for model keys:
  `PUT /v1/orgs/{org}/model-keys/{name}` sealed the key for a
  garam-run cluster's Machine API, `garam api model-keys` and the
  console's settings took it, and the default-cluster connector
  annotated a Bot with its organization's binding (ADR-0312).
- **What changed under it.** garam runs no bot cluster in the first
  release, and an organization runs its bots on a cluster it registers
  and operates (ADR-0325). mvmd's Machine API is gone (bot ADR 0095),
  and a cluster's egress gateway takes a model key from a `Secret` its
  administrator registers beside an `EgressRoute` (mvmd ADR 0175). The
  gateway garam sealed for no longer exists, and a key that passes
  through garam, sealed or not, is a key garam could be made to hand
  out.
- **What a cluster reports.** garam never reads an organization's
  cluster (#2998). What it knows of one arrives in the connector's
  reports, which garam keeps whole as the latest it accepted.

## Decision

1. **An organization registers its model routes and their keys on its
   own cluster, and garam never receives a key.** No API, screen, CLI
   or table of garam takes an organization's key value, sealed or not,
   or any part of one, and no environment variable supplies one. The
   model-key operations (`listModelKeys`, `putModelKey`,
   `deleteModelKey`), `garam api model-keys`, the console's key input,
   the default-cluster connector's `llm.garam.sh/*` annotations and
   `grn.ModelKeyBinding` are removed. garam-server's migration deletes
   the stored sealed values with their table.
2. **garam knows a route by the name, hosts, model API and state its
   cluster reports.** The connector reports each `EgressRoute` it may
   list, never its `secretRef` or `connection` (REP-15). garam keeps
   them as part of the instance's latest report, answers them in
   `getInstanceReport`, and lists the model routes of every instance
   of the organization in `GET /v1/orgs/{org}/model-routes`
   (`listModelRoutes`, `iam:org.read`). A route the latest report does
   not carry, or of an instance whose registration was deleted, is
   gone from the list and from a bot's choices.
3. **A bot chooses its model route by name.** A Bot's
   `spec.agent.accounts` names the routes its harness may use, as
   ADR-0307 had it name a key, and allows a paid key with
   `agent.paidKeys: true`, since a route's key is one (interface 1
   ACCT-2). garam refuses a declaration that names
   a route the latest report of the instance it is placed on does not
   carry as a model route, whose provider does not serve the bot's
   harness, or that does not allow the bot's model, so a bot of one
   organization never names a route of another's cluster. The
   declaration carries the name alone, and the cluster's connector
   writes it in the bot's `EgressPolicy` (garam-bot-operator ADR 0120).
4. **A route's state is shown, with its reason.** Where a route's
   `Ready` is not `True` the screens that list it and the bot screen
   that names it say why, as the cluster said: the key is missing, the
   route was refused, or the cluster has not said. The text is display
   data.
5. **Usage is shown, never counted.** The model usage a report carries
   (REP-14, #3103) is the organization's to read; garam sets no limit
   on it. A limit is the route's, set on the cluster.
6. **The screens and the guides say how to register a route.** Each
   points to mvmd's operator guide for `EgressRoute` and the `Secret`
   in the gateway's namespace that it names.

## Consequences

- No key of an organization passes through garam, so a compromise of
  garam yields route names and states, not keys.
- A route is usable from garam only once its cluster's connector is
  given the right to list routes (`connector.readRoutes`) and has
  reported; until then the bot screen offers none, and a bot that
  reaches its model with an API key waits.
- Routes appear within one report of being registered, and disappear
  within one report of being deleted, since each report replaces the
  last.
- The default-cluster connector binds no key; a bot on it that reaches
  its model with an API key has none.
- garam-server drops `platform/internal/modelkey`, the model-key write
  API and its serve wiring, and the console's key input, and adds the
  route check and `listModelRoutes`.

## Rejected

- **Keep sealing for a garam-run cluster.** No garam-run bot cluster
  ships in the first release, and the Machine API it sealed for is
  gone.
- **garam reading the cluster's routes itself.** garam holds no right
  on an organization's cluster (#2998).
- **A route field of its own on a Bot.** `agent.accounts` already
  names what a harness may use, and a route is one.
