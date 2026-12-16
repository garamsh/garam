# ADR 0086: A PC's daemon runs its mvmd provider as the caller certificate the desktop hub hands it in memory, and binds each Bot's secrets from the same link

> Status: accepted; its mvmd provider and the Machine it runs superseded by [ADR 0095](./0095-an-organizations-cluster-reaches-mvmd-through-one-agent-sandbox-provider-and-the-machine-resource-and-its-paths-go.md), whose removal of the Machine paths is still to land
> Date: 2026-12-13

Decided for garamsh/garam#2485, the daemon's part, on the decision on that issue (Theo, 2026-12-13, option (a)), and with garamsh/garam#2813.

## Context

- A PC runs mvmd as a single host the desktop app set up with `mvmctl setup single-host` (garam ADR-0263). Setup issues one caller certificate, the owner's, in `/var/lib/mvmctl/callers/garam/` (0700); the desktop hub renews it and puts the owner's HTTP secrets in mvmd's egress gateway as that caller.
- A Machine's `secretBindings` name only its own caller's secrets (mvmd MA-53), so the Bots' Machines must be made as the caller the hub puts the secrets as. The daemon runs as the system account `garam-bot`, which cannot read the caller's files.
- The decision on garam#2485 (option (a)): the hub hands the daemon the certificate and key over interface 12 at its start and after every renewal; the daemon keeps them in memory alone, never on a disk, in a log or in an environment; before it has one, or after it expires, the provider is not ready and no Machine is made or acquired; only the hub renews and registers.
- A single host's mvm-proxy serves every service to the Machine's caller alone, on `127.0.0.1:7643` (mvmd ADR 0108), so the daemon dials a Bot's port with the same certificate (garam#2813).
- ADR 0085 gave interface 3 the binding, and left setting it to this part.

## Decision

1. **The naru provider takes an externally managed certificate.** `naruworkspace.Config.External` has the provider read no token file, keep nothing in a store and renew nothing; `SetCredential` hands it a pair, which it checks (the key is the certificate's, the certificate has not expired) and keeps in memory. Its `Dial` presents the caller's certificate wherever the proxy asks for one, which a single host's does and a cluster's does not for a service that is not caller-only.
2. **Interface 12 release 0.18.0 carries the link** (LINK-1 to LINK-5): `PUT /daemon/v1alpha1/providers/mvmd/link`, the place owner's alone (`link_forbidden` otherwise), with the Machine API's URL and authority, the proxy's address and authority, the pair, and each Bot's bindings. The hub passes the authorities too, since they are in the same directory the daemon cannot read. Every address is the host's loopback, so no link sends the pair off the host.
3. **The daemon links the provider from two flags and waits.** `--mvmd-workspace-image` and `--mvmd-root-disk-bytes` link the provider `mvmd` at a PC (`internal/daemon` `MvmdLink`), not ready until a link and again once the certificate expires, which PLACE-1 reports with a message saying which. An acquire meanwhile is 503 `temporarily_unavailable`, and no call reaches a Machine API.
4. **The bindings travel with the link.** A link is whole: the pair and every Bot's bindings, so a provider that serves always holds the bindings its client last decided, and a restart that drops both drops them together. The client hands a new link when a binding changes. A Bot's workspace is made with its bindings, their hosts added to the gateway's; one made before they changed keeps those it was made with and its data, since a Machine's bindings are fixed (garamsh/mvmd#884): the client takes a grant back at once by deleting the secret from the gateway.

## Consequences

- While the desktop app is not running, a PC's daemon runs no Bot on mvmd. Nothing wakes a desktop Bot without the hub (the decision's reason 1), so nothing is lost.
- A compromise of the daemon's account reaches the owner's caller only while the hub has handed it over, and never from a file (the decision's reason 2).
- A grant added after a Bot's workspace was made reaches the Bot when its workspace is next made: a workspace kept keeps its data and the bindings it had.
- The reference daemon links no mvmd provider and answers the route 404; LINK-1 to LINK-5 are held by the daemon's own tests over mvmd's `machineapifake`.

## Rejected

- **The daemon's account reads the caller's files through an ACL** (option (b)): the key opens on the disk to a second account, and a rewrite by mvmctl may drop the ACL.
- **Setup runs as the daemon's account, and the hub puts secrets through the daemon** (option (c)): every secret value would pass through the daemon.
- **Bindings as a route of their own beside the link.** A daemon restarted between the two would make a Machine with the pair and no bindings, which it cannot change after.

## Signs the decision was wrong

Bots on mvmd need to run while the desktop app is closed; or a grant must reach a running Bot's workspace without its being made again, before the Machine API can update a spec.
