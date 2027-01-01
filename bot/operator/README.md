# garam-bot-operator

garam's operator, which an organization installs on its own Kubernetes cluster to run its bots there: a manager reconciles each `Bot` into a workload, and the connector and the tool proxy serve it. The connector connects the cluster to garam by dialing out.

## Contents
- Scope
- Installing it on your cluster
- Upgrading
- Removing
- What it does
- A bot on Adam's body
- Status
- Images
- Requirements for contributing
- Running the checks
- Running the operator
- Rules

## Scope

This is a product an organization installs on its own cluster ([ADR 0114](docs/architecture/adr/0114-ship-the-operator-as-a-product-an-organization-installs-on-its-own-cluster-and-watch-no-release-namespace.md)). What you install is the chart `deploy/charts/garam-connector/`, which runs the programs below.

- **You install and run it.** Your cluster administrator installs, upgrades and removes it, and chooses its namespaces, network plugin, egress, model provider key and tools' credentials. Your organization holds the cluster's operation and its security.
- **Your cluster connects to garam; garam never reaches in.** The connector registers by dialing garam with a one-time token, pulls your organization's bot declarations, and makes each bot and its workspace inside your cluster. garam stores no kubeconfig or token of your cluster, and your cluster opens no inbound port. Terminal, files, preview and wake travel only a live tunnel the connector opens outward (garamsh/garam#2998).
- **Nothing in it is set for one cluster.** Every address, image, namespace and policy is a value you give; the chart refuses to render where one it needs is missing.
- **Without garam**, the chart also runs bots a cluster declares itself, with garam off (`deploy/charts/garam-connector/README.md`).

`docs/architecture/connector.md` states what the chart renders and the rights each program holds.

## Installing it on your cluster

The steps below take an empty cluster to one connected to garam. `deploy/charts/garam-connector/README.md` describes each further option, and `values.yaml` every value.

### Requirements

