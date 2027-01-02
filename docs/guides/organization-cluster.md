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
- Registering the cluster again
- Bots garam did not declare
- Upgrading from 0.1.x to 0.2.0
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

- Register each key as a model provider
  ([mica's lib/capabilityapi](https://github.com/garamsh/mica/tree/lib/capabilityapi/v1.0.0-rc.11/lib/capabilityapi),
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

In the garam console, in your organization:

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
   garam keeps no copy of the token to show again. If it is lost or
   expires, choose **Reissue registration token** under **Keys** on the
   cluster's page.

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
   or node CIDR), as the chart's `values.yaml` describes. The audience,
   scope and host come from the service the bot declares in garam, so
   the chart names none.

A service a bot declares, or no longer does, reaches its running
workspace within about 15 seconds, and the workspace is not made again.

## Registering the cluster again

A lost key or token needs no new registration. **Reissue registration
token**, under **Keys** on the cluster's page, answers a token for the
registration you have. Put it in the Secret that
`connector.registrationToken` names: a connector that holds no
registration, or whose key garam refuses, registers with it, and the
bots go on as they were.

**A new registration stops the bots of the old one.** Each bot's object
names the registration that declared it, in the annotation
`garam.sh/cluster`, and the operator runs the current one's alone:

- The bot's process ends, and its `Available` condition is `False` with
  the reason `NotFromGaram`. Its object, its workspace and its files
  stay, and the workspace may still run (§Bots garam did not declare).
- garam no longer lists it. Deleting the old registration deletes its
  declarations in garam and touches nothing on the cluster.
- A bot declared on the new registration under the same namespace and
  name is not applied: its outcome is `conflict`, held by "a garam-owned
  object of another cluster record".

These commands take `bots` as your bots' namespace. They list each bot
with its registration, and then name the current one:

```sh
kubectl -n bots get bots -o custom-columns='NAME:.metadata.name,REGISTRATION:.metadata.annotations.garam\.sh/cluster,WHY:.status.conditions[?(@.type=="Available")].reason'
kubectl -n garam-system get configmap garam-connector-trust -o jsonpath='{.data.garam-cluster}'
```

### Bring a bot back with its files

A workspace belongs to its bot's object, by the object's UID, so keep
the object and hand it to the new registration:

1. Declare the bot on the new registration in garam, with the
   namespace, the name and the workspace's name
   (`spec.workspaces[].name`) it has on the cluster, and no disk size.
   To garam it is a new bot, with an identifier of its own.
2. Read the new declaration's identifier (`listInstanceDeclarations` in
   `api/openapi.yaml`).
3. Name the new registration and declaration on the object. `<org>` is
   the part of the registration between `grn:` and the first `/`:

   ```sh
   kubectl -n bots annotate bot <name> --overwrite \
     garam.sh/cluster=<the current registration> \
     bot.garam.sh/source=grn:<org>/iam/bot/<declaration identifier> \
     bot.garam.sh/source-generation=1
   ```

The connector then applies the declaration to that object, the operator
starts the bot, and it takes up the workspace it had. Do not delete the
object and let garam make it again: that is another UID and an empty
workspace, and the old one is deleted with its files.

### Before you delete what is old

- **An old bot's object.** The connector deletes its workspace about ten
  minutes after the object is gone, and the workspace's volume claim
  with it. Copy the files you need out of `/workspace` first.
- **The old registration in garam.** Its declarations go with it and are
  not kept elsewhere, so write down what you will declare again.
- **Neither, until** the first command above shows no bot you still want
  under the old registration, and each one you brought back is running.

## Bots garam did not declare

On a cluster connected to garam, a `Bot` written by hand or by GitOps
does not run: its process ends with the reason `NotFromGaram`. The first
command of §Registering the cluster again shows it with no registration.

**Its workspace is left as it was, and may still run.** The connector no
longer starts or stops it, so it holds its CPU and memory until you act.
With `bot-sandboxes` as your `workspaces.agentSandbox.namespace`:

