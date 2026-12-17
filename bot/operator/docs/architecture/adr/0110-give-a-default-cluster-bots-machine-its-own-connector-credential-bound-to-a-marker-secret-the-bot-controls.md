# ADR 0110: Give a default-cluster Bot's Machine its own connector credential, bound to a marker Secret the Bot controls

> Status: superseded by garam-bot ADR 0095, which removed the manager's Machines (garam#2992); it amended ADR-0100 decision 8 and ADR-0091 decision 4 while they ran
> Date: 2026-12-15

Append-only: once merged, the body below is not rewritten. A fact later found wrong is corrected in an appended note, not edited out; a revised decision is a new ADR that supersedes this one.

## Context

- In machine-hosting mode (garam ADR-0283) each Bot runs as one mvmd Machine, and no Pod is built for it (garam ADR-0246 decision 4). The runtime in the Machine is given its Bot file and inbox alone, so a garam-owned Bot there obtains no token and reaches no mailbox (garam#2868).
- ADR 0097 gives a Bot's process its token from the connector on its projected ServiceAccount token, bound to its Pod. A Machine has no Pod, and the kubelet projects nothing into it.
- The owner chose, on garam#2868 (2026-12-15), option (a): the manager makes a short token of the Bot's ServiceAccount bound to an object the Bot owns, and puts it in the Machine; the engine stays in the Machine.
- ADR-0100 decision 8 grants `serviceaccounts/token` to no Role of the chart, and ADR-0091 decision 4 renders no LoadBalancer. Both stand for the release namespace and the gateways'; a Machine outside the cluster needs the one and the other.

## Decision

1. **The binding object is the marker Secret `<bot>-machine`.** It is empty, of type `Opaque`, in the Bot's namespace, and its controller is the Bot (`bot.garam.sh/v1alpha1`, kind `Bot`). The manager makes it for each garam-owned Bot it places in a Machine, and refuses to bind a token to one another writer made. Its deletion follows the Bot's by owner reference.
2. **A Machine's credential is a 600 s token of the Bot's ServiceAccount, bound to the marker.** The manager asks for it by TokenRequest, with the connector's audience `--bot-token-audience` and `boundObjectRef` the marker, reads the ServiceAccount, the marker and the trust bundle live past its cache, and asks again when 80 % of the life has passed (480 s) or the marker's UID changed. The token is never logged or written to a status.
3. **The host writes it off the data volume each pass.** `machinehost.Host` writes `/run/garam-bot/credentials/credential` and the connector's trust bundle `/run/garam-bot/credentials/connector-trust.pem` with `WriteFile` before each start and on each pass, and gives the runtime `--connector-url`, `--connector-trust-file` and `--credential-file`. Nothing is written under `/workspace`.
4. **One rule binds a credential to its place, in `bot/pkg/placebinding`.** A token's `kubernetes.io` claim names a Pod, as before, or a Secret named `<serviceaccount>-machine`, never both, in the Bot's namespace and of the Bot's ServiceAccount. The marker must be live, not deleting, and controlled by the Bot of its name.
   - The bot token server (interface 6) takes either. A marker is read from the API server, not a cache, and its Bot is the one the connector applied, by UID.
   - The workspace server (interface 7) takes either, with the marker's UID as the instance. The manager gives a Machine no interface 7 credential, so no Pod workspace is made for it; a Machine's own workspace is garam#2868's follow-up.
   - The model gateway's and the tool proxy's issuers refuse a marker. They verify the connector's own credential, which a Pod always holds.
5. **The manager's token right is the watched namespaces' alone (amends ADR-0100 decision 8).** Where `manager.machines.connector.url` is set, the manager's Role in each watched namespace grants `create` on `serviceaccounts/token` and `get` and `create` on Secrets, and the connector's grants `get` on Secrets. The chart refuses the setting where the release namespace is watched, so no Role grants `serviceaccounts/token` in the release namespace or the gateways'. `config/rbac/machine_connector_role.yaml` holds these rights without a kubebuilder marker, as `tool_role.yaml` does.
6. **One LoadBalancer opens the bot token port to the Machines' hosts (amends ADR-0091 decision 4).** With the URL set the chart renders the Service `garam-connector-machines`, of type LoadBalancer, admitting `manager.machines.connector.hostCIDRs` alone, and the connector's NetworkPolicy admits those ranges on the bot token port. The connector's certificate names `manager.machines.connector.name` beside the Service's names (`--bot-token-machine-name`). No address has a default; the URL, the name, the ranges and the Machines' egress to the address are the cluster's values.
7. **The runtime's availability is read back where the provider reads a file bounded.** On each pass the host reads `/run/garam-bot/status.json` with READ-1, and a running Bot's `Available` follows a fresh heartbeat's state and reason. Where the provider cannot, `Available` is left as the placement sets it.

## Consequences

- A garam-owned Bot in a Machine obtains its token as one in a Pod does, with its own 600 s credential.
- The default cluster's organization mode (garam ADR-0313) renders no watched namespace and no chart connector, so it gains none of this until garam's default connector serves interface 6 and the manager is given these rights in each organization namespace. garam#2868 records the choice.
- A connector reads Secrets in the watched namespaces where the Machines are given it. The marker holds nothing, and the connector already reads every Pod there.
- The connector's bot token port is reachable from outside the cluster, from the hosts' ranges alone, behind TLS and a ServiceAccount token.

## Signs the decision was wrong

- A marker another writer made is taken as a Bot's, or a token bound to one Bot's marker obtains another Bot's token.
- The Machines need the connector where the release namespace is watched.
- The hosts' ranges cannot be narrowed, so the LoadBalancer admits more than the Machines.

## Rejected alternatives

- **Run the engine in a cluster Pod beside the Machine.** Rejected by garam ADR-0246 decision 4.
- **Bind the token to the Bot object itself.** TokenRequest binds to a Pod, a Secret or a Node alone.
- **A token without a bound object.** Rejected: it outlives the Bot, and nothing ties it to the place it was given to.
- **Grant `serviceaccounts/token` cluster-wide for the organization mode.** Rejected: it reaches the release namespace and the gateways', which ADR-0100 decision 8 protects.

## Note, 2026-12-17

- Decision 4's rule is gone (garam#3030). `bot/pkg/placebinding` takes a token bound to a Pod of its ServiceAccount alone, and the bot token server (interface 6), the workspace server (interface 7) and the model gateway's and tool proxy's issuers refuse one bound to a Secret. No marker is read.
