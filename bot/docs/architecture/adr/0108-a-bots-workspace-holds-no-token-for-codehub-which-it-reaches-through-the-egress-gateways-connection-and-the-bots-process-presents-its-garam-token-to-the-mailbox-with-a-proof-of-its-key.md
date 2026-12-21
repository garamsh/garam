# ADR 0108: A bot's workspace holds no token for codehub, which it reaches through the egress gateway's connection, and the bot's process presents its garam token to the mailbox with a proof of its key

> Status: accepted; supersedes ADR 0054 in part
> Date: 2026-12-22

Drafted for the runtime bundle of the bot identity standard (garam ADR 0367), after ADR 0107 moved the connector's broker to garam's delegation exchange. It removes the one token a workspace still held that was a garam-issued token of a bot: the service token ADR 0054 wrote into a file. What of ADR 0054 stays is stated in decision 5.

## Context

- The standard keeps every token and key of a bot out of its workspace: a workspace's files hold the adapter's token, the model's placeholder and the place's own tool tokens, and a token garam issued for the bot is held where the gateway or the process holds it.
- ADR 0054 was the exception. The bot's process exchanged its controller token for codehub's audience, unbound to a key, and wrote it into the file `ch` reads, every 40 minutes. A token read out of the workspace was a bearer token codehub accepted from anywhere for an hour (ADR 0054, Consequences).
- ADR 0107 gave the cluster's connector, as the token broker of sluice's egress gateway, the exchange for a bot under its GRN, bound to a key the gateway sends. A request of the workspace to a host the gateway holds a connection for can therefore carry a placeholder the gateway replaces, as the model's request does (interface 2's MODEL-1).
- The bot's process calls garam's mailbox itself, outside the workspace. garam's own routes take a delegated token beside a proof of its key and read the owner, session and bot switches on each request (garam-server ADR 0374); the token carries the action `iam:message.send` for the mailbox.

## Decision

1. **A service is reached through the egress gateway's connection of its name.** A Bot that names `codehub` in `permissions.services` has its workspace's `ch` send `{{connection:codehub}}` where it sends a token, and the gateway replaces it with the token its broker obtains for the bot. The bot's process obtains, exchanges, writes and renews no token for a service, and holds no controller token endpoint for one: `Exchange`, `ExchangeAt`, the service tokens' status and the 40-minute rewrite of ADR 0054 decisions 2 and 3 are removed.
2. **The placeholder is the adapter's own file, never the caller's.** The adapter gives `ch` `CH_TOKEN_FILE` naming a file in its session's folder that holds the placeholder (`ServicePlaceholder`). The file is `{{connection:<name>}}`, the stand-in the desktop binds in the bot's workspace for a connection whose allow list grants the bot (garam ADR 0346); it holds no token and no dummy value, and the egress gateway replaces each exact occurrence of it in a request header's value with the connection's token, which the gateway's token broker asked garam for, so `ch` reads the file and sends its content where it would send a token and the workspace never holds the token. The caller writes nothing under the token directory for a service, and interface 2's CRED-1 lists no service token. Interface 2 is released as 0.12.0: a service has no `tokenFile`. A caller names a service only to an adapter of 0.12.0 or later.
3. **`audience` is the place's.** The declaration's `permissions.services[].audience` stays, since the place's token broker reads what it exchanges for from the declaration's service entry or its own configuration (ADR 0107 decision 2). The process does not read it.
4. **The process presents a delegated token its key proves to the mailbox alone, and the connector exchanges it by delegation.** The token interface 6 answers is garam's delegated JWT for the bot (`sub` the owner, `act.sub` the bot's GRN, `aud` garam's issuer identifier, scope `iam:message.send`, `cnf.jkt` the process's key), living 600 seconds at most. The connector verifies the process's proof itself, as RFC 9449 asks of a server and with a nonce of its own, and makes the delegation exchange of ADR 0107 and garam-server ADR 0362 with the proof's key as the assertion's `cnf.jwk`, so garam sees the key and never the proof. It answers the token only where `expires_in` is 600 or less, the type is DPoP, `cnf.jkt` is the key's thumbprint and `act.sub` is the bot, the checks of `machinetoken.Delegation`. The process sends the token to garam's mailbox and chat routes under `DPoP`, with a proof for each request that names the method, the URL and the token's hash, and to no other host. Interface 6 is released as 0.6.0: the `htu` and nonce are the connector's, a proof's `jti` is taken by the connector, and the token lives 600 seconds. The runtime's client signs the `htu` and nonce it is answered and renews at two thirds of the life, so it needs no change. The connector asks for the audience `--garam-audience` names.
5. **What of ADR 0054 stays.** The bot's own identity at codehub, codehub's per-call AuthZEN decision, the adapter's presenting `ch` with `CH_SERVER` (decision 5), the image carrying `ch` (decision 6) and the egress to codehub and its object store (decision 7).

## Consequences

- A workspace holds nothing that reaches codehub on its own: a file read out of it names a connection and works only through the gateway of the workspace it was made for.
- A bot without a gateway has no codehub. Where the place gives no connection of the service's name, `ch` fails at the gateway with the connection's refusal, and no Bot status field names a missing token any more: `workspace.services` is removed from the status file.
- The process's token is renewed every 400 seconds, not every 40 minutes, and each renewal is up to three calls the connector limits per bot (5 at once, one more every 30 seconds), which leaves room for them. A cluster whose garam does not accept the delegated token on its mailbox route (garam-server#155) gets 401 from the mailbox.
- The connector needs the workload proof wherever garam is on, not only where it serves the token broker: the chart's `connector.workloadIdentity.audience` and `connector.garamAudience` are required with `connector.garamURL`.
- ADR 0042's decision that garam's bot token is exchanged unchanged from the process's proof is superseded in part: the proof's key travels as `cnf`, and the process's proof is verified by the connector.

## Signs the decision was wrong

- `ch` sends the placeholder somewhere the gateway does not hold a connection, such as codehub's object store, and the request fails because the store takes no placeholder.
- A harness needs the token itself in its environment, which a placeholder file cannot give it.
- A place runs a codehub service with no egress gateway, which would need the process's exchange back.

## Options considered

- **Keeping the exchange and writing the file as ADR 0054 did.** Rejected: it is the one bearer token of a bot left in a workspace.
- **Giving the service a placeholder through the caller's token directory.** Rejected: the directory is the place's own and CRED-1 names only tokens in it; a placeholder the adapter writes in its own folder needs no new caller write.
- **Leaving `tokenFile` optional in release 0.12.0.** Rejected: a caller that still wrote a token would pass the conformance suite, which is what CRED-1 forbids.
