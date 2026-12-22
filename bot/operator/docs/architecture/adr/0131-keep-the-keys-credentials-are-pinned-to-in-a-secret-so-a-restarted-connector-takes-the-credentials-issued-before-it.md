# ADR 0131: Keep the keys credentials are pinned to in a Secret, so a restarted connector takes the credentials issued before it

> Status: accepted; supersedes ADR-0097's "No spent set is persisted" and ADR-0099 decision 2's pins held in memory alone; amends ADR-0091 decision 2
> Date: 2026-12-23

Decided for garamsh/garam#3389.

## Context

- The connector pins what authenticates a bot's process to the process's key: at interface 6 the credential that obtained a token (CRED-3), at interface 7 the workload instance (PIN-1). Both sets of pins were in memory. A restart lost them, so the connector refused every credential issued before it started (ADR 0097, ADR 0099).
- A credential is a projected ServiceAccount token of 10 minutes, the shortest Kubernetes issues, and the kubelet replaces it about 8 minutes in. A bot cannot ask for another. So a restart left bots without an answer until then: on aurora the connector restarted at 06:09:58 KST on 2026-12-23 and two bots answered again at 06:17:47 and 06:18:22 (garam#3389).
- ADR 0097 refused a kept set because it is a second state to hold consistent, and named what would reopen it: a bot seen waiting after a restart. ADR 0099 named the same. Both happened.
- A person's message to a bot in that time has no answer, and every upgrade of the connector repeats it.

## Decision

1. **The pins are kept in one Secret of the release namespace**, `garam-connector-key-pins` (`--key-pins-secret`), one entry for each interface. The connector refuses to start without the flag. The Secret is the authority, and memory at most repeats what it holds.
2. **An entry says since when it is complete.** `since` is written once, by the first connector that finds the entry empty, and is that moment. A credential issued before `since` is refused with 401 `invalid_credential`, as one issued before the start was. For a later credential, no pin in the entry means that no key was served with it, so the first key may be.
3. **A pin is written before what it allows is answered.** Interface 6 writes it after garam's exchange and before the token is answered, so a credential is still pinned by a 200 alone. Interface 7 writes it when an instance's first key verifies, before the call runs.
4. **What cannot be read or written is refused.** Where the Secret is missing, unreadable, holds what the connector does not understand, or cannot be written, the call is answered 503 `temporarily_unavailable` and a token already exchanged is dropped. The connector never goes on from memory alone. Interface 7 goes on serving an instance whose pin it has already written or read.
5. **Every write is on the version that was read.** A write another process preceded is made again from a new read, and the rule is applied to what that read holds. So of two keys, one is pinned, whichever connectors they reached. One replica and `Recreate` stay (ADR 0097 decision 6); a second connector that overlaps the first, through a lost node or by hand, no longer opens a second set of pins.
6. **What is kept is no secret.** Interface 6 keeps, for each credential, the SHA-256 of its verified claims, the RFC 7638 thumbprint of the key, the runtime container's ID, and until when it matters. The digest is of the claims and not of the text that carried them, so a credential is one credential however it is written. Interface 7 keeps the instance (namespace, Pod name and UID, container ID) and the thumbprint. No credential, proof, token or private key is written.
7. **A restarted bot container keeps its rule.** It has a new container ID and a new key, and pins that key in place of the old one, also where it restarted while the connector was down. A container that is not running or has no known ID drops no pin.
8. **Pins that no longer matter are removed.** Interface 6 removes, with each write, the pins of credentials that expired more than a minute ago. Interface 7 removes the pins of instances whose Pod or container is gone, in the pass that already reads them every 2 seconds, those written by an earlier connector among them.
9. **The connector's Role gets `get` and `update` on that Secret, by name**, and nothing else. The chart creates it empty and never writes its data, as it does the serving certificate's (ADR 0124). ADR 0091 decision 2 is amended for it.
10. **Only the connector changes.** A bot already retries within 60 seconds with the credential it holds (interface 6's REN-2, interface 7's AUTH-2), so no bot image is needed.

## Consequences

- **A bot's credential from before a restart serves its key again** at its next try. Each retry waits at most 60 seconds, and after an outage of D seconds about D. A bot whose token lasts past the restart sees nothing.
- **A Pod that started while the connector was down** obtains its first token with the credential it has. It waited too, though no key had been pinned for it.
- **The first start of this release** finds the Secret empty, so it refuses the credentials issued before it, as every restart did. That one upgrade still costs up to 8 minutes. The next restart does not.
- **A rollback to a release without the Secret** pins in memory, and what it pins is not in the Secret. Helm deletes the Secret in that rollback, because the earlier chart has none, so the next upgrade starts from an empty one with a new `since`. An operator who applies the chart by a tool that does not prune deletes the Secret before upgrading again. The earlier connector does not start under the later chart's arguments.
- **Deleting the Secret's data** is a safe reset: credentials issued before the next read are refused.
- **Who can write the Secret** can remove a pin. That is whoever writes Secrets in the release namespace, who can already read the cluster's identity key and the serving key there.
- **Requests.** A token costs interface 6 up to three reads and one write of one small object, and a renewal under the same credential no write. Interface 7 writes once for each instance. Interface 6 gets a client of its own with interface 7's budget (50 requests a second, bursting to 100), since client-go's default of 5 would make the bots of a large cluster wait for each other after a restart.
- **Size.** A Bot has at most two live credentials in the kubelet's course and one instance, under 1 KiB in all, so the Secret's 1 MiB holds about 1,000 Bots. Past it a write fails, and is refused by decision 4.

## Signs the decision was wrong

- A cluster near 1,000 Bots, or `the key pins cannot be kept` in the log while the API server answers.
- A Secret restored from a backup: its `since` is older than pins it no longer has. Its data is to be emptied after such a restore.
- A bot that answers later than a minute after a restart shorter than half a minute.

## Rejected

- **The bot obtains a new credential at once.** It keeps no state, but the bot's ServiceAccount, which holds no rights, would need the right to issue its own tokens. Whatever runs in the Pod could then make unpinned credentials, which is what the pin is there to prevent. It also needs a new bot image.
- **A shorter credential.** Kubernetes issues none under 10 minutes.
- **The connector restarts the bots' Pods**, whose new Pods get new credentials. It takes a right on workloads, and ends the work the bots are doing.
- **The connector signs a receipt of the pin that the bot presents after a restart.** It keeps no list, but needs a new bot image and a change of both interfaces, and a Pod with no receipt yet would wait as before.
- **Accept any earlier credential for one key after a restart.** The first key to come is not known to be the one pinned before.
- **An annotation on the Bot or its Pod.** The connector would need to write those, and any writer of the watched namespace could remove a pin.
- **One object for each Bot.** RBAC cannot narrow `create` by name, so the connector would hold it on every Secret or ConfigMap of the namespace.
- **A ConfigMap.** What is kept is not secret, but writing it must be as narrow as writing the identity key, and namespaces commonly give ConfigMaps to more people.
- **Two connectors at a time, so none is ever missing.** The pins would now allow it, but the cluster connection and the workspace passes have one writer (ADR 0097 decision 6). It is a separate decision.
