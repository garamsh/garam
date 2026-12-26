# Running an organization's bots on its own cluster

How an organization's administrator registers a cluster with garam and
connects it, from an empty cluster to bots running there. garam.sh runs
no bot cluster: an organization's bots run on a cluster it registered
and operates, and it answers for that cluster's security
([ADR-0325](../architecture/adr/0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md)).

## Contents
- Before you start
- 1. Put mvmd on the cluster's hosts
- 2. Give the cluster its model keys
- 3. Register the cluster in garam
- 4. Install the chart
- 5. See it connected
- 6. Let bots reach codehub
- Ending a registration

## Before you start

- You hold the organization's `owner` or `admin` role in garam: only
  an administrator installs an app and creates or deletes an instance
  of it (`api/openapi.yaml`, tag `instance`).
- You administer a Kubernetes cluster that meets the chart's
  requirements: `bot/operator/README.md`, §Requirements.
- The cluster reaches garam on 443. garam never reaches into the
  cluster: its connector dials out, and garam holds no credential of it.

## 1. Put mvmd on the cluster's hosts

Only for bots that run in a microVM. A bot in a Pod workspace needs no
mvmd, and you go to step 2.

- Install mvmd on each host as garamsh/mvmd's
  `docs/operations/install.md` states (checked at
  `430d80f203f35a2897f161f0fa0ba121acca1550`).
- The chart's microVM workspaces also need agent-sandbox's controller
  and mvmd's RuntimeClass on the cluster (`workspaces.agentSandbox` in
  `bot/operator/deploy/charts/garam-connector/values.yaml`).
- mvmd's guide to running it under a cluster, keys and upgrades
  included, is garamsh/mvmd#1118, open on 2026-12-18.

## 2. Give the cluster its model keys

Your bots' model provider keys stay on your cluster, and garam never
receives one: it knows each model route by the name, hosts, models and
state your cluster's connector reports
([ADR-0341](../architecture/adr/0341-an-organizations-model-routes-and-keys-are-registered-on-its-cluster-and-garam-knows-each-route-by-name-and-state-and-seals-no-key.md)).
garam runs no model gateway (garam-bot ADR 0096).

- Register each key as a model provider (`specs/sandbox-capabilities`,
  capability `egress`):
  1. Write the key as a `Secret` in the egress gateway's namespace, the
     one your sandbox implementation is configured with. A provider
     reaches no Secret of another namespace.
  2. Write a cluster-scoped `ModelProvider`
     (`sandbox.garam.sh/v1alpha1`) naming the model API's `provider`
     (`anthropic` or `openai`), its `host` and its `allowedModels`, and
     the Secret by `secretRef.name` and `secretRef.key`.
  3. Read its `Ready` condition: `True` once the gateway can use it,
     `False` with `KeyMissing` where the Secret or its key is not
     there, or `Rejected` where the provider was refused.
- In step 4, the chart lets the connector list the providers where its
  agent-sandbox place is on. It reads no Secret.
- In garam, a bot names the route it uses by its name, from the
  routes the cluster it runs on reported. A route whose key is missing
  or refused is shown with that reason.
- A Pod workspace binds no model route: a bot that reaches its model
  with an API key runs in a microVM workspace.

## 3. Register the cluster in garam

In garam's console, in your organization:

1. Open **Connectors** and, under **Bot clusters**, choose **Register a
   bot cluster**. The first time, this installs the connector program:
   install it over the whole organization, then choose **Allow bots to
   run**. A cluster is an instance of that installation
   ([clusters.md](../architecture/clusters.md)).
2. Choose **Register a bot cluster** and give the cluster a name your
   organization will know it by.
3. garam shows, once:
   - the one-time **registration token**, good for one registration
     within the hour;
   - the **connection URL**, garam's machine listener;
   - the **machine origin**;
   - the **root certificate** garam's certificate chains to.
   Keep the token in a file `token` and the root in `garam-root.pem`.
   garam keeps no copy of the token to show again; if it is lost or
   expires, disconnect the cluster from its row's menu and register it
   again.

## 4. Install the chart

Follow `bot/operator/README.md`, §Installing it on your cluster, steps
2 to 6, with the values step 3 gave you:

| Chart value | From step 3 |
|---|---|
| `connector.garamURL` | the connection URL |
| `connector.garamAudience` | garam's issuer identifier, `https://<host>/api` |
| `connector.garamMachine.url` | the connection URL |
| `connector.garamMachine.origin` | the machine origin |
| `connector.garamRoot.configMap` | a ConfigMap holding `garam-root.pem` under `ca.crt` |
| the Secret `connector.registrationToken` names | `token` |

The connector registers with the token the first time it starts, with
a key it generates on the cluster, and with the workload identity it
proves itself by at every bot's token exchange: the issuer and subject
of its own projected ServiceAccount token, whose audience defaults to
`<machine origin>/oauth/token`, and the API server's service account
keys. You write none of them; the connector sends them again at each
start and whenever the keys change. The token is spent then, whatever
the outcome.

## 5. See it connected

- `kubectl -n garam-system logs deploy/garam-connector` shows the
  cluster registered.
- In garam, **Places** lists the cluster with its last contact, and the
  instance's page shows its keys, the model routes it reported and the
  bots placed on it.
- Delete the token's Secret once it registered:
  `kubectl -n garam-system delete secret garam-connector-registration`.

From here, a bot your organization places on this cluster in garam
runs there. An organization with no registered cluster has no place to
run its bots, and the console says so.

## 6. Let bots reach codehub

A bot that names `codehub` in `permissions.services` reaches it through
the cluster's egress gateway, which puts the bot's own token in place
of a placeholder the workspace sends; the workspace never holds the
token (bot ADR 0108). A bot whose service is not connected shows it in
its `ServicesAvailable` condition (`kubectl get bot <name> -o yaml`),
with the service names. The cluster needs two things:

1. **No `ModelProvider` named `codehub`.** The connector writes the
   connection itself, from the service the bot declares, and a name
   that is also a model provider's has no token put in, so the
   condition is then `NoRoute` and says so.
2. **The connector's token broker.** Set `connector.tokenBroker.senders`
   to the egress gateway (its namespace, ServiceAccount and pod labels
   or node CIDR), and name the `codehub` connection under
   `connector.tokenBroker.services` with its `audience`, `scope`,
   `hosts` and `header`, as the chart's `values.yaml` describes. A
   connection not named there is asked of garam.

A service a bot declares, or no longer does, reaches its running
workspace within about 15 seconds, and the workspace is not made again.

## Ending a registration

- Remove the chart from the cluster first: `bot/operator/README.md`,
  §Removing.
- Then delete the instance on its page in garam. That revokes its keys;
  nothing on the cluster is touched, since garam never reaches it. A
  later install registers again with a new instance's token.
