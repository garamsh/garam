# ADR 0372: The desktop's token broker exchanges a bot assertion signed by the session's key for the services it is given and binds them to every bot of the PC, the personal ones included

> Status: accepted
> Date: 2026-12-22

Drafted for the desktop broker of the bot identity standard (D1), which
[ADR-0367](./0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)
decided and left unbuilt. The route is `api/openapi.yaml`
`/oauth/token` with an `actor_token` (garam-server ADR-0372); the
connector's side of the same rules is bot ADR 0107. This record
carries what ADR-0367 left open on a PC.

## Context

- **ADR-0367 decides that the desktop's core obtains a bot's token by
  exchange** and that the gateway holds it, bound to a key the gateway
  makes for each token. It names no setting for what is exchanged, no
  record of a personal bot, and no order between the exchange and the
  routes of garam that still take a registered bot's credential.
- **A personal bot has no record in garam but the one the desktop
  declares**, `grn:root/iam/bot/<id>` with an id garam draws
  (`declarePersonalBot`). The PC holds the bot by its name.
- **garam's mailbox, Cowork and connection-token routes take the
  exchanged token only after garam-server's S7**; until then they take
  `garam_rbt_`.

## Decision

1. **The broker exchanges what it is given.** A setting,
   `GARAM_TOKEN_SERVICES`, names services by connection name: an
   audience, one to 32 scope names, hosts and the header the token goes
   in, as the connector's `--token-broker-services` does. For a request
   for a service, the broker signs a bot assertion (ES256, type
   `bot-assertion+jwt`, `sub` the bot's GRN, `aud` the token endpoint,
   60 seconds, a `jti`, `cnf.jwk` the gateway's `proof_jwk`) with the
   session's device key, and exchanges it with the session's access
   token. It answers the token with `token_type` `DPoP` and
   `user_agent_comment` `bot <bot GRN>; owner <owner GRN>`.
2. **The broker refuses an answer that is not what it asked for:** a
   token that lives over 600 seconds, one that is not DPoP, one whose
   `cnf.jkt` is not the thumbprint of the `proof_jwk` it sent, one
   whose `act.sub` is not the bot's GRN, one with no `sub`, one whose
   `exp` is not after the request began or whose `scope` is not the
   scope asked, and one that is not visible ASCII. The token lives
   from the request's start, or to its own `exp` if that is earlier. The gateway is answered `UNAVAILABLE`;
   a refusal garam decided is `PERMISSION_DENIED`, a malformed exchange
   `INTERNAL`.
3. **A service is bound to every bot of the PC**, registered or
   personal, in the gateway's table: the Sandbox's uid is the
   registration's id, or a personal bot's GRN. A request for a key the
   broker has not seen is exchanged anew, so a gateway that starts
   again is taken at once. A connection of an organization whose name
   is a service's is answered by the service.
4. **A personal bot is the PC's bot no registration made**, held by
   the name it has here: the desktop lists garam's personal bots and
   declares the one a local bot has none of. garam's record is the only
   one, and the PC keeps none. Each bind declares first, a bot that
   fails leaving the others declared, then reads, within the time of one
   request to garam, and keeps what it read for the token requests that
   follow: a request reads no list, and a read declares nothing. A GRN
   that two local bots hold is bound to neither and logged, and a
   request names a personal bot only by its own Sandbox name and GRN
   together. The gateway's token cache is keyed by the Sandbox as well,
   so bots that share a secret's name never share a token.
5. **A connection that is not a service is asked of garam as before**,
   with the registered bot's credential, and a personal bot has none.
   That credential, and the mailbox, board and Cowork calls that
   present it, move to the exchanged token when garam's routes take
   it, and the credential goes when garam stops issuing it.

## Consequences

- A PC with no setting exchanges nothing and binds no personal bot; it
  behaves as ADR-0346 did.
- A person's first bind with a setting declares each local personal
  bot in garam, which is a record in the person's name.
- The session must be bound to a key (ADR-0370 of garam-server); one
  that is not is signed out at the first exchange.

## Signs the decision was wrong

- Services differ by bot, so one setting for the PC cannot serve.
- Two local bots share a name and garam's list cannot tell them apart.
- A bind's declaring is too slow to wait for, and a bot is unbound for
  the time it takes.

## Options considered

- **Keep a personal bot's GRN in the desktop's database.** A second
  record that can disagree with garam's, for a bot garam can list.
- **Exchange for every connection, not only services.** garam's
  connection-token route does not take the exchanged token yet.
