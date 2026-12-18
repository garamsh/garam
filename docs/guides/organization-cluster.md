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

Your bots' model provider keys stay on your cluster. garam runs no
model gateway (garam-bot ADR 0096) and reads an organization's keys by
name alone
([ADR-0324](../architecture/adr/0324-a-personal-secret-is-kept-only-in-its-pcs-keychain-and-reaches-a-bot-only-as-a-stand-in-and-the-desktop-reads-an-organizations-api-keys-by-name-alone.md)).

- In a Pod workspace, the chart's tool proxy holds the key, so no
  workspace does (`bot/operator/README.md`, §5. Write your values).
- On mvmd, a key is registered with the cluster's egress gateway. The
  steps to register, replace and remove one are garamsh/mvmd#1147, open
  on 2026-12-18.

## 3. Register the cluster in garam

In garam's console, in your organization:

1. Open **Apps** and install **garam-bot connector** over the whole
   organization, then let it host bots on its page. A cluster is an
   instance of that installation
   ([clusters.md](../architecture/clusters.md)).
2. Open **Places** and choose **Register a cluster**, which leads to
   the connector's page, and choose **Create an instance**. Give it a
   name your organization will know it by.
3. garam shows, once:
   - the one-time **registration token**, good for one registration
     within the hour;
   - the **connection URL**, garam's machine listener;
   - the **machine origin**;
   - the **root certificate** garam's certificate chains to.
   Keep the token in a file `token` and the root in `garam-root.pem`.
   garam keeps no copy of the token to show again; if it is lost or
   expires, reissue it from the instance's page.

## 4. Install the chart

Follow `bot/operator/README.md`, §Installing it on your cluster, steps
2 to 6, with the values step 3 gave you:

| Chart value | From step 3 |
|---|---|
| `connector.garamURL` | the connection URL |
| `connector.garamMachine.url` | the connection URL |
| `connector.garamMachine.origin` | the machine origin |
| `connector.garamRoot.configMap` | a ConfigMap holding `garam-root.pem` under `ca.crt` |
| the Secret `connector.registrationToken` names | `token` |

The connector registers with the token the first time it starts, with
a key it generates on the cluster. The token is spent then, whatever
the outcome.

## 5. See it connected

- `kubectl -n garam-system logs deploy/garam-connector` shows the
  cluster registered.
- In garam, **Places** lists the cluster with its last contact, and the
  instance's page shows its keys and the bots placed on it.
- Delete the token's Secret once it registered:
  `kubectl -n garam-system delete secret garam-connector-registration`.

From here, a bot your organization places on this cluster in garam
runs there. An organization with no registered cluster has no place to
run its bots, and the console says so.

## Ending a registration

- Remove the chart from the cluster first: `bot/operator/README.md`,
  §Removing.
- Then delete the instance on its page in garam. That revokes its keys;
  nothing on the cluster is touched, since garam never reaches it. A
  later install registers again with a new instance's token.