- **Kubernetes 1.35, 1.36 or 1.37**, any conformant distribution. The chart refuses an older cluster (`kubeVersion` in `Chart.yaml`).
- **A network plugin that enforces NetworkPolicy**, egress included, such as Cilium or Calico. Each program's NetworkPolicy, and every bot workspace's, holds only where it is enforced.
- **PodSecurity admission**, which Kubernetes runs by default. Every namespace the chart renders enforces `restricted`.
- **Helm** (the chart's checks run 4.3.1) and **`kubectl`**, as a user who may create CRDs, namespaces, Roles and RoleBindings.
- **Egress from the cluster to garam on 443**, directly or through an HTTP proxy (`proxy.url`).
- **For microVM workspaces only:** agent-sandbox's controller and the RuntimeClass its sandbox executor publishes on the cluster (`workspaces.agentSandbox`).

### 1. Create the cluster in garam

In garam's console, install the app **garam-bot connector** in your organization, then on the organization's **Places** page choose **Register a cluster** and create an instance (garam's `docs/guides/organization-cluster.md`). garam shows, once:

- a one-time **registration token**;
- garam's **connection URL**, its machine listener: the cluster-connection routes are under it, and your bots fetch their tasks there;
- garam's **machine origin**;
- the **root certificate** garam's certificate chains to.

Keep the token in a file, `token`, and the root in `garam-root.pem`. The token is read once, while the cluster is not registered.

### 2. Get the chart and the images

Both come from `registry.garam.sh`, which serves them to anyone, so your cluster pulls with no login (operator ADR 0118). Each operator release publishes them under one version, `<version>`, such as `0.1.0-dev.14`:

- **The chart:** `oci://registry.garam.sh/garam/charts/garam-connector`, at `--version <version>`.
- **The images:** the release's notes list each one as `<repository>:<version>@sha256:<digest>`, the form the chart requires: the manager, the connector and the tool proxy (`garam/bot/operator-*`), the bot runtime (`garam/bot/runtime`), the workspace helper (`garam/bot/workspacefile`), the Claude Code workspace (`garam/bot/claude-code`) and the adapter of a bot on Adam (`garam/bot/body-adapter`, for `images.bodyAdapter`, which is set only with `images.adam`). The registry does not yet serve the last one without a login. Use them as written: the digest is what your cluster runs.

To check what the registry holds for a version:

```sh
helm show chart oci://registry.garam.sh/garam/charts/garam-connector --version <version>
crane digest registry.garam.sh/garam/bot/operator-manager:<version>
```

### 3. Create the namespaces and the Secrets

Pick a namespace for the release and at least one for your bots. The release namespace is never one of the bots' namespaces: the chart refuses it, since the manager's rights there would let it run a Pod as the connector.

```sh
kubectl create namespace garam-system
kubectl create namespace bots
kubectl -n garam-system create secret generic garam-connector-registration --from-file=token=token
kubectl -n garam-system create configmap garam-root --from-file=ca.crt=garam-root.pem
```

### 4. Find your API server's address

The programs' NetworkPolicies admit the Kubernetes API by address, which no portable selector names:

```sh
kubectl get endpointslices -n default -l kubernetes.io/service-name=kubernetes \
  -o jsonpath='{range .items[*]}{.endpoints[*].addresses}{" "}{.ports[*].port}{"\n"}{end}'
```

Give a range holding every address it prints, and the port. On a managed control plane whose addresses change, give the range they are drawn from.

### 5. Write your values

```yaml
# values.yaml
watchNamespaces: [bots]
images:
  manager: registry.garam.sh/garam/bot/operator-manager:<version>@sha256:<digest>
  connector: registry.garam.sh/garam/bot/operator-connector:<version>@sha256:<digest>
  runtime: registry.garam.sh/garam/bot/runtime:<version>@sha256:<digest>
apiServer:
  cidr: <the range from step 4>
  port: <the port from step 4>
connector:
  garamURL: <garam's connection URL>
  garamAudience: <garam's issuer identifier, https://<host>/api>
  garamRoot:
    configMap: garam-root
  garamMachine:
    url: <garam's connection URL>
    origin: <garam's machine origin>
```

`garamAudience` is the audience of the token a bot's process presents to garam. With the tool proxy on it is also where the task tools of your bots are called, so the connector must reach its host: where no proxy is set and `garamEgressCIDR` is narrowed to `garamURL`'s address, set `connector.garamAPIEgressCIDR` to the issuer's. The connector proves its own workload to garam by a projected ServiceAccount token whose audience defaults to `<garamMachine.origin>/oauth/token`, and registers that token's issuer and subject and the API server's service account keys for the cluster, so you write none of them. Where `garamMachine.origin` is unset, set `connector.workloadIdentity.audience` to garam's token endpoint. With SPIFFE instead, see `connector.workloadIdentity` in `values.yaml`.

Your bots need their workspaces too. Add the Pod workspaces, whose model calls go to your cluster's egress gateway (garam runs no model gateway, garam-bot ADR 0096), with the tool proxy, which holds your organization's model provider key so no workspace does, and the tool proxy, which holds your tools' credentials the same way:

```yaml
images:
  workspaceHelper: registry.garam.sh/garam/bot/workspacefile:<version>@sha256:<digest>
  toolProxy: registry.garam.sh/garam/bot/operator-tool-proxy:<version>@sha256:<digest>
  agents:
    claude-code: registry.garam.sh/garam/bot/claude-code:<version>@sha256:<digest>
workspaces:
  namespace: bot-workspaces
  pod:
    egressLLMURL: <your egress gateway's LLM listener URL>
    egress:
      - {cidr: 0.0.0.0/0, protocol: udp, port: 53}
      - {cidr: 0.0.0.0/0, protocol: tcp, port: 53}
toolProxy:
  enabled: true
  namespace: garam-tool-proxy
  credentialsNamespace: garam-tool-credentials
  ownRanges: [<your Service CIDR>, <your Pod CIDR>]
```

The chart renders `bot-workspaces`, `garam-tool-proxy` and `garam-tool-credentials` itself, so do not create them. `deploy/charts/garam-connector/README.md` gives the microVM workspaces, a proxy to garam, metrics and the rest.

### 6. Install

```sh
helm install garam oci://registry.garam.sh/garam/charts/garam-connector --version <version> \
  --namespace garam-system --values values.yaml
```

kubectl -n garam-system rollout status deploy/garam-connector deploy/garam-manager
```

### 7. Check the connection

- `kubectl -n garam-system logs deploy/garam-connector` shows the cluster registered.
- garam's **Places** page lists the cluster with its last contact.
- You may now delete the registration token's Secret: `kubectl -n garam-system delete secret garam-connector-registration`.

From here, bots your organization places on this cluster in garam appear as `Bot` objects in `bots`, each with its workspace in `bot-workspaces`.

## Upgrading

1. Read the release's notes for its image references and the Kubernetes versions it supports. Upgrade the operator before the cluster moves to a Kubernetes minor the running release does not support.
2. Apply the release's CRDs. Helm installs `crds/` on the first install only, and never upgrades them:

   ```sh
   helm pull oci://registry.garam.sh/garam/charts/garam-connector --version <version> --untar
   kubectl apply --server-side --force-conflicts -f garam-connector/crds/
   ```

3. Upgrade with the same values and the new image references, and with `connector.garamAudience` set where the release you come from lacks it. The connector, the manager, the tool proxy and the runtime image of one release are upgraded together, the chart with them: an image of an earlier release does not start under the flags a later chart gives it, the chart refuses a connector and a tool proxy of different tags, a bot's runtime and its adapter of another release do not agree on the token they hand each other (bot ADR 0108), and the connector of the new release registers the cluster's workload identity with garam by itself, at its start.

   ```sh
   helm upgrade garam oci://registry.garam.sh/garam/charts/garam-connector --version <version> \
     --namespace garam-system --values values.yaml --wait
   ```

Changing `workspaces.agentSandbox.dataVolume` moves no files. A Sandbox made under the old value keeps running, and an acquire that would replace its workload is refused, so copy its files out, delete the Sandbox and copy them into the new one.

Where `workspaces.agentSandbox.dataVolume` is `none`, an upgrade that changes the workspace image or the workspace helper image empties each bot's `/workspace`. On mvmd, set `dataVolume` to `none` rather than `claim`: mvmd ignores a PersistentVolumeClaim with no error (garamsh/mica#833), so the files are written to the VM's disk and go with the VM.

**After a rollback to a release that keeps no key pins, empty them before you upgrade again.** The connector keeps the keys its bots' credentials are pinned to in the Secrets `garam-connector-key-pins-0` to `-15` (operator ADR 0131), and a release without them does not write what it pins there. `helm rollback` deletes the Secrets, so the next upgrade makes them empty. A tool that applies the chart and prunes nothing leaves them, so empty them yourself while the earlier release runs:

```sh
for n in $(seq 0 15); do
  kubectl -n garam-system patch secret "garam-connector-key-pins-$n" --type merge --patch '{"data":null}'
done
```

Empty them the same way after you restore the release namespace from a backup, then restart the connector. A start that finds the Secrets empty refuses the credentials issued before it and in its first 30 seconds, so bots wait up to 8 minutes for their next one.

**A bot that stays refused with `invalid_key` after its container restarted** runs on a node whose clock was set back or whose container state was lost, so the connector cannot tell its new container from an earlier one. Delete the bot's Pod: the one made in its place is pinned anew.

**From the first release of bot ADR 0148, a message to a bot starts no task:** the bot reads it by garam's tools. Set `toolProxy.enabled=true` before that upgrade, since those tools reach a bot through the tool proxy, and have garam's server at a release that lists a bot's messages to it. A message a bot is at work on during the upgrade may stay in its mailbox and be done a second time.

**A rollback to a release before that one starts the waiting messages.** Its bots poll their mailboxes, and each message a bot has not taken, of up to 30 days, starts a task, the oldest first. Before you roll back, have each bot read its messages, or remove the bots that must not do that work.

**The upgrade to the first release that reports a bot's availability (bot ADR 0143) starts every running bot again once.** A bot with no garam identity loses the messages it has not read, which are in an `emptyDir` of its Pod.

**After a rollback to a release before that one, remove the bots' `Available` conditions,** which stay at their last value since nothing writes them any more. Run it again where a patch is refused as a conflict. It needs `jq`:

```sh
for bot in $(kubectl -n bots get bots.bot.garam.sh -o name); do
  kubectl -n bots patch "$bot" --subresource=status --type merge --patch "$(kubectl -n bots get "$bot" -o json |
    jq -c '{metadata: {resourceVersion: .metadata.resourceVersion}, status: {conditions:
      [.status.conditions[]? | select(.type != "Available" or .reason == "NotFromGaram")]}}')"
