# ADR 0124: Keep the connector's serving certificate and key in a Secret, so a restart serves the certificate it had

> Status: accepted; supersedes ADR-0097's "A restart makes a new one" and its serving key held in the process alone; amends ADR-0091 decision 2
> Date: 2026-12-21

Decided for garamsh/garam#3192, on the lead's decision there, from what aurora showed at the dev.18 rollout.

## Context

- The connector serves interface 6 on a certificate it signs itself, and publishes it to the trust ConfigMap before serving it (ADR 0097). The key was in the process alone, so a restart made a new key and certificate, published it alone and served it at once.
- Every Pod that mounts the bundle published before the restart then refuses the connector until the manager has copied the new bundle and the kubelet has replaced the mount. On aurora (2026-12-20) the connector restarted at 14:53:59Z with a certificate valid from 14:53:01Z, and the log showed `TLS handshake error … remote error: tls: bad certificate` every 4 seconds from each bot Pod of `bots` until 14:54:14Z, when the manager had replaced the Pods.
- A gateway that reads `--token-broker-ca-file` once, at start, trusts the new certificate only after it restarts (ADR 0122), so for it a restart is a refusal that does not end by itself.
- A replacement of the certificate at two thirds of its validity is already gentle: the next is published beside the current one and served 10 minutes later. Only the restart skips that.
- The connector already holds one key at rest in a Secret, the cluster's identity key, which only it may read and write (ADR 0088, ADR 0091 decision 2).

## Decision

1. **The connector keeps the certificate it serves and its key in a Secret of the release namespace**, `garam-connector-bot-token`, under `tls.crt` and `tls.key` (`--bot-token-certificate-secret`). The chart creates it empty and never writes its data, so an upgrade keeps them. The connector may only `get` and `update` it, by name, as it does the identity Secret, and creates none.
2. **A start serves the kept certificate again** while it names every name the connector is configured to serve and its renewal is not yet due (two thirds of the validity have not passed). It publishes that certificate to the trust ConfigMap as it does a new one, and serves it. A Secret that holds none, one that cannot be read, a certificate that is due or names another service, or a key that is not the certificate's, is a reason to make a new certificate, which the connector keeps; it never stops the connector.
3. **A replacement is kept once it is served**, not once it is published. A restart in the 10 minutes between serves the current certificate, which every bot's process trusts, and not one a process may not yet have been told of. A certificate that was not kept is served all the same, and a restart then makes a new one, as before.
4. **ADR 0097's replacement is otherwise unchanged:** the next certificate is published beside the current one, then served after the propagation delay, and the one after drops the old.
5. **ADR 0091 decision 2 is amended** for this one Secret. The connector's Role gets `get` and `update` on it by name, beside the identity Secret.

## Consequences

- A restart of the connector, a node drain or an upgrade of its image refuses no bot's process and no gateway, as long as the kept certificate is not due. The log's `bad certificate` after a rollout ends.
- The serving key is at rest in the cluster, in a Secret in the release namespace, where the identity key already is. Whoever reads Secrets there can make the bots' processes trust a server of their own, and could already read the identity key. A bot token is still not at rest anywhere (ADR 0097).
- Where the Secret is lost, deleted or emptied, the connector makes a new certificate as before.
- `internal/bottoken` checks a restart serves and publishes the kept certificate, that a due, foreign or unreadable one is replaced, that a failed write does not stop the server, and that a replacement is kept once served; `internal/bottoken/kube` checks the Secret against envtest's API server; `test/chart` checks the Secret, its argument and that the right on it is by name.

## Signs the decision was wrong

- A reader of Secrets in the release namespace who is not trusted with the identity key.
- A kept certificate that survives its Secret's restore from an old backup, so the connector serves one no bundle names.

## Rejected

- **Publish the new certificate beside the old one and wait the propagation delay before serving, on a restart too.** The old key is gone with the process, so the connector would serve nothing for 10 minutes, and a gateway that reads its bundle once would still refuse the new certificate.
- **A certificate from cert-manager.** The operator installs and requires nothing else in the cluster (ADR 0122).
- **The key in a file on a volume.** A volume the Pod loses on reschedule keeps nothing across the restarts that matter, and one that survives it needs a claim the chart does not make.
