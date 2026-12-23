# Configuration

How this project's binaries are configured, and which repository owns each value.

## Current decisions

- The operator is configured by flags on the manager's command line and by nothing else. `cmd/main.go` parses them; no file, ConfigMap, or environment variable carries a value a deployer chooses. The base sets no environment variable on the manager.
- Every flag has exactly one owner, and there are two owners: this repository's base under `config/`, and the overlay that deploys that base. A flag neither sets runs at the default `cmd/main.go` declares, and leaving it unset is the base's decision.
- **The base owns a flag whose value is the same wherever this operator runs.** `config/manager/manager.yaml` sets it, and a deployment that wants another replaces the argument. It sets none of this project's own flags today: the manager's arguments there are the scaffold's `--leader-elect` and `--health-probe-bind-address` alone ([ADR 0102](adr/0102-remove-the-agent-kind-the-control-service-and-the-managers-garam-identity.md)).
- **The deploying overlay owns a flag that names something one cluster holds.** The base sets none of these, and a base that set one would ship one environment's values to every other.

| Flag | Why the overlay owns it |
|---|---|
| `--trust-configmap`, `--bot-token-audience` | The connector's names for its trust bundle and its credential's audience, `garam-connector-trust` and `garam-connector` by default, the same as the connector's own flags of those names (ADR 0097). A chart that renames one renames both. |

- **The connector chart, `deploy/charts/garam-connector/`, owns the Bot reconciler's flags that name its release** (ADR 0098), and sets them from its release and values; its `values.yaml` describes each value. The manager refuses to start a Bot reconciler without the first four.

| Flag | What it names |
|---|---|
| `--bot-image` | The garam-bot runtime image every Bot's Pod runs, by digest. |
| `--release-namespace`, `--release-name` | The chart's release. A Bot is built only in a namespace whose claim names `<release-namespace>/<release-name>`, and the connector publishes its trust bundle in the release namespace. |
| `--connector-url` | The connector's bot token server as a Bot's runtime reaches it, the Service in the release namespace. |
| `--watch-namespaces` | The namespaces the manager caches and acts in. In the release namespace, unless it is one of them, it caches the trust ConfigMap alone, so the chart's Roles name all it reads. The chart requires at least one and never the release namespace, and the manager refuses to start with the release namespace among them ([ADR 0114](adr/0114-ship-the-operator-as-a-product-an-organization-installs-on-its-own-cluster-and-watch-no-release-namespace.md)). Unset caches every namespace, as `config/`'s development deployment runs it. Among Leases it caches the claim alone either way. |
| `--tool-credentials-namespace` | The tool proxy's credentials namespace, `toolProxy.credentialsNamespace`, where the manager writes each Bot's tool Secret and catalog and sweeps a removed Bot's. The chart sets it only where `toolProxy.enabled` is set, and unset the manager copies no tool ([ADR 0105](adr/0105-copy-each-bots-tools-into-its-tool-secret-and-catalog-from-the-manager-and-sweep-a-removed-bots-on-owner-evidence.md)). |
| `--api-audience` | Repeatable: an audience the API server accepts besides its ServiceAccount issuer, `toolProxy.apiAudiences`, the connector's list. The manager mounts no subject for a federated tool of one, nor of its own `--workspace-audience` or `--bot-token-audience`, or the tool proxy's ([ADR 0106](adr/0106-mount-each-bots-federated-tool-subjects-in-its-pod-and-refuse-the-places-own-audiences-from-one-shared-set.md)). |
| `--controller-bindings-file` | The place's controller bindings, a JSON array of `{name, messageSourceUrl, messageOrigin, trust: {configMap, key}, httpsProxy, noProxy}`, which the chart renders from `controllers` and garam's `connector.garamMachine` into the ConfigMap `<release>-controllers`. A Bot whose `bot.garam.sh/managed-by` names one is given its binding and trust, and any other runs on its inbox. Unset, the place holds no binding ([ADR 0113](adr/0113-give-each-bot-of-a-controller-binding-the-binding-and-its-trust-from-the-charts-controllers.md)). |