done
```

The cluster keeps its key: the chart never rewrites the identity Secret. The connector is replaced, not rolled, so the live tunnel drops for a moment while bots keep running.

## Removing

1. Delete your bots first, so the manager removes what it built for each: `kubectl -n bots delete bots,workspaces --all`. Where bots run on Adam's bodies, move them to another engine before that, and delete the model keys' Secrets in the bodies' namespace.
2. `helm uninstall garam --namespace garam-system`. It deletes the programs, their rights, the claims in the release namespace, the workspace namespace with every workspace in it, and the identity Secret, with the cluster's key.
3. Delete the cluster in garam, which revokes its keys. A later install registers again with a new token.
4. What stays until you delete it: interface 1's CRDs, the tool proxy's namespace with its keys, the tool Secrets' namespace, the agent-sandbox namespace with its Sandboxes and their claims, the bodies' namespace with its network policy, the model keys' Secrets and the volumes that hold conversations, and the namespaces you created. Delete the keys' Secrets first. Deleting the agent-sandbox namespace deletes the bots' files in it; a release installed again under the same name and namespace takes it over.

   ```sh
   kubectl delete crd bots.bot.garam.sh workspaces.bot.garam.sh
   ```

   A cluster that ran a release before 0.2.0 may also hold the definitions of kinds interface 1 has removed. Nothing reads them, no upgrade deletes them, and `kubectl get crd | grep bot.garam.sh` lists them.

## What it does

The repository builds four binaries:

| Binary | Code | What it does |
|---|---|---|
| Manager | `cmd/main.go`, `internal/controller/`, `internal/workload/` | Reconciles each `Bot` into a StatefulSet of one in the cluster |
| Connector | `cmd/connector/` | Holds the cluster's identity, syncs declarations with `garam`, and serves every Bot's workspace |
| Tool proxy | `cmd/tool-proxy/` | Serves the bots' tools |

`docs/architecture/connector.md` is the record of the manager and the connector. The manager holds no `garam` identity and calls no `garam` route; the connector is the only program that talks to `garam`.

It is not the agent. The in-house agent it was built for, of the `sherlock` type, was removed by root ADR 0040, and its `Agent` kind by [ADR 0102](docs/architecture/adr/0102-remove-the-agent-kind-the-control-service-and-the-managers-garam-identity.md).

## A bot on Adam's body

No release turns this on yet ([garam-bot's ADR 0153](../docs/architecture/adr/0153-a-bot-whose-harness-is-adam-runs-on-adams-body-behind-interface-2-and-changes-engine-between-two-runs.md)). Where it is on, a bot's engine changes to or from `adam` between two runs, and the Bot's `Running` condition says that the change waits. These are for the cluster's administrator.

- **A broken engine is changed at once** by a mark with the generation of the Bot's declaration:

  ```sh
  kubectl -n "$NAMESPACE" annotate bot "$BOT" --overwrite \
    bot.garam.sh/change-engine-now="$(kubectl -n "$NAMESPACE" get bot "$BOT" -o jsonpath='{.metadata.generation}')"
  ```

  - **A turn that was not finished may be done twice**, and so may what it had sent outside: a mail, or a write at a connector or another service. Look at what the bot was doing first.
  - It is for the change the Bot declares now, once. After another change of the declaration it does nothing, so write it again. To take it back before the engine has ended, declare the engine before again.
  - The change waits until the Pods of the engine before are gone, and `Running` says so. On a node that does not answer they stay until the node is back or the cluster lets go of them. Delete one by force only when the node is off for certain: otherwise both engines may run.
  - It does nothing in the three cases below.
- **A change that waits for long** may be one that no end of a run brings about:
  - **The engine and the first workspace were changed together**, also where the bot had no workspace before. Put the workspace back first, and change it after the engine has changed. Do not delete the StatefulSet here: the workspace before still has its Pods, and nothing would see that they ended before the new engine starts.
  - **The bot's workspace is at a place that does not run `adam`.** The bot's calls are refused `unsupported`. Declare the engine before again.
  - **The bot's workspace was never made**, so the bot has neither a Sandbox nor a workspace at another place. Delete the bot's StatefulSet, and the manager makes it anew with the engine declared. Delete it in this case alone.
- **Every call of a bot fails because the annotation `bot.garam.sh/runs` cannot be read.** Take it off the bot's Sandbox, in the namespace of the Sandboxes. The connector begins a new record, by which one earlier turn may be left:

  ```sh
  kubectl -n "$SANDBOXES" get sandboxes -l bot.garam.sh/bot-namespace="$NAMESPACE",bot.garam.sh/bot-name="$BOT"
  kubectl -n "$SANDBOXES" annotate sandbox "$SANDBOX" bot.garam.sh/runs-
  ```
- **The condition `bot.garam.sh/EngineReady` may stay on a Bot after this was turned off.** Nothing reads it then. It is taken off once this is on again and the bot's process calls.

## Status

The manager reconciles `Bot`, interface 1 (`bot.garam.sh`), whose Go types come from garam-bot's `api/declaration/v1alpha1`. This module defines no API kind of its own. `internal/controller/` reconciles a `Bot` into a StatefulSet it owns and records the outcome on the Bot's `Running` condition.

## Images

Each image is published to one repository, holding its release and development images told apart by tag ([ADR 0078](docs/architecture/adr/0078-publish-each-image-to-one-repository-and-tell-release-from-development-by-tag.md)):

| Image | Dockerfile | Repository |
|---|---|---|
| Manager | `Dockerfile` | `garam/bot/operator-manager` |
| Connector | `build/connector.Dockerfile` | `garam/bot/operator-connector` |
| Tool proxy | `build/tool-proxy.Dockerfile` | `garam/bot/operator-tool-proxy` |

A deployment references an image as `<repository>:<tag>@sha256:<digest>`. `docs/architecture/delivery.md` states the tag forms, how each image is published, and whether these repositories exist yet. This file claims no tag in them. Each release is the `operator release` run for a `bot/operator/v<version>` tag of `garamsh/garam`, whose release notes, in the run's summary and its `release-notes` artifact, list every image it published by digest and its chart (operator ADR 0118).

## Requirements for contributing

- Go — the version in `go.mod`
- Docker, or another container tool set through `CONTAINER_TOOL`
- `kubectl` and access to a cluster, for the deploy targets
- Kind, for `make test-e2e`

The Makefile downloads controller-gen, kustomize, setup-envtest, and golangci-lint into `bin/` on first use; they are not installed system-wide.

## Running the checks

`make ci` runs the whole check set — module tidiness, the lint configuration, lint, format, test, build, the image build context, and the action pins. An untidy `go.mod` or `go.sum` fails it first, with the fix named: run `go mod tidy` and commit what it changes. It is what CI invokes, and what to run before pushing. `make help` lists every target.

End-to-end tests need Docker and a cluster and are not part of that set: `make test-e2e` creates a Kind cluster, runs the manager's suite against it, and tears it down.

CI runs neither on `dev`: a pull request into `dev` gets no automated check, and both run only on the promotion of `dev` to `main`. So run `make ci` and `make test-e2e` before pushing, and report what ran in the pull request — that report is what a reviewer reads. `docs/architecture/integration.md` states which checks run where.

## Running the operator

These commands are for a contributor working against a development cluster, not an install: an organization installs the chart, as above. The manager they run caches every namespace (`docs/architecture/configuration.md`).

Against the cluster in the current kubecontext, with the manager on your machine:

```sh
go run ./cmd             # run the manager locally
```

`make run` runs the same program after the code generators, `fmt` and `vet`. Where the cluster serves `Bot`, the manager also needs `--bot-image`, `--release-namespace` and `--release-name`, and stops saying so without them.

The manager deployed into the cluster instead:

```sh
make docker-build docker-push IMG=<registry>/<repository>:<tag>
make deploy IMG=<registry>/<repository>:<tag>
```

`docker-push` runs `make verify-image-ref` first, which, outside a release run, refuses a reference under `garam/bot/operator-<image>` unless its tag is a 12-hex commit hash. `make build-installer IMG=<image>` writes a single applyable YAML to `dist/install.yaml`. `docs/architecture/delivery.md` states the procedure for publishing a development image.

`make build` builds `bin/manager`, `bin/connector` and `bin/tool-proxy`.

## Rules

This directory is garam's operator, a Go module of its own (`github.com/garamsh/garam/bot/operator`). Contributing to it means following the repository's conventions, not general practice.

- `../AGENTS.md` — the contribution contract, and who may change what
- `../docs/convention/README.md` — the index of every rule that governs code, tests, commits, and documents, `stack-kubebuilder.md` among them
- `docs/architecture/README.md` — how the operator is shaped now, and the decisions behind it
