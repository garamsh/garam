# ADR 0107: A cluster's connector obtains a bot's token by garam's delegation exchange under the bot's GRN, proving its workload by a projected ServiceAccount token or an SVID

> Status: accepted; supersedes ADR 0042 and ADR 0054 in part
> Date: 2026-12-21

Drafted for the connector broker of the bot identity standard (garam ADR 0367), in the same pull request. It supersedes ADR 0042 and ADR 0054 for a cluster's bot token that a gateway asks for: where the token is obtained, under whom, and what it is bound to. What of those two stays is stated in decision 7. Decided and built here: the connector's half. The runtime's half (no token file in a workspace) is the next bundle's.

## Context

- garam ADR 0367 has a device obtain a bot's token by the RFC 8693 exchange of garam-server ADR 0362. On a cluster the device is the connector's instance: it sends its own access token as the subject and a bot assertion as the actor, which it signs with the instance key, naming the bot's GRN and carrying the gateway's public key as `cnf.jwk`. The token that answers is bound to that key, as a DPoP token.
- ADR 0042 has a bot's process obtain its token from the connector by interface 6, holding a key it makes and binding the token to it, and ADR 0054 has the process exchange that token for each service's audience and write it into the workspace. The token is the bot's by its declaration's id, and the process holds it.
- Interface 4's connection token call (CTOK-1 to CTOK-6) already lets the connector, as the token broker of sluice's egress gateway, ask garam for an app connection's token, so that a workspace never holds it. It answered a Bearer token and named the Bot by the organization-given declaration id.
- garam-server's exchange authenticates the cluster's workload beside the instance: a projected ServiceAccount token of the cluster's OIDC issuer, or a SPIFFE JWT-SVID, whose issuer, subject and keys the cluster's registration records (interface 4, WID-1 to WID-5, release 0.17.0).
- sluice's `tokenapi` v0.1.0-dev.5 lets the gateway send the key a token is to be bound to (`proof_jwk`), and answers the token's type and a `user_agent_comment` (`bot <bot GRN>; owner <owner GRN>`).

## Decision

1. **The principal of a cluster's bot is its GRN.** A change that applies carries `grn`, the GRN garam drew for the Bot (interface 4, DECL-19, release 0.18.0). The connector keeps the declaration's id as an alias for the old calls and names the Bot by `grn` everywhere else: in the principal a Sandbox carries, in the broker's exchange, and as the subject of interface 6. A garam that sends no `grn` is read by the GRN built from the id, as before.
2. **The broker answers a connection in one of two ways, by what the connector is configured to exchange itself.**
   - A connection named in `--token-broker-services` is a service of garam's own (the chart's `connector.tokenBroker.services`): the connector makes the delegation exchange for the audience and scope the entry names. Its token is bound to `proof_jwk`, so a request without one is refused `INVALID_ARGUMENT`, and the answer is `token_type` `DPoP`, with the entry's hosts and header.
   - Every other connection is an app connection, asked of garam by the connection token call, which carries `proofJwk` and answers `tokenType` and `userAgentComment` (CTOK-7 and CTOK-8, release 0.18.0).
3. **The connector proves its workload by one of two methods, each tested by itself.** The default is a projected ServiceAccount token of the connector, its audience the token URL garam named at registration. A SPIFFE JWT-SVID is turned on by `--workload-proof=spiffe`. Both are read from a file the cluster keeps fresh, at each exchange, so a token the cluster replaces is the one the next exchange presents. The connector holds no SPIFFE library, and the file is written by the cluster's SPIFFE helper or CSI driver. The proof is presented under its `client_assertion_type` (`urn:garam:params:oauth:client-assertion-type:kubernetes-service-account` or `urn:ietf:params:oauth:client-assertion-type:jwt-spiffe`), and it carries no secret of the connector's: a failure to read it names the file, never the token.
4. **The connector pins no bot to a key.** A new `proof_jwk` for the same bot is accepted at any time, as garam ADR 0367 says. A gateway that restarts with a new key asks again and is answered a token bound to it.
5. **The comment names the bot and its owner, and is sent only where it checks.** `userAgentComment` is `bot <bot GRN>; owner <owner GRN>`, the owner being the `sub` of the token garam issued. Where either GRN holds a character outside visible ASCII, a parenthesis or a backslash, no comment is sent at all (CTOK-8).
6. **The connector stores no token and logs none.** A refusal garam decided on the exchange (a 4xx other than a rejected instance token or a throttle) is `PERMISSION_DENIED`, and every other failure is `UNAVAILABLE`, with none of garam's message, as CTOK-6 answers the connection token call. A 401 on the exchange drops the instance's token and asks once more.
7. **What of ADR 0042 and ADR 0054 stays.** Interface 6, the key a bot's process makes and the token file ADR 0054 writes keep working as they do, because garam answers the old exchange until it is retired and the workspace still reads that file. They change in this decision only in the subject: the bot is named by its GRN. The next bundle replaces them for a workspace behind a gateway, and retires the parts it replaces.

## Consequences

- Interface 4 is released as 0.18.0: `proofJwk` on the connection token request, `tokenType` and `userAgentComment` on its answer, and `grn` on a change, with their conformance cases (`server/connection-tokens/binds-token-to-proof-key`, `server/connection-tokens/refuses-malformed-proof-key`, `server/declarations/carries-resource-grn`) and the reference server's behaviour. The tag `specs/cluster-connection/v0.18.0` is applied to the merge commit, since a tag cannot be in a pull request.
- The connector pins sluice's `tokenapi` v0.1.0-dev.5. `internal/machinetoken` gains the delegation exchange and the two workload proofs, `internal/tokenbroker` the service path, and the chart a `workloadIdentity` block that mounts the projected token or the SPIFFE volume.
- The cluster's record must hold the issuer, subject and keys of the workload method in use (WID-1 to WID-5). Without them garam refuses the exchange, and the gateway is answered `PERMISSION_DENIED`.
- A cluster that turns on the SPIFFE method depends on its helper keeping the file fresh. An expired SVID fails the exchange as any refusal, and is read again at the next.

## Signs the decision was wrong

- A cluster has neither a projected token whose audience can be the token URL nor a SPIFFE helper, so that it can prove its workload by neither method.
- Operators write `--token-broker-services` entries by hand in numbers that show the list is garam's to send, as the connection token call's answer already carries the hosts and header.
- A gateway has to ask for a token bound to a key the connector must refuse, such as a key of another curve, which would mean `proof_jwk` is not the right place for it.

## Options considered

- **Asking garam for every connection by the connection token call, bound or not.** Rejected: garam's own services take the delegation exchange of garam ADR 0367, which authenticates the workload beside the instance, and a connection token call does not carry that proof.
- **The broker holding a SPIFFE library and fetching the SVID itself.** Rejected: it adds a dependency and a socket the connector reaches for one token, where the cluster's helper already keeps the file, and the projected token is read the same way.
- **Pinning each bot to the key it first sent.** Rejected: a gateway pod restarts with a new key, and the pin would turn each restart into an operator's task. garam ADR 0367 leaves the binding to each token.
- **Changing the runtime in the same pull request.** Rejected: the token file in a workspace is the next bundle's, and holding both would make a pull request that cannot be reviewed against either.