- **The overlay for a cluster belongs in the repository that reconciles that cluster; where nothing reconciles it, the overlay lives here under `config/overlays/<environment>/`, and it is removed when something takes it.** A repository that reconciles a cluster does not thereby reconcile this operator in it, and `garamsh/gitops` did not until `garamsh/gitops#239` landed. It does now, so `admin@garam-dev`'s values are that repository's and this repository holds no overlay. Read on `admin@garam-dev` on 2026-09-05: an Argo CD `Application` named `gagent-operator` tracks this repository's `config/default` by path and revision, reports `Synced` and `Healthy`, and holds the manager's Deployment in its resource tree, where `argocd.argoproj.io/tracking-id` names that `Application`. On 2026-09-28 the `Application` tracking it is named `garam-agent-operator`. The annotation is what tells an owner from an applier; `app.kubernetes.io/managed-by: kustomize` is not, because Argo CD renders the same `config/` with the same kustomize and the label is present under either.
- **An image this project does not build is referenced the same way as one it does — `<repository>:<tag>@sha256:<digest>` — and where the registry holds no index, the platform manifest's digest is taken and the architecture it pins is recorded rather than left implicit.** That binds whoever references such an image, in whichever repository holds the overlay: a reference with no index above it pins one architecture, so the overlay records which, and a node of another fails to pull rather than mismatching silently.
- **What `config/` exposes so such an overlay can set those without restating the rest**, and what a change here may therefore not break:
  - `config/default` builds standalone, so a remote overlay or an Argo `Application` can reference it by path and revision.
  - The manager's Deployment carries one container, at index 0 of the Pod spec. `config/default/manager_metrics_patch.yaml` already addresses it that way.
  - The base sets none of them, so an appended argument is the only occurrence of a flag and no ordering decides which wins.
  - The manager's image is `controller:latest`, a name a consumer replaces rather than a registry this project claims. `make deploy` replaces it the same way, through a generated overlay under `dist/`.
- **No secret value is configured anywhere.** The manager holds no key of its own and the base mounts no Secret into it. Nothing an overlay sets carries a secret, and an overlay is not where one would be put.

### The connector

