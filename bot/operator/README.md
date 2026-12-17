# garam-bot-operator

garam's operator, which an organization installs on its own Kubernetes cluster to run its bots there: a manager reconciles each `Bot` into a workload, and the connector, the model gateway and the tool proxy serve it. The connector connects the cluster to garam by dialing out.

## Contents
- Scope
- Installing it on your cluster
- Upgrading
- Removing
- What it does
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
- **For microVM workspaces only:** agent-sandbox's controller and mvmd's RuntimeClass on the cluster (`workspaces.agentSandbox`).

### 1. Create the cluster in garam

On your organization's clusters page in garam (garamsh/garam#2996), create a cluster. garam shows:

- a one-time **registration token**, shown once;
- garam's **cluster-connection URL**;
- the **root certificate** garam's certificate chains to;
- garam's **machine listener URL and origin**, where your bots fetch their tasks.

Keep the token in a file, `token`, and the root in `garam-root.pem`. The token is read once, while the cluster is not registered.

### 2. Get the chart and the images

Organizations pull both from `registry.garam.sh`, which does not serve them yet (garamsh/garam#3040). Until it does:

- **The chart:** a checkout of `garamsh/garam` at the operator's release tag; the chart is `bot/operator/deploy/charts/garam-connector`.
- **The images**, each referenced as `<repository>:<tag>@sha256:<digest>`, which the chart requires: build them at the same tag and push them to a registry your cluster pulls from. `make build-images` here builds the manager's, the connector's, the model gateway's and the tool proxy's; `make build-images` in `bot/` builds the bot runtime (`garam/bot/runtime`), the workspace helper (`garam/bot/workspacefile`) and the Claude Code workspace (`garam/bot/claude-code`). Take each digest from the registry after the push.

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
  manager: <registry>/garam/bot/operator-manager:<tag>@sha256:<digest>
  connector: <registry>/garam/bot/operator-connector:<tag>@sha256:<digest>
  runtime: <registry>/garam/bot/runtime:<tag>@sha256:<digest>
apiServer:
  cidr: <the range from step 4>
  port: <the port from step 4>
connector:
  garamURL: <garam's cluster-connection URL>
  garamRoot:
    configMap: garam-root
  garamMachine:
    url: <garam's machine listener URL>
    origin: <garam's machine origin>
```

Your bots need their workspaces too. Add the Pod workspaces, with the model gateway, which holds your organization's model provider key so no workspace does, and the tool proxy, which holds your tools' credentials the same way:

```yaml
images:
  workspaceHelper: <registry>/garam/bot/workspacefile:<tag>@sha256:<digest>
  modelGateway: <registry>/garam/bot/operator-model-gateway:<tag>@sha256:<digest>
  toolProxy: <registry>/garam/bot/operator-tool-proxy:<tag>@sha256:<digest>
  agents:
    claude-code: <registry>/garam/bot/claude-code:<tag>@sha256:<digest>
workspaces:
  namespace: bot-workspaces
  pod:
    egress:
      - {cidr: 0.0.0.0/0, protocol: udp, port: 53}
      - {cidr: 0.0.0.0/0, protocol: tcp, port: 53}
modelGateway:
  enabled: true
  namespace: garam-model-gateway
toolProxy:
  enabled: true
  namespace: garam-tool-proxy
  credentialsNamespace: garam-tool-credentials
  ownRanges: [<your Service CIDR>, <your Pod CIDR>]
```

The chart renders `bot-workspaces`, `garam-model-gateway`, `garam-tool-proxy` and `garam-tool-credentials` itself, so do not create them. `deploy/charts/garam-connector/README.md` gives the microVM workspaces, a proxy to garam, metrics and the rest.

### 6. Install

```sh
helm install garam bot/operator/deploy/charts/garam-connector --namespace garam-system --values values.yaml
```

The model gateway waits for its provider key, which goes in the namespace the chart just rendered:

```sh
kubectl -n garam-model-gateway create secret generic garam-model-gateway-provider-key --from-file=key=<key-file>
kubectl -n garam-system rollout status deploy/garam-connector deploy/garam-manager
kubectl -n garam-model-gateway rollout status deploy/garam-model-gateway
```

### 7. Check the connection

- `kubectl -n garam-system logs deploy/garam-connector` shows the cluster registered.
- garam's clusters page shows the cluster connected, with its last contact.
- You may now delete the registration token's Secret: `kubectl -n garam-system delete secret garam-connector-registration`.

From here, bots your organization places on this cluster in garam appear as `Bot` objects in `bots`, each with its workspace in `bot-workspaces`.

## Upgrading

1. Read the release's notes for its image references and the Kubernetes versions it supports. Upgrade the operator before the cluster moves to a Kubernetes minor the running release does not support.
2. Apply the release's CRDs. Helm installs `crds/` on the first install only, and never upgrades them:

   ```sh
   kubectl apply --server-side --force-conflicts -f bot/operator/deploy/charts/garam-connector/crds/
   ```

3. Upgrade with the same values and the new image references:

   ```sh
   helm upgrade garam bot/operator/deploy/charts/garam-connector --namespace garam-system \
     --values values.yaml --wait
   ```

The cluster keeps its key: the chart never rewrites the identity Secret. The connector is replaced, not rolled, so the live tunnel drops for a moment while bots keep running.

## Removing

1. Delete your bots first, so the manager removes what it built for each: `kubectl -n bots delete bots,botpools,workspaces --all`.
2. `helm uninstall garam --namespace garam-system`. It deletes the programs, their rights, the claims, the workspace namespace with every workspace in it, and the identity Secret, with the cluster's key.
3. Delete the cluster in garam, which revokes its keys. A later install registers again with a new token.
4. What stays until you delete it: interface 1's CRDs, the model gateway's and the tool proxy's namespaces with their keys, the tool Secrets' namespace, and the namespaces you created.

   ```sh
   kubectl delete crd bots.bot.garam.sh botpools.bot.garam.sh workspaces.bot.garam.sh workspaceclasses.bot.garam.sh
   ```

## What it does

The repository builds four binaries:

| Binary | Code | What it does |
|---|---|---|
| Manager | `cmd/main.go`, `internal/controller/`, `internal/workload/` | Reconciles each `Bot` into a StatefulSet of one in the cluster |
| Connector | `cmd/connector/` | Holds the cluster's identity, syncs declarations with `garam`, and serves every Bot's workspace |
| Model gateway | `cmd/model-gateway/` | Serves the bots' model calls |
| Tool proxy | `cmd/tool-proxy/` | Serves the bots' tools |

`docs/architecture/connector.md` is the record of the manager and the connector. The manager holds no `garam` identity and calls no `garam` route; the connector is the only program that talks to `garam`.

It is not the agent. The in-house agent it was built for, of the `sherlock` type, was removed by root ADR 0040, and its `Agent` kind by [ADR 0102](docs/architecture/adr/0102-remove-the-agent-kind-the-control-service-and-the-managers-garam-identity.md).

## Status

The manager reconciles `Bot`, interface 1 (`bot.garam.sh`), whose Go types come from garam-bot's `api/declaration/v1alpha1`. This module defines no API kind of its own. `internal/controller/` reconciles a `Bot` into a StatefulSet it owns and records the outcome on the Bot's `Running` condition.

## Images

Each image is published to one repository, holding its release and development images told apart by tag ([ADR 0078](docs/architecture/adr/0078-publish-each-image-to-one-repository-and-tell-release-from-development-by-tag.md)):

| Image | Dockerfile | Repository |
|---|---|---|
| Manager | `Dockerfile` | `garam/bot/operator-manager` |
| Connector | `build/connector.Dockerfile` | `garam/bot/operator-connector` |
| Model gateway | `build/model-gateway.Dockerfile` | `garam/bot/operator-model-gateway` |
| Tool proxy | `build/tool-proxy.Dockerfile` | `garam/bot/operator-tool-proxy` |

A deployment references an image as `<repository>:<tag>@sha256:<digest>`. `docs/architecture/delivery.md` states the tag forms, how each image is published, and whether these repositories exist yet. This file claims no tag in them. `gh release list -R garamsh/garam-agent-operator` lists the releases.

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

`make build` builds `bin/manager`, `bin/connector`, `bin/model-gateway` and `bin/tool-proxy`.

## Rules

This directory is garam's operator, a Go module of its own (`github.com/garamsh/garam/bot/operator`). Contributing to it means following the repository's conventions, not general practice.

- `../AGENTS.md` — the contribution contract, and who may change what
- `../docs/convention/README.md` — the index of every rule that governs code, tests, commits, and documents, `stack-kubebuilder.md` among them
- `docs/architecture/README.md` — how the operator is shaped now, and the decisions behind it
