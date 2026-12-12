# ADR 0247: The default cluster runs on plan settings, keeps the home IP and the hosts clean, and holds an organization's AI key sealed for its gateway

> Status: accepted
> Date: 2026-12-12

Drafted for #2502, #2595 and #2715. The coordinator did not reserve a
number; 0247 was the next free one on `dev` and in no open pull
request.

Append-only: once merged, the body below is not rewritten. It
supersedes [ADR-0246](./0246-every-organization-has-a-default-cluster-instance-of-a-platform-app-of-its-own-that-one-connector-run-by-garam-serves.md)
in part, as its decisions say.

## Context

- **What the owner decided after ADR-0246.** In the decision comments
  of 2026-12-12 on #2502, #2595 and #2715 the owner opened the default
  cluster on the home cluster (aurora) to every organization, put
  home-IP protection and node separation in the first release, set
  plans and limits as settings, and changed how an organization's AI
  key is kept. Machine sizes and the cluster cap were then set from
  the capacity of the mvmd hosts: three Proxmox VMs of 4 vCPU and 5 to
  7 GB each, about 12 vCPU and 18 GB together.
- **What ADR-0246 says that this changes.** Decision 8 says garam
  holds no key of the organization's. Decision 5 sets the quota at "the
  organization's cap of concurrent bots" without saying where the cap
  comes from, and says nothing of a cap on the cluster. Decision 6
  denies destinations and says nothing of a machine's rate, its ports
  or its record. It says nothing of where the mvmd hosts run.
- **What mvmd and aurora settled.** The gateway's interface is
  `garamsh/mvmd#1026`, the per-machine egress limits are
  `garamsh/mvmd#1027`, and the site's backstop is `garamsh/aurora#1104`.

## Decision

1. **Plans and limits are settings, and no number is in code.** A plan
   gives an organization a cap of concurrent bots, a month's run time,
   a machine size and a disk for each bot, and a limit of the whole
   cluster applies beside them. The first defaults are:

   | | Free | Pro | Team |
   |---|---|---|---|
   | concurrent bots | 1 | 3 | 10 |
   | run time a month, the organization's total | 20 hours | 100 hours | 400 hours |
   | machine | 1 vCPU, 2 GB | 1 vCPU, 2 GB | up to 2 vCPU, 4 GB |
   | disk for each bot | 10 GB | 20 GB | 20 GB |

   The cap of the whole cluster is 6 machines at once, 2 for each host,
   which leaves each host its own share, and memory is not
   overcommitted. All of these rise with the hosts. A bot that would
   pass the cluster's cap waits in a queue and the page shows that it
   waits. A bot that reaches its organization's limit is stopped and
   shown as "한도 도달", since the first release has no billing.
   Until billing exists the operator gives an organization Pro or Team,
   and `garam bot-usage limit` widens to a plan. The price column of
   the comparison is shown as "준비 중". Time counts as ADR-0237 says,
   and a machine idle for 10 minutes is put to sleep and not counted
   while it sleeps. This replaces the cap's unstated source in ADR-0246
   decision 5: its `ResourceQuota` holds the organization's plan cap,
   and its storage cap is still that cap times the machine disk.