- **The connector is configured by flags, and by nothing else.** `cmd/connector/main.go` declares every flag and its default. The connector chart sets them from its release and values (#1253).
- **No secret value is a flag.** The registration token is read from the file `--registration-token-file` names, and only while the cluster is not registered. The key is generated in the connector and kept in the Secret `--identity-secret` names, and never in a file (ADR 0093). The serving key of the bot token server is kept in the Secret `--bot-token-certificate-secret` names, and in no file (ADR 0124).

| Flag | What it names | Default |
|---|---|---|
| `--garam-url` | The cluster-connection base URL garam serves | none |
| `--garam-root-file` | The PEM file holding the root garam's certificate chains to (T-2) | none |
| `--registration-token-file` | The file holding the registration token given once at install | none |
| `--release-namespace` | The namespace the release is installed in, where the identity Secret is | none |
| `--release-name` | The release's name. A watched namespace is acted in only while its claim names `<release-namespace>/<release-name>` (CLAIM-2) | none |
| `--watch-namespaces` | The namespaces the connector watches, comma-separated. It caches, reads and writes them alone | none |
| `--report-only` | Apply and delete nothing, and still report (DECL-15) | `false` |
| `--identity-secret` | The Secret in the release namespace holding the cluster's key and record. It must exist: the chart creates it empty, and the connector never creates it | `garam-connector-identity` |
| `--rotation-period` | How long the cluster's key signs before the connector rotates it. 0 or less is refused at start (ADR 0094) | `720h` |
| `--bot-token-address` | The address the bot token server listens on, for the bots' processes of the watched namespaces (ADR 0097) | `:8443` |
| `--bot-token-service` | The Service in the release namespace the bots' processes reach that server by. The serving certificate names `<service>.<release-namespace>.svc` and `<service>.<release-namespace>.svc.cluster.local` | `garam-connector` |
| `--bot-token-audience` | The audience a Bot's projected ServiceAccount token names for that server | `garam-connector` |
| `--garam-audience` | garam's issuer identifier (`GARAM_IDENTITY_ISSUER`, `https://<host>/api`), the audience of the delegated token a bot's process presents to garam's mailbox (bot ADR 0108). Required where garam is on; the chart's `connector.garamAudience`. The task tools' calls go to this address too (ADR 0128), and `connector.garamAPIEgressCIDR` opens it where it is apart from garam's. The workload proof, `connector.workloadIdentity`, is then required as well, since every bot's token is exchanged under it | none |
| `--tool-relay-address` | The address the connector serves the task tools on, for the tool proxy to relay to (ADR 0128). The chart sets `:8445` where garam and the tool proxy are on. Unset, it serves none | none |
| `--workload-proof` | how the connector proves its workload at the delegation exchange and what it registers as the cluster's workload identity (cluster-connection WID-1): `kubernetes`, a projected ServiceAccount token whose `iss` and `sub` are the identity's issuer and subject and whose keys are the API server's `/openid/v1/jwks`, or `spiffe`. The connector registers the identity and sends it again (WID-2) at each start and whenever it reads it to differ, logging a refusal and retrying | `kubernetes` |
| `--workload-proof-file` | the file holding that proof | `/var/run/secrets/garam/workload-identity/token` |
| `--workload-jwks-file` | the SPIFFE trust domain's JWK Set, registered as the identity's keys. Required with `--workload-proof=spiffe` | none |
| `--trust-configmap` | The ConfigMap in the release namespace the serving certificates are published to, under `ca.crt`. It must exist: the chart creates it empty, and the connector never creates it | `garam-connector-trust` |
| `--bot-token-certificate-secret` | The Secret in the release namespace the serving certificate and its key are kept in, under `tls.crt` and `tls.key`, so a restart serves the certificate it had (ADR 0124). It must exist: the chart creates it empty, and the connector never creates it. Empty, a restart makes a new certificate | none; the chart sets `garam-connector-bot-token` |
| `--key-pins-secrets` | The Secrets in the release namespace the keys that credentials and workload instances are pinned to are kept in, comma-separated and divided by Bot, so a restart takes the credentials issued before it (ADR 0131). Each must exist: the chart creates it empty, and the connector never creates it. Without it the connector does not start | none; the chart sets `garam-connector-key-pins-0` to `-15` |

### The tool proxy

- **The tool proxy is configured by flags, and by nothing else.** `cmd/tool-proxy/main.go` declares every flag and its default. The connector chart sets them from its release and `toolProxy` values ([ADR 0101](adr/0101-run-the-tool-proxy-in-the-chart-for-the-pod-workspaces-and-give-it-each-bots-tools-in-one-secret-the-manager-writes.md)).
- **No secret value is a flag.** Each tool's credential is read from its Bot's tool Secret in `--credentials-namespace` for each call, and the signing key is generated by the proxy and kept in the Secret `--signing-key-secret` names.

| Flag | What it names | Default |
|---|---|---|
| `--listen-address` | The address of the tool surface | `:8443` |
| `--issue-address` | The address of the issue surface, which must differ from `--listen-address` (T-2) | `:8444` |
| `--namespace` | The proxy's namespace, which holds its signing key's and serving Secrets and its trust ConfigMap | none |
| `--credentials-namespace` | The namespace of the Bots' tool Secrets, apart from `--namespace` | none |
| `--service` | The Service in `--namespace` the workspaces and the connector reach the proxy by, which the serving certificate names | `garam-tool-proxy` |
| `--serving-secret` | The Secret every replica's serving certificate and key are shared in | `garam-tool-proxy-serving` |
| `--trust-configmap` | The ConfigMap the serving certificates are published to | `garam-tool-proxy-trust` |
| `--signing-key-secret` | The Secret the proxy writes its signing key to once | `garam-tool-proxy-signing-key` |
| `--issuer` | The one ServiceAccount, `<namespace>/<name>`, whose projected token obtains tool tokens: the connector's | none |
| `--own-ranges` | The cluster's Service and Pod CIDRs, comma-separated, which the proxy connects to no address of (SEC-4) | none |
| `--relay-url` | The connector's relay port, to which the proxy passes the `hub` entry on (ADR 0128). Unset, it relays nothing | none |
| `--relay-trust-configmap` | `<namespace>/<name>` of the ConfigMap holding the roots the relay is verified against, under `ca.crt`. Set with `--relay-url` alone | none |
| `--allowed-ranges` | CIDRs, comma-separated, the proxy connects to despite SEC-4 | none |
| `--bot-burst`, `--bot-every` | Each bot's limit on the tool surface | `120`, `500ms` |
| `--issuer-burst`, `--issuer-every` | The issuer's limit on the issue surface | `600`, `100ms` |
| `--kube-qps`, `--kube-burst` | The proxy's budget of requests to the API server, a second and at once | `50`, `100` |

## Rationale

Which of the two owners a flag has is [ADR 0013](adr/0013-the-base-carries-what-every-deployment-shares.md)'s test, settled on issue #105 after the deployed configuration was measured against this repository: seven of the operator's eight project flags existed in no repository, and the Deployment's field managers were three imperative `kubectl` verbs on top of one apply.

Where the overlay itself lives is [ADR 0017](adr/0017-an-unreconciled-environments-values-live-in-an-overlay-here.md), which supersedes ADR 0013 and carries that test forward unchanged. ADR 0013 sent an environment's overlay to the repository reconciling that environment and refused one here; issue #119 found that the repository it named does not reconcile this operator, which leaves an environment nothing reconciles with no home for its values at all. ADR 0017 gives that environment one here and takes it away again when a reconciler appears. It also settles the reference form for an image this project does not build, which [ADR 0014](adr/0014-the-image-repository-is-immutable-and-a-deployment-references-a-digest.md) and `delivery.md` decide only for the image it does.

That the manager holds no garam identity, and takes no garam, control service or agent flag, is [ADR 0102](adr/0102-remove-the-agent-kind-the-control-service-and-the-managers-garam-identity.md). It removes the issued key [ADR 0072](adr/0072-authenticate-the-manager-and-the-control-service-to-garam-with-their-own-private-keys.md) gave the manager and the control service, which was the one standing exception to [ADR 0093](adr/0093-connect-every-cluster-aurora-included-by-a-registration-token-and-keys-it-generates-and-renews.md)'s rule that a cluster reaches garam from a registration token, and the agent images [ADR 0009](adr/0009-construct-a-claimed-agent-from-the-operators-own-configuration.md) and [ADR 0023](adr/0023-run-an-agents-workspace-as-a-second-container-this-operator-names.md) made operator configuration.

That the gaon operator, its guest image and the gaon chart are gone is [ADR 0096](adr/0096-remove-the-gaon-operator-its-guest-image-and-its-chart.md), which supersedes [ADR 0085](adr/0085-ship-a-helm-chart-of-gaon-kinds-for-the-control-service-and-the-gaon-operator.md) and settles what [ADR 0086](adr/0086-restore-the-kubernetes-operator-and-keep-the-gaon-operator-unreleased.md) left open.

## Open questions

- **What names the operator image is outside this repository, and nothing here keeps it current.** The base leaves `controller:latest` for a consumer to replace, and the overlay replacing it for `admin@garam-dev` is `garamsh/gitops`'s. An operator image published here reaches that cluster when that overlay is written and not before, with nothing in this repository able to notice that it has not been — the gap `delivery.md` records for the manual publish path, one repository further away.
