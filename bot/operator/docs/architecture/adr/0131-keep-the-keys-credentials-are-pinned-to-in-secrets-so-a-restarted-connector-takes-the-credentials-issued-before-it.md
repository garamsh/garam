# ADR 0131: Keep the keys credentials are pinned to in Secrets, so a restarted connector takes the credentials issued before it

> Status: accepted; supersedes ADR-0097's "No spent set is persisted" and ADR-0099 decision 2's pins held in memory alone; amends ADR-0091 decision 2
> Date: 2026-12-23

Decided for garamsh/garam#3389.

## Context

- The connector pins what authenticates a bot's process to the process's key: at interface 6 the credential that obtained a token (CRED-3), at interface 7 the workload instance (PIN-1). Both sets of pins were in memory. A restart lost them, so the connector refused every credential issued before it started (ADR 0097, ADR 0099).
- A credential is a projected ServiceAccount token of 10 minutes, the shortest Kubernetes issues, and the kubelet replaces it about 8 minutes in. A bot cannot ask for another. So a restart left bots without an answer until then: on aurora the connector restarted at 06:09:58 KST on 2026-12-23 and two bots answered again at 06:17:47 and 06:18:22 (garam#3389).
- ADR 0097 refused a kept set because it is a second state to hold consistent, and named what would reopen it: a bot seen waiting after a restart. ADR 0099 named the same. Both happened.
- A person's message to a bot in that time has no answer, and every upgrade of the connector repeats it.

## Decision

1. **The pins are kept in 16 Secrets of the release namespace**, `garam-connector-key-pins-0` to `-15` (`--key-pins-secrets`), each with one entry for each interface. A Bot's pins are in the Secret its namespace and name hash to. The connector refuses to start without the flag. The Secrets are the authority, and memory at most repeats what they hold.
2. **An entry says since when it is complete.** `since` is written once, by the first connector that finds the entry empty, as it starts, and is 30 seconds past that moment. The API server stamps a credential's issue by its own clock, which may be ahead of the connector's by as much as the skew a credential's times are read with, so a credential issued before the start is before `since` too. Each entry has its own. An entry also names which part of how many it is, and one kept under another division counts as empty, since the pins of its Bots may be in another. A credential issued before `since` is refused with 401 `invalid_credential`, as one issued before the start was. For a later credential, no pin in the entry means that no key was served with it, so the first key may be.
3. **A pin is written before what it allows is answered.** Interface 6 writes it after garam's exchange and before the token is answered, so a credential is still pinned by a 200 alone. Interface 7 writes it when an instance's first key verifies, before the call runs.
4. **What cannot be read or written is refused.** Where a Secret is missing, unreadable, holds what the connector does not understand, or cannot be written, the call is answered 503 `temporarily_unavailable` and a token already exchanged is dropped. The connector never goes on from memory alone. Interface 7 goes on serving an instance whose pin it has already written or read.
5. **Every write is on the version that was read.** A write another process preceded is made again from a new read, and the rule is applied to what that read holds, 8 tries at most before decision 4 applies. So of two keys, one is pinned, whichever connectors they reached. Within one process the changes of one Secret that wait are made together, in one read and one write, so bots that call at once do not conflict with each other. One replica and `Recreate` stay (ADR 0097 decision 6); a second connector that overlaps the first, through a lost node or by hand, no longer opens a second set of pins.
6. **What is kept is no secret.** Interface 6 keeps, for each credential, the SHA-256 of its verified claims, the RFC 7638 thumbprint of the key, the runtime container's ID, start and restart count, and until when it matters. The digest is of the claims and not of the text that carried them, so a credential is one credential however it is written. Interface 7 keeps the Bot, its Pod by name and UID, the container and the thumbprint. No credential, proof, token or private key is written.
7. **A pin is replaced by a later container's key alone.** A restarted bot container makes a new key, and pins it in place of the old one, also where it restarted while the connector was down. It is a later container where its ID is another and its restart count is higher, or the count is the same and it started later. The count comes first because a node's clock may be set back, and a lower count is never a later container's. Another ID alone does not say so, as a late read names an earlier container. A container that is not running or has no known ID replaces nothing. The Pod is read from the API server and not from a cache, as before; interface 7 reads its 10-second binding again before it refuses a key.
8. **Pins that no longer matter are removed.** Interface 6 removes, with each write, the pins of credentials that expired more than a minute ago. Interface 7 removes the pin of a Pod that is gone, those written by an earlier connector among them: the API server, asked for that one Pod after its pin was seen, holds none of its UID. A read that failed, or one made before, removes nothing. A Pod of a namespace the connector no longer watches is not read, and its pin stays: the connector may hold no right there, and the namespace may be watched again.
9. **A proof signed before the connector started, or within 5 seconds after, is refused at interface 7** where a connector before it may have served the credential: the pins began before the start, and the credential was issued no later than 30 seconds after it. The connector before it may have taken that proof, and what it took is not kept (PROOF-1). The 30 seconds are for the API server's clock, and no connector takes a credential from one further ahead. The 5 are for the bot's clock. The bot signs a new proof for each request. Interface 6 needs no such rule: its nonce does not outlive the process. What the rule does not reach:
   - a proof signed by a clock more than 5 seconds ahead of the connector's, for as long as its `iat` stays in PROOF-1's window of 60 seconds;
   - a connector that starts again within 30 seconds of the very first start, where the API server's clock is ahead: the pins had not begun yet by decision 2;
   - two connectors that overlap: each remembers the `jti` it took itself, and they share the pins alone. One replica and `Recreate` keep them apart.

   In each the proof is still bound to its method, URL and credential, and to the key pinned.
10. **The connector's Role gets `get` and `update` on those Secrets, by name**, and nothing else. The chart creates each empty and never writes its data, as it does the serving certificate's (ADR 0124). ADR 0091 decision 2 is amended for them.
11. **Only the connector changes.** A bot already retries within 60 seconds with the credential it holds (interface 6's REN-2, interface 7's AUTH-2), so no bot image is needed.

## Consequences

- **A bot's credential from before a restart serves its key again** at its next try. A wait between tries is at most 60 seconds, and after an outage of D seconds about D. A bot whose token lasts past the restart sees nothing. The bot's mailbox poll waits by the same rule apart, so after an outage longer than half a minute the two can add up to more than a minute. Shortening that takes a new bot image, and is not done here.
- **The proof rule costs a bot up to 7 seconds.** A bot answered 401 tries again after 1, 2 and 4 seconds (interface 7's AUTH-2), so its first call to be taken is at most 7 seconds after its first to be refused. A dial of the adapter that is refused in the first 5 seconds waits its own back-off once more, which after a long outage is up to 60 seconds (DIAL-2). A bot whose clock is behind waits as much longer as it is behind.
- **A Pod that started while the connector was down** obtains its first token with the credential it has. It waited too, though no key had been pinned for it.
- **The first start of this release** finds the Secrets empty, so it refuses the credentials issued before it, as every restart did, and those of its first 30 seconds. That one upgrade still costs up to 8 minutes. The next restart does not.
- **A rollback to a release without the Secret** pins in memory, and what it pins is not in the Secrets. Helm deletes them in that rollback, because the earlier chart has none, so the next upgrade starts from empty ones with a new `since`. An operator who applies the chart by a tool that does not prune deletes the Secrets before upgrading again. The earlier connector does not start under the later chart's arguments.
- **Deleting a Secret's data** is a safe reset: credentials issued before the next read are refused. The Secrets have the shape of the serving certificate's, with no `data` in the manifest, so neither a Helm upgrade nor an Argo CD sync takes the data off; a tool that replaces the object resets it.
- **A bot's container that is not seen as a later one** is refused until its Pod is made again: its restart count fell, as where the node lost its container state, or stayed while the node's clock was set back. `bot/operator/README.md` §Upgrading says how to recover. At interface 6 the kubelet's next credential ends it too.
- **Who can write the Secrets** can remove a pin. That is whoever writes Secrets in the release namespace, who can already read the cluster's identity key and the serving key there.
- **Size and writes at 1,000 Bots.** A Bot has at most two live credentials in the kubelet's course and one Pod, about 0.9 KB in all, so a Secret holds about 63 Bots in 55 KB, far under its 1 MiB. Each Bot pins one new credential about every 8 minutes, 2.1 writes a second in all, which is about 115 KB a second written to etcd. One Secret would hold 0.9 MB and write 1.9 MB a second. A renewal under the same credential writes nothing.
- **Requests.** Interface 6 gets a client of its own of 100 requests a second, bursting to 200, since client-go's default of 5 would make the bots of a large cluster wait for each other after a restart. Reads that wait are answered by one read, as the writes are.
- **Another number of Secrets** begins every entry again, so it costs what the first start does.

## Signs the decision was wrong

- `the key pins cannot be kept` in the log while the API server answers.
- A Secret restored from a backup: its `since` is older than pins it no longer has. That matters only for credentials still alive then, an hour at most after they were issued. Its data is to be emptied after such a restore.
- A bot that answers later than a minute after a restart shorter than half a minute.

## Rejected

- **The bot obtains a new credential at once.** It keeps no state, but the bot's ServiceAccount, which holds no rights, would need the right to issue its own tokens. Whatever runs in the Pod could then make unpinned credentials, which is what the pin is there to prevent. It also needs a new bot image.
- **A shorter credential.** Kubernetes issues none under 10 minutes.
- **The connector restarts the bots' Pods**, whose new Pods get new credentials. It takes a right on workloads, and ends the work the bots are doing.
- **The connector signs a receipt of the pin that the bot presents after a restart.** It keeps no list, but needs a new bot image and a change of both interfaces, and a Pod with no receipt yet would wait as before.
- **Accept any earlier credential for one key after a restart.** The first key to come is not known to be the one pinned before.
- **One Secret.** At 1,000 Bots it nears the 1 MiB an object may hold, and each write rewrites it whole.
- **An annotation on the Bot or its Pod.** The connector would need to write those, and any writer of the watched namespace could remove a pin.
- **One object for each Bot.** RBAC cannot narrow `create` by name, so the connector would hold it on every Secret or ConfigMap of the namespace.
- **A ConfigMap.** What is kept is not secret, but writing it must be as narrow as writing the identity key, and namespaces commonly give ConfigMaps to more people.
- **Two connectors at a time, so none is ever missing.** The pins would now allow it, but the cluster connection and the workspace passes have one writer (ADR 0097 decision 6). It is a separate decision.
