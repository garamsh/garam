# Machine Identity

Who is calling on the listener a machine identity authenticates on
(ADR-0100), what a bot presents to the browser-facing listener
(ADR-0123), how a first-party service acts in an organization
(ADR-0129), and the evidence of how each caller authenticated
(ADR-0109), as the units here meet it.

Three specifications are authoritative for the wire, and this document
states only what a client here relies on of them:

- `api/machine.yaml` for the machine listener: the token exchange and
  introspection (tag `identity`), a bot's tokens and its execution
  fence (tags `bot` and `execution`), and the security schemes every
  operation names;
- `bot/api/cluster-connection/v1alpha1/openapi.yaml`, interface 4, for
  a connected cluster's registration, exchange and rotation;
- `api/openapi.yaml`, tags `issuer` and `org`, for the issuer's
  endpoints and an organization's credential events.

How garam-server resolves, records and serves these is garam-server's
`machine-identity.md`.

## Current decisions

- **Every machine caller authenticates by a token it presents, and the
  listener asks for no client certificate**
  ([ADR-0118](./adr/0118-every-legacy-path-goes-now-with-nothing-migrated-and-the-certificate-path-goes-with-them.md)).
  garam signs no certificate for a machine caller
  ([ADR-0121](./adr/0121-garam-drops-the-retired-certificate-authorities-and-the-deletion-preview-stops-naming-one.md)).
  A bot's generation has no legacy cohort: every bot's protected call
  waits for an activation (ADR-0118).
- **What is gone.** An operator's shared-secret credential, its
  exchange and its enrollment token
  ([ADR-0117](./adr/0117-garam-keeps-no-legacy-path-no-live-deployment-uses.md));
  the supervisor's shared-secret exchange and its `garam_st_` tokens,
  with every supervisor
  ([ADR-0337](./adr/0337-garam-keeps-no-standalone-hosts-supervisor-and-its-approvals-and-routes-go-with-no-alias.md)).
  `machine-token.v1` names `mintBotAccessToken` alone. What below
  still describes a supervisor describes what that record removed.
- **A connected cluster signs with a private key it holds**, as an
  operator and a first-party service principal do
  ([ADR-0184](./adr/0184-a-connected-cluster-is-a-machine-identity-that-registers-once-with-a-one-time-token-and-a-key-it-generates.md)).
  It registers once by spending a one-time token with a key it
  generated, which supersedes ADR-0117 in part for a cluster only,
  because that key never leaves the cluster. After that it exchanges
  `private_key_jwt` assertions under `machine-token.v2`, as an
  operator does, and rotates its key only under its current key's
  signature. Every cluster garam reaches connects this way, and garam
  issues no PEM for a cluster
  ([ADR-0185](./adr/0185-every-cluster-garam-reaches-aurora-included-connects-by-the-connector-and-its-one-time-token.md)).
  [clusters.md](./clusters.md) holds the current decisions; the
  bot-token mint a cluster's token also reaches is the bot domain's
  ([bots.md](./bots.md)).
- **One app system replaces the per-kind callers**
  ([ADR-0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md),
  [apps.md](./apps.md)). A connected cluster is an instance of the
  `garam-bot-connector` app's installation in its organization. An
  installation exchanges an assertion signed by its app's key for the
  issuer's JWT of an audience its app lists ([apps.md](./apps.md)
  §Current decisions). codehub is a platform app installed in every
  organization, `grn:<org>/iam/installation/<slug>`, and its
  deployment key is its app key. An app an organization registers
  authenticates by the same two paths.
- **A bot, an operator and an instance are the same kind of caller.**
  An operator is admitted while its organization still holds the
  record (ADR-0070), an instance while its record and key are live,
  and a bot by its assignment and its token's lineage. What the token
  asserts is the GRN it was issued to and nothing beside it: no user,
  no session, no membership. A revocation or a deleted record refuses
  the next request on a connection already open (§Tokens).
- **Three kinds of route read the identity again for their
  decision:**
  - the controller proof ([operators.md](./operators.md) §Controller
    proof) reads the caller's token dates and record again, and proves
    the controller token it forwards under `operation-authority.v2`;
  - the execution lifecycle routes read the caller the same way, and
    prove the bot access token it forwards under `execution-fence.v2`:
    that it names the bot and was minted to be shown to the caller.
    Whether it is valid now and in the current lineage is the
    execution fence's to judge (§Generation and lineage), so an
    expired or superseded bot access token is answered as fenced
    rather than as unproven;
  - a bot's protected calls are judged by the execution fence on the
    token the request presented (§Generation and lineage).

  Every other route relies on listener admission, which reads the
  token on every request.