2. **Each machine's egress is limited to keep the home IP clean.** A
   bot's traffic leaves through the home public IP, so mvmd's
   `mvm-hostd` holds, for each machine (`garamsh/mvmd#1027`): TCP ports
   25, 465 and 587 out are dropped and counted, with no setting to open
   them; egress is 20 Mbit/s by default and shaped, not stopped;
   outbound connections at once are 256 by default; each finished
   outbound connection is one structured line in the host's journal
   (machine, caller, destination, start, duration, bytes each way),
   with no payload and not collected across the cluster. A host flag
   and the Machine spec change the two numbers. A machine that keeps
   passing the connection cap or tries the mail ports too often in a
   window is stopped by its host, and mvmd's orchestrator records
   `machine.stopped` with reason `egress-limit`. garam reads that event,
   records the reason and tells the organization's administrators
   (#2727). The site's backstop is `garamsh/aurora#1104`: the Proxmox
   VM firewall blocks the mail ports out of the hosts and caps each
   host's total bandwidth. This adds to ADR-0246 decision 6, whose
   denied ranges stand.
3. **The mvmd hosts run none of our services.** The three hosts are
   Proxmox VMs, not Kubernetes nodes, and carry no OpenBao, database or
   other garam service, since a user's bot and the gateway run on them.
   The first release separates them by firewall.
4. **An organization's AI key is sealed by garam for its cluster's
   gateway, and garam can never open it.** This replaces ADR-0246
   decision 8's "garam holds none". The organization enters the key in
   garam's secrets screen, with the cluster it is for and the
   addresses it may be sent to (`api.anthropic.com`, for one). garam
   seals it at once with the public key of that cluster's gateway and
   stores the sealed value, the allowed addresses and the organization,
   never the key. After sealing, garam holds nothing that opens it. A
   screen shows it never again; it is replaced or deleted. The first
   release takes API keys only; whether a subscription login may run on
   our servers waits for the provider's terms.
   - **The gateway's key.** The default cluster's gateway private key
     is in OpenBao; a user cluster's is inside that cluster only. garam
     reads the public keys from the Machine API,
     `GET /machines/v1alpha1/gateway-keys`, as `[{id, publicKey,
     algorithm}]` over the mTLS caller connection and the orchestrator's
     CA already in use. `id` is the SHA-256 of the public key. garam
     is configured with the key id it trusts for each cluster and
     refuses another. To rotate, the operator adds a key, both are
     listed, garam seals again to the new one, and the old one goes.
   - **The format.** HPKE base mode (RFC 9180) with DHKEM(X25519,
     HKDF-SHA256), HKDF-SHA256 and ChaCha20-Poly1305, by Go's
     `crypto/hpke`. The sealed value is the base64 of the encapsulated
     key joined to the ciphertext. The info and AAD bind a fixed label,
     the caller's name, the secret's name and the sorted allowed
     addresses; their exact bytes are in mvmd's ADR for #1026 and are
     not restated here.
   - **The hand-over.** garam sends it through mvmd's caller-owned
     secrets API (`garamsh/mvmd#933`, its ADR 0081) as `sealed`, `keyId`
     and `allowedHosts`, and a machine binds it by name. A plaintext
     value is refused 422. A new sealed value put in place reaches a
     running machine on the next cycle with no restart.
   - **The use.** Only the gateway opens it, when a machine's request
     goes to an allowed address, and it puts the key into that request.
     The machine holds a dummy value. `mvm-egress` records each use
     (machine, secret name, host, time, never the value) and the
     orchestrator shows it as a machine event. Without a gateway the
     machine stays pending with its reason; garam may then put the key
     in an environment variable, marked "unprotected".
   - **Where the risk stays.** A compromised garam server can read a key
     while it is entered and before it is sealed, and a compromised
     gateway host exposes that cluster's keys, which is why decision 3
     keeps our services off the hosts. The owner accepts both for the
     first release. The browser does not encrypt the key itself, since
     the code that would do it is code the server sends.
   - **The organization's part.** Changing a key applies to running bots
     at once. The use record says which bot used it and when. The screen
     tells the organization to make a key for garam alone and to set the
     provider's spending limit. An organization may instead point at a
     secret inside its own cluster, which exists already.

This supersedes ADR-0246 decision 8, and decision 5 and decision 6 in
part as decisions 1 and 2 say. ADR-0246's other decisions stand.

## Consequences

- garam holds a sealed key for each organization that entered one, and
  no way to open it; a leak of garam's database leaks no key.
- garam trusts a gateway key by id for each cluster, so a rotation is
  a configured change and not a discovery.
- The default cluster refuses by plan and by the cluster's cap, and the
  limits change by setting; raising a number is no release.
- With the cap at 6 machines, a seventh bot waits, and a Team's
  concurrency of 10 is never reached until the hosts grow.
- A machine that abuses the home IP is stopped by its host before garam
  knows, and garam learns it from the event; a late reader costs
  a late notice only.
- A bot on the default cluster has no engine key until #2715 builds
  decision 4 and `garamsh/mvmd#1026` has merged.

## Signs the decision was wrong

- Memory on a host runs short with fewer than 6 machines, so the sizes
  of decision 1 were too large for the hosts.
- The home IP is listed by a mail or abuse service though the mail
  ports are dropped, so decision 2's limits were too loose.
- An organization's key reaches a machine of another organization or
  an address it was not allowed, so the binding of decision 4 failed.
- Organizations ask to enter a key that garam can read to test it, so
  the sealed form cost more than it protects.
