# ADR 0114: Ship the operator as a product an organization installs on its own cluster, and watch no release namespace

> Status: accepted; supersedes ADR-0079
> Date: 2026-12-17

Decided for garamsh/garam#2963, which also settles the question of garamsh/garam#2288.

## Context

- **The owner's decision of 2026-12-16**, recorded in garamsh/garam#2963 and in discussion 10 §1, on connecting an organization's cluster: an organization installs garam's operator on its own cluster. The operator pulls the bot declarations from garam and makes the workspaces itself. garam holds no right in that cluster. Terminal, files, preview and wake alone travel the live tunnel the cluster's connector opens outward (garamsh/garam#2998).
- **[ADR 0079](0079-run-only-on-our-own-system-and-keep-the-seams-that-allow-a-bring-your-own-operator.md) decision 1 still read "this project runs only on our own system".** [ADR 0087](0087-connect-a-users-cluster-through-a-connector-it-installs-that-dials-garam-over-https-long-poll.md) lifted it for the connector chart, and [ADR 0102](0102-remove-the-agent-kind-the-control-service-and-the-managers-garam-identity.md) removed the seams of decisions 2 to 5. The chart has since gained the manager, the model gateway and the tool proxy, so what users install is the whole operator, and the remainder of decision 1 described nothing.
- **The repository boundary moved the same day.** garamsh/garam#3013 keeps `bot/`, the operator included, in the public `garam` repository, as what runs on users' computers and users' clusters, and moves what runs on garam's own servers to `garam-server`. It supersedes the boundary of root ADR 0125 and ADR 0218 in `garam-server`'s first record. This record depends only on the operator staying in `garam`.
- **garamsh/garam#2288.** With `watchNamespaces` empty, the chart watched the release namespace. The manager's rights in a watched namespace, StatefulSets among them, let it run a Pod under the connector's ServiceAccount there, and so take the connector's credential. The chart refused that configuration only where the model gateway or the tool proxy was on.
- **`connector.md` kept an open question:** where users pull the chart and the images from. Today's repositories are in a private registry of ours (`delivery.md`). Discussion 10 §1-1 places the organization's releases and its registry at `garam.sh`, the registry at `registry.garam.sh`.

## Decision

1. **The operator is a product an organization installs on its own cluster.** The chart `deploy/charts/garam-connector/` and the four programs it runs are that product. Nothing in this module or its chart is built for one cluster of ours: garam's own cluster, aurora, connects as any organization's does ([ADR 0093](0093-connect-every-cluster-aurora-included-by-a-registration-token-and-keys-it-generates-and-renews.md)).

2. **The organization's cluster administrator installs and runs it, and the organization holds its security.** The administrator installs, upgrades and removes the chart, and chooses its namespaces, its network plugin, its egress, its provider key and its tools' credentials. The organization holds the right to operate the cluster and the responsibility for what runs in it. garam answers for the declarations it serves and for the requests it sends down the live tunnel, and for nothing it would need a right in the cluster to do.

3. **The cluster connects to garam first, and garam never reaches in.**
   - The order is: the organization creates the cluster in garam and receives a one-time registration token; the administrator installs the chart; the connector registers by dialing garam ([ADR 0087](0087-connect-a-users-cluster-through-a-connector-it-installs-that-dials-garam-over-https-long-poll.md), [ADR 0088](0088-register-a-connector-with-a-one-time-token-and-a-key-it-generates-in-the-cluster.md)); it pulls the declarations, and the connector and the manager make each Bot and its workspace inside the cluster.
   - garam stores no kubeconfig and no token of the cluster, and the cluster opens no inbound port ([ADR 0091](0091-hold-only-namespaced-rights-in-a-users-cluster-open-no-inbound-port-and-keep-secrets-in-it.md)).
   - Making, changing and deleting a workspace go by declaration alone. The live tunnel carries the fixed requests garamsh/garam#2998 names and no Kubernetes API call.

4. **No value of one cluster is a default.** An address (garam's URL and machine origin, the API server's range, a proxy), an image reference, a namespace or a policy of a particular cluster is a chart value the administrator sets, never a default in the chart or a flag's default in code. A default is one every cluster can take, or there is none and the chart refuses to render without the value. Image references in particular have no default: each must carry the digest of a release, which only that release can give.

5. **The watched namespaces are required, and the release namespace is never one of them.** This is #2288's first option.
   - The chart refuses an empty `watchNamespaces` and one that holds the release namespace, whatever else is on. The manager refuses `--watch-namespaces` holding `--release-namespace`, and the connector likewise, so a deployment not made from the chart is held the same.
   - The model gateway's and the tool proxy's own refusals of a watched release namespace ([ADR 0100](0100-run-the-model-gateway-in-the-chart-for-the-pod-workspaces-and-obtain-each-bots-model-token-from-its-places-gateway.md), [ADR 0101](0101-run-the-tool-proxy-in-the-chart-for-the-pod-workspaces-and-give-it-each-bots-tools-in-one-secret-the-manager-writes.md)) become this one.
   - The manager run from `config/` with `--watch-namespaces` unset, which caches every namespace, is the contributor's development deployment and not the product; the release namespace it then sees holds no claim, so it builds nothing there.

6. **The supported Kubernetes versions are the minor the module's `k8s.io/api` is built for and the two before it**, today 1.35, 1.36 and 1.37. `Chart.yaml`'s `kubeVersion` holds the floor, so Helm refuses an older cluster, and the pull request that moves `k8s.io/api` to a new minor moves the floor with it; `test/chart` fails where the two drift apart. The cluster also needs PodSecurity admission, and, for the Pod workspaces and the chart's NetworkPolicies to hold, a network plugin that enforces NetworkPolicy egress.

7. **An upgrade applies the CRDs, then upgrades the release; a removal is the release, then the cluster in garam.**
   - Helm installs a chart's `crds/` on the first install alone and never upgrades them, so the administrator applies them with server-side apply before `helm upgrade`. The upgrade keeps the values and gives the new release's image references. The identity Secret keeps the cluster's key across it, since the chart never writes its data.
   - `helm uninstall` removes the identity Secret, and with it the cluster's key, so the administrator then deletes the cluster in garam, which revokes its keys, and a later install registers with a new token. The CRDs, and the namespaces and Secrets the chart marks to keep, stay until the administrator deletes them.
   - The operator's `README.md` states each step, in the order an administrator takes them on an empty cluster.

8. **Organizations pull the images and the chart from `registry.garam.sh`.** That is the registry the organization's distribution names (discussion 10 §1-1). Until it serves them, the chart installs from a checkout of `garamsh/garam` at the operator's release tag, with the release's image references; garamsh/garam#3040 publishes both there and gives the chart its pull access.

## Consequences

- An install with the chart's defaults renders nothing until the administrator names the bots' namespaces, and a namespace for the release apart from them. The installed releases this repository's tests and e2e make already did.
- What `garam` owes grows by one: its cluster page gives, with each registration token, the values the chart takes from garam (`connector.md` §What garam owes, garamsh/garam#2996).
- A `k8s.io/api` bump is now also a change to the supported versions, and its pull request says so.
- The operator's documents no longer describe our deployment as the product's: `configuration.md` and `delivery.md` keep our own environment's facts as facts of one installer.

## Rejected alternatives

- **Keep ADR 0079 and widen ADR 0087's exception program by program.** The exception already covered everything users install; a record whose remaining decision describes nothing misleads its next reader.
- **Keep the release namespace watchable and fence the connector's ServiceAccount with an admission rule** (#2288's second option). It needs a ValidatingAdmissionPolicy or a webhook, a cluster-scoped object the chart renders none of (ADR 0091), and it fences one ServiceAccount while every other object of the release namespace stays in the manager's reach.
- **Accept the exposure and document it** (#2288's third option). The administrator who leaves the value empty is the one who would not read the warning.
- **Have the chart create the watched namespaces.** `helm uninstall` would then delete the bots' namespaces and everything else the organization keeps in them.
- **Default the image references to `registry.garam.sh` with the chart's `appVersion` as the tag.** A tag is a label; ADR 0091 decision 6 requires a digest, which only a release can supply.