- **Every machine caller verifies garam against the garam server
  root** (ADR-0040): the machine listener terminates TLS itself on a
  port of its own (ADR-0017) and presents a certificate that chains to
  the one root every organization shares, which garam answers as
  `serverRootPem` beside every bot access token it mints. A replaced
  certificate needs no restart of a caller.

## Asymmetric Operator exchange

**Served by garam; no Operator release exchanges yet.**
[ADR-0102](./adr/0102-an-operator-proves-its-identity-by-private-key-jwt-and-agents-share-enrollment.md)'s
signed client assertions are how an operator obtains a token, the
shared-secret exchange beside them being gone (ADR-0117).
`api/machine.yaml` §exchangeClientAssertion is authoritative
for the exchange's wire and refusals, and §machineBearer for the alias.

- **`exchangeClientAssertion`, `POST /oauth/token`, is the client
  credentials grant authenticated by private_key_jwt under
  `machine-token.v2`.** It reads no `Authorization` header — one refuses
  as `invalid_request` — so a caller holds one credential there and
  falls back to none. The assertion is RS256, names the endpoint as its
  audience, is short-lived and carries no member twice; the key is
  looked up by `kid` within the `client_id`'s registration alone. Every
  authentication failure is one `invalid_client`, apart from an
  instance's key garam withdrew on a record it still holds, which is
  told apart with `reason` `client_revoked` (`machine.yaml`
  `OAuthError.reason`).
- **One assertion yields one token on every replica and across
  restarts.** Its `jti` is spent with the token it yields and kept
  until `exp` plus the skew, so a replay is refused. A withdrawal of
  the key either lands first and the exchange yields nothing, or lands
  after and refuses the token the exchange yielded. A refused assertion
  spends no `jti`.
- **A token is read against its live key.** A token is accepted only
  while the key it was exchanged under is unwithdrawn and inside any
  rollover, so a
  withdrawal, an immediate replacement or a passed rollover refuses the
  next request on a connection already open
  ([operators.md](./operators.md) §Issued PEM identity). A read that
  cannot be made refuses rather than extending a cached proof.
- **`Authorization: Bearer <token>` is the same token as
  `Garam-Token`.** The alias takes the same operations, contract
  values and header placement; `api/machine.yaml` lists
  `machineBearer` beside every `machineToken`. The scheme
  matches case-insensitively, and a `Bearer` value with no token after
  it is refused rather than read as no token at all.
- **Exchanges are rate-limited per client address and per operator**,
  answered 429 with `Retry-After` past either bound. Each bound is per
  replica, so at the balancer in front of N replicas the ceiling is N
  times it
  ([ADR-0178](./adr/0178-every-workload-runs-two-replicas-spread-across-nodes-and-the-database-stays-the-coordinator.md)
  §The per-replica rate limiters). The address's count is taken before
  anything is read, so a flood from one address holds back no other;
  the operator's starts once its key verified, so a stranger knowing
  the GRN cannot lock the operator out. Clients behind one NAT share
  an address. An unconfigured token endpoint answers 503 and issues
  nothing. The bounds are garam-server's.
- **What tells the cohorts apart.**
  `garam_machine_token_exchanges_total` counts exchanges by method —
  supervisor shared secret, operator private_key_jwt, or a credential
  neither recognises — and outcome, which `garam_machine_requests_total`
  cannot, since both cohorts present a token afterwards. An idle
  operator shows in no metric; §Authentication evidence is what an
  inventory reads. The counter's `client_id` is the subject the issued
  token names and is empty where none was issued (ADR-0200). Neither
  carries a key, assertion or token.
- The bot's API token, its execution fence and Sherlock's message
  issuer verification remain distinct. `agent-enrollment.v1` admits
  managed placement alone, and a standalone approval admits direct
  placement,
  [bot-records.md](./bot-records.md) §Common managed and direct
  enrollment; message verification is garam-server's `messaging.md`.

## Tokens

**Built for an operator, a bot and a PC's
supervisor, and the one way a machine caller authenticates**
(ADR-0100, ADR-0118). Each presents a short-lived token it obtained
with a credential garam issued: an operator exchanges an assertion its
key signed (§Asymmetric Operator exchange), a supervisor its
credential, and a bot holds the tokens its assignee mints for it
([adapter.md](./adapter.md) §Token mode,
[bot-records.md](./bot-records.md) §No supervisor).

- **A request presents a token**, as `Authorization: Garam-Token
  <token>` or, the same token, `Authorization: Bearer <token>`
  (ADR-0102). The identity it proves carries the GRN and the token's
  dates. A bot's
  token carries a serial too — `t` and hex — and the execution fence
  reads it: current while the token is inside its dates, minted at the
  bot's present assignee and epoch, and in the lineage the execution
  holds now. An operator's token carries none, so a route reading a
  credential's serial refuses it.