```sh
kubectl -n bot-sandboxes get sandboxes.agents.x-k8s.io \
  -L bot.garam.sh/bot-namespace,bot.garam.sh/bot-name
```

A Pod workspace is a Pod and a claim in `workspaces.namespace`, with the
same labels. Then, for each one:

- **To keep the work,** copy the files you need out of `/workspace`, and
  declare a bot in garam under another name: garam refuses a name an
  object of the cluster's own holds.
- **To stop a Sandbox and decide later,** suspend it. That ends its Pod
  and keeps its claim. Where `workspaces.agentSandbox.dataVolume` is
  `none` there is no claim, and the files go with the Pod.

  ```sh
  kubectl -n bot-sandboxes patch sandboxes.agents.x-k8s.io <name> \
    --type merge --patch '{"spec":{"operatingMode":"Suspended"}}'
  ```

- **To remove it,** delete the bot: `kubectl -n bots delete bot <name>`.
  The connector deletes the workspace about ten minutes later.

**Deleting the bot or its Sandbox deletes the volume claim too, and the
files in it.** Whether the storage behind it is kept is the reclaim
policy of its StorageClass.

## Upgrading from 0.1.x to 0.2.0

0.2.0 removes the kinds `WorkspaceClass` and `BotPool`, and a bot states
its own workspace
([ADR-0442](../architecture/adr/0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)).
`bot/operator/README.md`, §Upgrading, has the commands. This is the
order and what to decide.

**Before you start:**

- List the bots garam did not declare, with the first command of
  §Registering the cluster again. They stop with this upgrade.
- Where `workspaces.agentSandbox.dataVolume` is `none`, copy each bot's
  files out: the upgrade replaces each running workspace's Pod once.
  With a claim, the files stay.

**The order:**

1. **The sandbox implementation and its `ModelProvider`s** (§2), one for
   each `EgressRoute` of a model, under the same name. The connector no
   longer reads an `EgressRoute`. A bot has the internet only where the
   implementation announces `internet-egress/v1`.
2. **The two CRDs of the chart,** `bots` and `workspaces`, applied over
   the ones there. Helm does not upgrade them.
3. **The chart,** with the values below. It moves the connector, the
   manager and the rest together.
4. **garam-server, where you run your own,** right after. The connector
   goes first because the new garam-server refuses a report that names a
   removed kind. Your bots run on in between: the new connector reads
   past the class an earlier garam-server writes, and gives a new
   workspace the sizes of `workspaces.defaultResources`.

**The values:**

| Value | What to do |
|---|---|
| `connector.tokenBroker.services` | Remove it. The chart refuses to render with it: a service's audience, scope and host come from the bot's declaration. |
| `connector.readRoutes` | Remove it. It is now `connector.readModelProviders`, on by default. Nothing warns of the old name. |
| `workspaces.provider` | Set `pod` or `agent-sandbox`. It is required where `workspaces.agentSandbox.namespace` is set. A workspace that exists stays where it was made. |
| `workspaces.defaultResources` | Set the `cpu`, `memory` and `disk` a workspace gets where its bot asks none. Take them from the `WorkspaceClass` your bots used. A changed `cpu` or `memory` also reaches workspaces that exist, and a changed `disk` new ones alone. |

**Do not delete the old CRDs yet.** The upgrade leaves
`workspaceclasses.bot.garam.sh` and `botpools.bot.garam.sh` on the
cluster, and nothing of 0.2.0 reads them.

- Deleting a CRD deletes every object of its kind. Going back to 0.1.x
  needs these, so delete the two only once 0.2.0 has run your bots and
  you will not go back.
- Never delete `bots.bot.garam.sh`, `workspaces.bot.garam.sh` or
  agent-sandbox's `sandboxes.agents.x-k8s.io`: your bots, their
  workspaces and their files go with them.

## Ending a registration

- Remove the chart from the cluster first: `bot/operator/README.md`,
  §Removing.
- Then delete the instance on its page in garam. That revokes its keys;
  nothing on the cluster is touched, since garam never reaches it. A
  later install registers again with a new instance's token, and bots
  left on the cluster are then of the old one (§Registering the cluster
  again).