- **The read is per request, not per connection.** A value that is not a
  token's shape is refused before it is read, and a refusal is logged at
  debug: it is the caller's to fix, and only a read that could not be
  made is the listener's anomaly. An operator's token is read against
  its registration and its key, so deleting the operator or
  withdrawing the key refuses the next request on a connection already
  open; a bot's against the bot's assignment and execution, so a
  reassignment or a recovery does. A token minted for
  another audience — a hosted operator it is to be shown to — answers as
  no token here; that operator forwards it in a request body instead,
  for the lifecycle decision it is shown for
  ([operators.md](./operators.md) §Controller proof,
  [bot-records.md](./bot-records.md) §Tokens in place of certificates).
- **The read is bounded** at ten seconds, as the lifecycle routes'
  own reads are. A read the bound ends is answered unavailable rather
  than held (#1613).
- **One `Authorization` header.** A request carrying more than one
  while any of them presents a token carries no identity, and the reason
  travels with it, as it does for a token that proved nothing, so the
  handler's refusal says why.
- **Each contract has one value.** The listener serves a token
  `operation-authority.v2`,
  `execution-fence.v2`, `managed-enrollment.v2` and
  `durable-delivery.v2`, and a request under another value is refused
  with 400 naming the one served. A standalone host spends its approval
  under `standalone-enrollment.v2`, the supervisor's exchange and a bot
  access token's mint take `machine-token.v1` and the client assertion
  exchange `machine-token.v2`, and an approval's admission takes
  `agent-enrollment.v1`. The values that travel beside the caller's
  token — an execution token, an operation authority or reference — take
  headers of their own, `Garam-Execution` and `Garam-Operation`.
- **A token reaches the operations `api/machine.yaml` lists
  `machineToken` on.** Every operation lists it but the four that take
  no token. What a caller may do there is its identity's: a route
  reading a credential's serial refuses an operator's token, and an
  instance's token is refused 401 on each operation its app's machine
  operations do not list, and a connected cluster's app
  lists none of them: it reaches the cluster-connection routes alone,
  which the same listener serves from the interface's own specification
  (ADR-0186, [clusters.md](./clusters.md), [bots.md](./bots.md),
  [apps.md](./apps.md)).

## Browser tokens

**Unbuilt.**
[ADR-0123](./adr/0123-an-agent-calls-the-browser-api-and-the-cli-as-itself-authorized-by-its-own-policies.md)
lets a bot call the browser-facing listener as itself; today that
listener admits a session alone. What a bot will be authorized to
do there is garam-server's `authz.md` §A bot on the browser-facing
listener.

- **A bot access token whose audience is the browser API.** The bot's
  assignee mints it on `mintBotAccessToken` beside the bot's other
  tokens. A token of one audience is accepted by that audience alone:
  a browser token reaches no machine operation, and the token the
  adapter holds reaches no browser operation.
- **Presented as `Authorization: Bearer <token>`.** Its shape tells it
  from a session's token, and a value of either shape is looked up as
  that shape only.
- **Read on every request, beside the record it rests on**, as §Tokens
  reads a bot's token here: a reassignment, a recovery, deleting
  the operator holding the bot or deleting its organization refuses
  it from the next request. Its lifetime is the bot access token's, and it
  carries no execution token.
- **Bots alone.** The mechanism is a machine token with the browser
  audience, resolved to a subject GRN; ADR-0123 admits bots to it,
  and an operator's or a supervisor's token takes no browser audience.
- **What manages an organization takes another token**
  ([ADR-0480](./adr/0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
  decisions 11 and 12): the delegated one, asked for by the hub or the
  connector for the one call, with that operation's actions alone. The
  PC's gateway asks for none of these actions, and a run's way to the
  hub is its own and ends with it.
- **Its mint is a credential event of its own kind** (§Credential
  events), with the bot's GRN as subject.

## A declared bot's token

**The exchange is built (#2049) and binds the token to the bot's
process's key (#2078); the bot's mailbox alone accepts the token
(#2075, #2185).** A bot
garam declares and places on a connected cluster is
`grn:<org>/iam/bot/<declaration id>`
([ADR-0189](./adr/0189-a-bot-garam-declares-is-an-iam-principal-whose-connector-exchanges-for-its-token-and-one-cedar-policy-decides-what-it-may-do.md)),
and its place's connector obtains its token. The claims are garam-bot's
`docs/architecture/bot-system.md` §Authentication at
`18f95d28443ccdb47b1202ce8cf5bd16dc0db2a0`.

- **An RFC 8693 exchange at the machine listener's token endpoint.**
  `grant_type` is `urn:ietf:params:oauth:grant-type:token-exchange`,
  `actor_token` the connector's own access token, of type
  `urn:ietf:params:oauth:token-type:access_token`, and
  `subject_token` the bot's GRN, of garam's own type
  `urn:garam:params:oauth:token-type:bot`. `api/machine.yaml`
  §exchangeClientAssertion is authoritative for the form and its
  refusals.
- **Garam's audience is the token endpoint's URL.** ADR-0189 decision 2
  has the connector send `audience` as garam's. That value is the
  endpoint's own URL, which a connector already puts in its
  assertion's `aud` (AUTH-1), so neither side is configured with
  another. It is `GARAM_MACHINE_TOKEN_URL`, the same endpoint under
  `GARAM_MACHINE_ISSUER`, or that issuer, byte for byte, and the same
  three are what any assertion at this endpoint names as `aud`
  ([ADR-0214](./adr/0214-the-token-endpoint-is-also-accepted-and-answered-under-the-machine-issuer.md)). An absent `audience`
  means the same, and any other is `invalid_target`. No scope is defined
  yet, so a `scope` is `invalid_scope` and nothing is implied by its
  absence.
- **A refused actor token is 401, a refused subject 400.** An actor
  token that does not authenticate a connected cluster is
  `invalid_token` with `WWW-Authenticate: DPoP error="invalid_token"`
  (RFC 6750 §3.1), on which the connector mints a fresh one. A subject
  the policy below refuses is `invalid_request` (RFC 8693 §2.2.2), and
  a request outside the exchange's form stays 400. The actor is read
  as every request's token is, and again as the token is written, so a
  key withdrawn meanwhile mints nothing.
- **Only a bot placed on that place by a live `Bot` declaration**
  (ADR-0184 decision 10, AUTH-5). A bot never declared, declared as
  another kind, tombstoned, placed on another record or of another
  organization is refused.
- **The place is an instance whose installation holds
  `iam:bot.host`**, and `act.sub` is the instance's GRN
  ([ADR-0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md)
  decision 10). The exchange asks `iam:bot.host` of the actor's
  installation and refuses it 400 `invalid_request` where it is not
  granted ([bots.md](./bots.md)).
- **The token is `garam_bt_` and opaque, accepted for an hour.** It
  stands for its `sub`, the bot, by the declaration that places it; its
  `act.sub`, the record; the connector key whose token acted; the scope
  allowed, empty; and its `cnf.jkt`. Its `aud` is garam's. A record
  exchanges at most 600 a minute.
- **The token is bound to the bot's process's key by DPoP**
  ([ADR-0191](./adr/0191-every-token-garam-issues-to-a-bots-process-is-bound-to-that-processs-key-by-dpop.md)).
  The exchange carries, in its `DPoP` header, a proof the bot's
  process signed with its own ES256 key, and is answered `token_type`
  `DPoP`; the key's RFC 7638 thumbprint is the token's `cnf.jkt`.
  garam verifies the proof: its `typ`,
  `alg` and public `jwk`, its signature, `htm` and `htu` against the
  endpoint's method and `GARAM_MACHINE_TOKEN_URL` or the issuer's token
  endpoint (scheme and host case and a default port aside), `iat` within
  60 seconds, and a `nonce` that is the current or the previous
  five-minute period's. A proof without one is answered 400
  `use_dpop_nonce` with the current nonce in `DPoP-Nonce`, as every
  answer of the exchange is. The nonce is the same on every replica.
  The proof's `jti` is spent once the actor resolved and the bot is
  placed, so a proof refused for anything else is not spent, and a
  spent `jti` is refused on every replica for two minutes. Refusals
  carry a fixed description per code. No token is issued without a
  `jkt`.
- **A token goes with what it rests on, as it is withdrawn.**
  Tombstoning its declaration or declaring another kind under its
  identifier, revoking the connector key it was minted under,
  registering the record again, and deleting the record each delete it.
- **The resource side is reached by `pollBotMailbox`,
  `ackBotMailbox`, `pollBotChat` and `replyBotChat`**
  ([ADR-0194](./adr/0194-a-bots-process-long-polls-the-messages-addressed-to-its-grn-with-its-own-token-and-acknowledges-each-by-its-next-polls-cursor.md),
  [ADR-0205](./adr/0205-a-bot-acknowledges-its-last-message-by-a-call-of-its-own-that-claims-nothing.md),
  garam-server's `messaging.md` §A bot's mailbox and §A cluster bot's
  chat turns, garam-server ADR-0360). garam refuses a
  token malformed, past its expiry or whose connector key is revoked
  or past its rollover, and holds ADR-0191 decision 6: the token
  arrives as
  `Authorization: DPoP`, `Bearer` is refused, and the proof is by the
  token's key, for the request's method and its URL at
  `GARAM_MACHINE_ISSUER`, with `ath` the token's hash, spent once the
  token resolved. A refusal is 401 with a `WWW-Authenticate`
  challenge. The machine listener resolves no `DPoP` scheme itself,
  so a bot's token is no machine identity on any other route.
- **A bot's process exchanges its token for a service token**
  ([ADR-0209](./adr/0209-a-bots-token-for-an-apps-deployment-is-an-unbound-jwt-of-garams-issuer.md)).
  At the same token endpoint, with the bot token as `subject_token`
  and a proof by its key carrying `ath`, naming a deployment's
  `audience`. It is answered where the audience is registered in the
  bot's organization (§codehub's principal) and the bot's live
  declaration names that app's service in `permissions.services`. The
  answer is the issuer's JWT: `sub` the bot, `act.sub` the instance,
  at most an hour and no longer than the bot token, with no `cnf` and
  no `sid`. It is a bearer token, the one exception to the binding
  above: the harness in the workspace cannot sign proofs and codehub
  verifies bearer JWTs. Withdrawing the bot stops the next exchange
  and recalls no token issued, and introspection answers it inactive.
  A bot exchanges at most 30 a minute. `api/machine.yaml`
  §exchangeClientAssertion is authoritative for the form.
- **What is not built.** A bot's token reaches no operation but its
  mailbox, and nothing introspects it. A party that verifies
  offline is to get a narrower
  JWT bound to its audience by a further exchange of the bot's token,
  which lives no longer than it (ADR-0141), and bound to the same key
  (ADR-0191 decision 1, #2027). Each waits for the first consumer.

## A bot's delegated token

**Unbuilt.** A bot's tokens are §A declared bot's token's until it is
built. garam-server ADR-0362 decides the token, `sub` its owner and
`act` the bot, and garam-server's `machine-identity.md` §A bot's
delegated token holds its current state.
[ADR-0367](./adr/0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)
decides the side of the units here: the connector's and the desktop's
brokers make the exchange, a cluster's proving itself by its projected
ServiceAccount token or its SPIFFE SVID, `api/machine.yaml`
§exchangeClientAssertion carries its form, the gateway holds the key,
and no token is written into a workspace.

**A token names its run.** Decided, not built
([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)).
A place asks for a token for the run a bot is at, and the token bears it
as the claim `bot_run`, which introspection answers too. garam asks the
policy service for the owner, the bot and who asked for that run, and
answers no token for a run that is over. A place that has named a run
once is held to it: garam answers it no token of an organization's bot
without one, until an administrator lets it go back
(`forgetInstanceBotRuns`). The one token it still answers there is that of
the bot's own process, which polls before it has a run: for
`iam:message.send` alone, it opens the routes by which the process polls,
reports and replies, which `api/machine.yaml` §exchangeClientAssertion
names, and no other. A desktop's hub is answered a token of that one
scope without a run too, which opens the routes it asks while the bot is
at no work, as `api/openapi.yaml` §requestIssuerToken names them. The
older service token names no run either, and is refused from then on
alike. So is a registered bot's own credential, but
at the five routes its owner's hub needs while no run is open, which
`api/openapi.yaml` §registeredBotCredential names: its presence, reading
and taking its mail, recording who opened it, and an app connection's
token for its gateway. The bot's owner lets it go back
(`forgetRegisteredBotRuns`). A service that takes such a token sends the
run with its question to the policy service, and says so where it is
registered: for one that does not, garam gives no token to a run that
began by itself.

## The issuer

**Built for a CLI session (#1757).**
[ADR-0141](./adr/0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md)
makes garam an OIDC and OAuth issuer, so a service that garam does
not deploy can learn who is calling. A session stays a server-side row
only garam reads, and the exchange is what turns one into anything
else.

- **What is built.** Only a CLI session's access token is accepted as
  the subject: a bot's browser token (§Browser tokens) is unbuilt,
  and a browser session's cookie is refused as any session that is not
  a CLI's. An installation (`grn:<org>/iam/installation/<slug>`)
  authenticates at introspection and at the exchange from the public
  keys of its app's slug, from `GARAM_IDENTITY_SERVICE_JWKS_URLS` or
  `GARAM_IDENTITY_SERVICE_KEYS_FILE` (garam-server's
  `deployment-contract.md` §The identity issuer is off until it is
  named), by an assertion whose jti is spent in the database, so a
  replay reaching another replica is refused. Each route bounds a source
  by the operator exchange's constants, in a limiter of its own in each
  process. Which audiences it is answered for, and whether it
  introspects, its app's record says (apps.md §Current decisions):
  codehub is both an audience and an app that introspects its own
  tokens. The signing key is the policy feed's
  `GARAM_POLICY_SIGNING_KEY_FILE`, held by the machine listener too.

- **An exchange, not a new credential.** A CLI session's access token
  or a bot's browser token (§Browser tokens) is presented as an RFC
  8693 `subject_token` of the access-token type, naming one audience.
  The answer is a JWT of at most 300 seconds, never longer than the
  subject's session, that the client holds until it lapses and then
  exchanges again. A refresh token, an ID token and a machine token
  are refused.
- **Bound to one service.** The audience is one of a closed static
  list held in code, `policy` and `codehub` first; an unknown one
  refuses. A service verifies the token offline against the JWKS and
  introspects (RFC 7662) only for an action that cannot wait out the
  token's life, authenticating as codehub's installation does, by a
  `private_key_jwt` assertion, and for tokens of its own audience
  alone. A bot's service token is the exception to this list and to
  the two entries around it (§A declared bot's token, [ADR-0209](./adr/0209-a-bots-token-for-an-apps-deployment-is-an-unbound-jwt-of-garams-issuer.md)).
- **Claims.** `iss`, `sub` as the subject's GRN, `aud`, `iat`, `exp`,
  `jti`, and `sid`, the id of the row the exchange read. No
  organization is named, since tenancy is the membership the policy
  service reads.
- **A service's own caller token** comes from the machine listener's
  `exchangeClientAssertion` (§A platform app's principal): the assertion
  signed with the service's deployment key, `audience` `policy`
  requested, the issuer's JWT with `sub` its installation
  returned. The browser-facing token endpoint takes no
  client-credentials grant, and the machine listener's existing
  `POST /oauth/token` is unchanged.
- **One signer.** The key, the profile and the JWKS are the policy
  service's token profile
  ([ADR-0138](./adr/0138-a-caller-of-the-policy-service-presents-a-short-lived-signed-token-and-owners-write-entities-through-a-sequenced-rpc.md)),
  and a caller's own `aud=policy` token is this issuer's first case.
- **A revoked subject refuses its next exchange**, because the
  exchange reads the row when it is asked. A token already issued
  lives to `exp`, so an offline verifier sees a revocation within 300
  seconds and the skew, and an introspecting one at once.
- **Off with no signing key.** No endpoint is registered and no other
  path changes.

Where its endpoints are served is
[api-surface.md](./api-surface.md) §The issuer's endpoints.

## A platform app's principal

**Partly built (#1758, #2085); the rest is unbuilt.** codehub
(§codehub's principal) is the one platform app.
[ADR-0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md)
makes it an automatic installation of every organization,
`grn:<org>/iam/installation/codehub`. Built: the installation, written
with the organization and for each organization that existed before,
and an exchange that answers it the issuer's token for the policy
service (§The issuer). Its app record lists its machine operations and
its fixed policies ([apps.md](./apps.md)). Unbuilt: the hour-long
machine token, its revocation and re-issue.

- **One per organization.** The platform writes it with the
  organization, and wrote one for each organization that existed
  before. No route creates or removes one, and the organization's
  deletion takes it.
- **One deployment key for every organization.** The app holds the
  private half in an owner-only file. The listener is configured with
  the public JWKs of each platform app under its slug, read per
  exchange, at most two per app for a rotation; nothing on either
  listener issues or withdraws them. The file is re-read and re-parsed
  on every authentication, so removing a compromised key takes no
  restart, and a file that is gone or no longer parses refuses every
  installation as unavailable (503), not as a bad client.
- **The signing algorithm is RS256, and only it.** A service key is an
  RSA public key, and an assertion's protected header names `alg`
  `RS256`, a `kid` that is the key's RFC 7638 thumbprint, and the
  `typ` the next bullet gives; any other algorithm is refused as a
  bad client. A caller cites this bullet for the accepted algorithm,
  which is the operator exchange's (§Asymmetric Operator exchange),
  and for every service's keys alike.
- **The assertion form (#1820, ADR-0214).** For an installation, `aud`
  is the issuer identifier (`GARAM_IDENTITY_ISSUER`), RFC 10070 §4's
  form, and at the exchange also a name of the token endpoint, accepted
  with `typ` `client-authentication+jwt` or `JWT`, since the RFC advises
  against rejecting an untyped assertion. At introspection the URL of
  that route, the form of ADR-0102 that #1811 accepted beside it, stays
  withdrawn. An `aud` naming two, a list or any other string is refused
  as a bad client, whichever `typ`. The operator exchange takes neither
  the issuer form nor the new `typ`: its `typ` is `JWT` and its `aud`
  the token endpoint's names. At the exchange, and not at introspection,
  an installation's may name those too
  ([ADR-0214](./adr/0214-the-token-endpoint-is-also-accepted-and-answered-under-the-machine-issuer.md)).
  Where neither the identity issuer nor a token URL is configured an
  installation's assertion is accepted for nothing.
- **The exchange is `exchangeClientAssertion`** under
  `machine-token.v2`, with the installation's GRN as
  `client_id`, `iss` and `sub`, and the key found by `kid` among the
  service's configured keys (§Asymmetric Operator exchange holds the
  rest of the profile). Built for the request naming `audience`
  `policy`, answered the issuer's JWT of at most 300 seconds; any
  other audience is refused. The hour-long token with its own prefix
  is unbuilt.
- **Two answers to an assertion that does not admit (#1811).** Every
  failure to authenticate, an unknown service, an unknown `kid`, a bad
  signature, a wrong `aud`, a replayed `jti` and an expired assertion,
  is 400 `invalid_client`. One case is told apart: an assertion signed
  by a key configured for its service, timely, whose `client_id`
  names an organization garam holds none of, is 400
  `unauthorized_client` (RFC 6749 §5.2), so a service that serves many
  organizations tells a refusal of one request from a key that is
  wrong, which for it is an outage. It is answered only after the
  signature verified, so a caller without the service's key learns of
  no organization, and it spends no `jti`. An installation gone from an
  organization that exists is not that case and stays
  `invalid_client`. Both routes answer so.
- **Read on every request** joined to the installation's record and its
  incarnation, with the key still configured, so a revocation, a
  removed key or the organization's deletion refuses it from the next
  request.
- **The machine listener alone.** Its token reaches `postMessage` to
  a bot of its organization, `getMessageStatus` for a message it
  sent and `getIdentity`, and nothing else; it takes no browser
  audience (§Browser tokens).
- **Revoked and re-issued by a server command**
  (`garam installation revoke|reissue <grn>`), never by an
  organization. A revoked installation is refused new tokens and holds
  no fixed policy; a token already issued lives at most 300 seconds.
- **Recorded under its organization.** Its issuances and refusals are
  credential events and its exchanges authentication evidence, with
  the installation as subject.

## Authentication evidence

garam keeps, for each machine caller and each path it authenticated
by, when it was first and last seen
([ADR-0109](./adr/0109-each-machine-callers-last-authentication-by-each-path-is-kept-in-postgres-for-the-g3-gate.md)),
which ADR-0118 read before the certificate path went. No route answers
it and no column of it holds a credential; how it is recorded and read
is garam-server's `machine-identity.md` §Authentication evidence.

## Credential events

**Built**
([ADR-0114](./adr/0114-every-machine-credential-issuance-renewal-and-refusal-is-an-audit-event-read-on-the-subjects-own-read.md)).
Every issuance and refusal of a bot access token is one credential
event, held by the audit domain (garam-server's `audit.md`) and read on
`listCredentialEvents`; an event an earlier release recorded for an
operator certificate stays and reads as it was, and those recorded for a
supervisor were deleted
([ADR-0345](./adr/0345-the-bots-a-supervisor-held-and-a-supervisors-credential-events-are-deleted-and-the-credential-kinds-name-no-supervisor.md)). Unlike the evidence above, it is a record and not a
sampling: one event per answer, none coalesced.

- **What an event says.** The subject, the credential, `issue` or
  `renew`, issued or refused, whether an issued answer replayed an
  earlier identical one, a refusal's error kind, and for a token when it
  was minted and until when it is accepted. No event holds a key, token,
  credential or certificate.
- **Where it is written.** `EnrollStandaloneBot` and
  `MintBotAccessToken` on this listener, after the outcome and before the
  answer, through the `CredentialAudit` port it declares
  (`WithCredentialAudit`). The browser-facing listener issues no
  machine credential and records none. A
  write that fails is logged with the event's fields and the answer
  stands.
- **What it does not record.** A refusal no subject is attributable
  to — an enrollment whose bootstrap secret did not resolve —
  and a refusal of the member asking. Token exchanges are not recorded
  yet.
- **The read is `listCredentialEvents`** on the browser-facing
  listener, one subject at a time, newest first, on that subject's own
  read ([api-surface.md](./api-surface.md) §What decides the rest).

## Generation and lineage

**garam's half is built, and so is the adapter's.** The adapter
carries the execution token its lifecycle authority obtained
([adapter.md](./adapter.md) §Activation and runtime status). The
Operator control service serves that adapter-facing contract, as the
standalone supervisor removed by ADR-0328 did
(`garamsh/garam-agent-operator`
`ad444ede20c83992701fd563e7a0c916827979a4`, `internal/execution`).
Acceptance with each, joined to garam and Sherlock, is recorded as
verified on #1157 and #1180; #1157 left scenario 5's managed move to
`garamsh/garam-agent-operator#296`. Until a
GRN's first activation its protected calls are refused, since it holds
no token for them to carry (ADR-0118).

ADR-0078 adds two questions a bot's state-changing call answers per
request rather than per connection, so an open connection loses them
the moment they change:

- **Is this the active generation?** The call carries the token of the
  activation of its current generation, in `Garam-Execution` beside its
  bot access token. A missing token is refused, and so is one an
  activation, a deactivation, a recovery or a reassignment ended, or
  one the bot was never activated with (ADR-0080).
- **Is this bot access token current?** It must be inside its dates by the
  database's clock, minted at the bot's present assignee and epoch,
  and in the lineage the execution holds now. The token is the one the
  request's read resolved; nothing in a body names it.

Claiming, renewing and completing a message, posting one, reporting
runtime state and forwarding a turn event each ask both inside the
transaction of their own write, so the answer holds when that write
commits (ADR-0080). Reading a sent
message's state writes nothing; it asks both in the transaction of its
read, so a refused caller reads nothing. `getIdentity` asks neither.
The routes and their schemes are `api/machine.yaml`'s, under
the `executionHeader` scheme each declares.

The hosted control service is a lifecycle caller. It activates,
deactivates, inspects and recovers a bot's execution on the routes
tagged `execution` in `api/machine.yaml`, which is
authoritative for their wire and their `execution-fence.v2` contract
value. A PC's supervisor is the other: on the same routes
it activates, deactivates and inspects the one bot it is registered
for and holds, and recovers nothing; its token reaches no route but
those, its identity and its bot's mint ([bot-records.md](./bot-records.md)
§No supervisor). The hosted control service alone creates a managed
bot, on the route tagged `enrollment`, authoritative for its wire and
`managed-enrollment.v2`, and prepares and admits one under
`agent-enrollment.v1` on those tagged `bot-enrollment`, which take its
token alone. Each request rereads the caller's token and registration;
each but creation and admission rereads its grant, or a supervisor's
registration and assignment, and current policy too, and those reread
the member's `iam:bot.create` reference instead, or for a replacement
the `iam:bot.replace` reference whose grant must cover both the
controller the bot is on and the one it moves to (ADR-0107). A
bot's own token and a controller's are refused. Activation,
deactivation, recovery, creation and admission are each bounded by a
ten-second server deadline over both their authority reads and their
write, and past it answer unavailable without saying whether the write
committed (ADR-0080). Introspection answers a forwarded token's standing
and a generation's from one snapshot; a 200 is a status answer, and only
`credential` and `generation` both `current`, with the expected binding,
is positive. The credential's GRN still answers who is calling; these
answer whether that caller is still the one allowed to act.

## codehub's principal

**Built on the platform's side (#1811) and on the policy service's,
which serves codehub as a caller with a `Codehub` manifest
(58f914d105a4c9db22eea5586152ec8bb50bcbce).** codehub, a service garam
does not deploy, acts in an organization as its automatic
installation, `grn:<org>/iam/installation/codehub` (ADR-0192), under
the grammar
[ADR-0142](./adr/0142-a-grn-names-its-organization-its-service-and-a-path-of-type-and-id-pairs-with-a-locator-the-service-reads.md).
The repositories it stores are `grn:<org>/codehub/repo/<id>`. It
reaches the policy service as a direct caller owning a `Codehub`
namespace
([ADR-0141](./adr/0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md)).

Where codehub runs is the platform's configuration,
`GARAM_APP_DEPLOYMENTS`: its server URL and the audience of its tokens,
read through each organization's installation
([ADR-0207](./adr/0207-where-an-app-runs-is-the-platforms-configuration-read-through-each-installation.md),
[apps.md](./apps.md) §Current decisions). A bot obtains a token of that
audience by the exchange of §A declared bot's token.

Built, as §A platform app's principal states it:

- **The record.** A new organization is written with codehub's
  installation, which was written for each organization that existed
  before. The organization's deletion removes them.
- **One deployment key for every organization**, published at codehub's
  JWKS URL or held in the service keys file under the name `codehub`, at
  most two keys, RS256 as §A platform app's principal states it. A
  deployment that configures no codehub key authenticates no codehub
  installation, and nothing else about the listener differs.
- **The exchange** answers a codehub installation's assertion, with
  `audience` `policy`, the issuer's JWT whose `sub` is the
  installation. An unconfigured key, a replayed jti and
  any other audience are refused.
- **Introspection** answers a codehub installation for the tokens issued
  for the `codehub` audience, and reads one issued for `policy` as
  inactive.
- **The policy service accepts the installation as a caller.** `Codehub`
  is a `Caller` (`policy/crates/server/src/caller.rs`), bound to the
  organization its `sub` names and writing the types whose `@caller` is
  `codehub`, `Codehub::Repo` among them
  (`policy/schema/codehub.cedarschema`); `policy/README.md` §Callers
  is authoritative for the caller list and what each may write and ask.

Unbuilt:

- **An authorization-code flow** for codehub.
- **The chart rendering the issuer's settings.**
