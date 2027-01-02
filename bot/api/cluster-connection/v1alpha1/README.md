# cluster-connection v1alpha1

The protocol between garam's connection service (the server) and a connector running in a user's cluster (the client): registration, key rotation, declarations sent to the cluster, reports sent back, and the app connection tokens the cluster's egress gateway asks for. Decided in ADR 0087 to ADR 0092 of `garamsh/garam-bot-operator`. The schemas are `openapi.yaml` beside this file. The conformance tests are `conformance.md`.

The key words MUST, MUST NOT, SHOULD and MAY are used as RFC 2119 defines them. Each requirement carries an identifier that `conformance.md` maps to a test.

## Status and tier

- **Version:** `v1alpha1`, pre-stable.
- **Implementations it must admit from the start:**

  | Side | Production | Reference |
  |---|---|---|
  | Server | garam's connection service, in `garamsh/garam` | An in-memory server, in `reference/` beside this file |
  | Client | The connector, `operator/cmd/connector` in this repository | The server suite's own client, in `conformance/internal/wire/` beside this file |

  The reference server, the connector and the server suite's own client are built. garam's connection service is not.

- **What `v1` needs:** two production server implementations and two production client implementations that pass `conformance.md`.

## Terms

- **Server:** whatever serves this protocol for garam. Where garam serves it is garam's to decide.
- **Client:** a connector. One client is one cluster record of one organization.
- **Cluster record:** the garam resource `grn:<org>/iam/<type>/<id>` that the client authenticates as. garam's is `grn:<org>/iam/instance/<id>`. A client reads nothing of the GRN but its organization.
- **Declaration:** one object of a declared kind, written in garam and placed on one cluster record. It has an identifier and a generation.
- **Declared kinds:** the kinds of garam-bot's interface 1 at its `v1alpha1`, Bot and Workspace, and no others.
- **Owner:** `garam` or `cluster`, carried on every object by interface 1's managed-by marker. A garam-owned object's marker also names the cluster record that applied it, by GRN, beside the declaration's identifier and generation.
- **Own object:** for a client, a garam-owned object whose marker names its own record, or a cluster-owned object in a namespace whose claim names its release (CLAIM-2).

## Transport

- **T-1.** Every request MUST be made by the client, over HTTPS. The server MUST NOT open a connection to the client. The client MUST NOT open a socket that garam, or anything outside the cluster, connects to for this protocol. A listener of another interface, which only the place's own policy admits clients to, is not this protocol's concern.
- **T-2.** The client MUST verify the server against the trust root it was configured with. It MUST NOT trust a root carried in any answer.
- **T-3.** Every path in this document is relative to the base URL the client is configured with. It begins `/cluster-connection/v1alpha1/`.
- **T-4.** Bodies are JSON (`application/json`). Both sides MUST ignore a member they do not know.
- **T-5.** An error answer carries `{"error": <code>, "message": <text>}`. A client MUST act on the HTTP status when it does not know the code.
- **T-6.** On 429 the client MUST wait at least the `Retry-After` the server sent, up to 60 seconds: a `Retry-After` of more than 60 seconds is waited as 60. It then sends the same request, and a server that needs longer answers 429 again. On 5xx or no answer it MUST wait at least 1 second, doubling to at least 60 seconds, before the same request.

## Registration

`POST /cluster-connection/v1alpha1/registrations`, with no `Authorization` header.

- **REG-1.** The request carries `registrationToken` and `jwk`, the public half of an RSA key of at least 3072 bits as an RFC 7517 JWK. It also carries `connector.version`.
- **REG-2.** The client MUST generate the key itself. It MUST NOT send the private half in this request or any other.
- **REG-3.** A request whose `registrationToken` the server parses spends that token, whatever the outcome.
- **REG-4.** The server MUST answer a spent, expired or unknown token with one answer: 401 `registration_refused`.
- **REG-5.** A token MUST NOT be accepted more than one hour after it was minted.
- **REG-6.** On success the server answers 201 with `cluster` (the record's GRN), `clientId` and `tokenUrl`. From then on the JWK is the record's only live key, and every key the record held before is withdrawn.
- **REG-7.** The client MUST NOT retry a registration with the same token after any answer but 429, or after no answer. It reports the failure and waits for a new token. After a 429 it waits as T-6 says and retries.
- **REG-8.** The server MUST mint a registration token with at least 128 bits from a cryptographically secure random source. It SHOULD bound registration requests per source address. A server that bounds them MUST answer past the bound with 429 before reading the token, so a 429 spends nothing.
- **REG-9.** The request MAY carry `workloadIdentity`, what the client's workload proves itself by at a server's bot-token exchange, in WID-1's form (release 0.17.0). The server answers one that does not read so 400 `invalid_request`, and REG-3 holds: the token is spent. On success the record holds the identity sent, or none where the request carried none, in place of any it held before.

## Authentication

- **AUTH-1.** Every request but registration MUST carry `Authorization: Bearer <token>`. The token is one the client exchanged at `tokenUrl`, under garam's `machine-token.v2`, by a `private_key_jwt` assertion signed RS256 with a live key of its record. The header's `kid` is the key's RFC 7638 thumbprint. `iss` and `sub` are `clientId`, and `aud` is `tokenUrl`.
- **AUTH-2.** The server MUST read, on every request, that the token is live, that its cluster record exists and that the key it was exchanged under is live. A request failing any of these MUST be answered 401.
- **AUTH-3.** On a 401 the client MUST exchange once more and repeat the request once. A second 401 is reported and backed off as T-6 says.
- **AUTH-4.** A token of a cluster record MUST reach only this protocol's routes and the bot-token mint garam names for a cluster. Every other machine operation MUST refuse it.
- **AUTH-5.** The bot-token mint MUST refuse a cluster record's token for a bot that is not placed on that record by a live declaration, with 400 `invalid_request` or `invalid_grant`. It MUST answer an `actor_token` that does not authenticate (AUTH-2) with 401 `invalid_token` and `WWW-Authenticate: DPoP error="invalid_token"`, so the client mints a fresh token of its own and asks once more (interface 6 BOT-2). A form it refuses is answered 400.

## Key rotation

`POST /cluster-connection/v1alpha1/clusters/self/keys`

- **ROT-1.** The request carries `jwk`, the successor's public half, and two compact JWS, each signed RS256 with claims `iss` and `sub` equal to `clientId`, `aud` equal to this route's absolute URL, a fresh `jti`, and `exp` at most 60 seconds after `iat`:
  - `authorization`, signed by a live key of the record. Its header `kid` is that key's thumbprint, its `typ` is `key-rotation+jwt`, and its claim `jkt` is the successor's RFC 7638 thumbprint.
  - `proof`, signed by the successor. Its header `kid` is the successor's thumbprint and its `typ` is `key-proof+jwt`.
- **ROT-2.** The server MUST refuse the request with 400 `invalid_proof` when either JWS fails to verify, names another audience, has expired or repeats a `jti`, when `authorization` is signed by a key that is not live on the record, or when its `jkt` is not the thumbprint of `jwk`. The bearer token alone MUST NOT rotate a key.
- **ROT-3.** On success the server answers 201 with the successor's `kid` and `predecessorRetiresAt`, the time the predecessor stops being live. Until then both keys are live.
  - The deadline is 24 hours away at least, except for a predecessor that already has an earlier one. A predecessor has one when an earlier rotation set it and that rotation's successor was since revoked.
  - The server MUST keep that earlier deadline, and MUST NOT move any deadline later. `predecessorRetiresAt` is the deadline the predecessor has, never a time the server does not hold it to. A rotation therefore never lengthens a key's life.
- **ROT-4.** A request whose `jwk` a rotation made live, and which is still live on the record, MUST be answered as its first success was, with the same `kid` and `predecessorRetiresAt`, provided `authorization` and `proof` verify as ROT-2 requires. A repeat carries freshly signed JWSs, with new `jti` values. A request whose `jwk` is any other key the record has held, the key registration bound included, MUST be answered 400 `invalid_request`. Otherwise, when the record already holds two live keys, the server MUST answer 409 `too_many_keys`.
- **ROT-5.** The client MUST store the successor before it sends the request. It signs with the successor once an answer arrives. When no answer arrives, or the answer is 409, it MUST try an exchange with the successor before trying anything else. An exchange that succeeds means the rotation took place. When it fails, the client repeats the rotation with fresh JWSs after a lost answer. After a 409 it keeps signing with its predecessor and reports the failure, since another key it did not send is live on the record.

## Workload identity

`PUT /cluster-connection/v1alpha1/clusters/self/workload-identity`

A record's workload identity is what the client's workload proves itself by, beside the record's own key, at a server's bot-token exchange: a projected ServiceAccount token of the cluster's own OIDC issuer, the default, or a SPIFFE JWT-SVID of the cluster's own trust domain. Registration may set it (REG-9), and this route replaces it. These are the requirements of release 0.17.0.

> **Note (non-normative).** garam's bot-token exchange, where a cluster's device asks for a bot's token, is where garam reads the identity (garam-server ADR-0362 decision 8). That exchange is garam's machine API and not this protocol's; WID-5 states only what any server's exchange owes the identity.

- **WID-1.** A workload identity carries `kind`, `issuer`, `subject` and `jwks`:
  - `kind` `kubernetes`: `issuer` is the cluster's ServiceAccount token issuer, an `https` URL with a host and no user, query or fragment, and `subject` the ServiceAccount the client's workload runs as, `system:serviceaccount:<namespace>:<name>`.
  - `kind` `spiffe`: `issuer` is the trust domain, `spiffe://<trust domain>`, the domain lower case with no port, and `subject` the workload's SPIFFE ID in that domain, with a path.
  - `jwks` is an RFC 7517 JWK Set of 1 to 8 keys: the issuer's or the trust domain's JWT bundle's public signing keys. Each key has a `kid` no other key of the set has, carries no private member, has `use` `sig` where it has `use`, and is RSA of at least 2048 bits or EC on P-256 or P-384.

  An X.509-SVID is not a workload identity: it would need mutual TLS on the server's listener, whose callers present bearer tokens.
- **WID-2.** The request carries `authorization`, a compact JWS signed RS256 by a live key of the record, its header `kid` that key's thumbprint and its `typ` `workload-identity+jwt`, with claims `iss` and `sub` equal to `clientId`, `aud` equal to this route's absolute URL, a fresh `jti`, `exp` at most 60 seconds after `iat`, and `workloadIdentity` the identity in WID-1's form. `authorization` is at most 16 KiB, which holds eight RSA keys of 4096 bits. The server MUST refuse the request with 400 `invalid_proof` when it carries no `authorization`, or when the JWS fails to verify, is not RS256, names another `iss`, `sub` or audience, lives more than 60 seconds, has expired or repeats a `jti`, or is signed by a key that is not live on the record, and with 400 `invalid_request` when `authorization` is over 16 KiB or its `workloadIdentity` does not read as WID-1. The bearer token alone MUST NOT set an identity.
- **WID-3.** On success the server answers 200 with `workloadIdentity`, the identity the record now holds, which replaces whole the one it held. The client sends its identity again whenever its cluster's keys change: while the issuer or the trust domain replaces a key, a set holding the old and the new key, and once the old one is gone, the set without it.
- **WID-4.** The server MUST NOT fetch a key from the issuer, the trust domain or any address an identity names. It checks a proof against the keys the record holds alone.
- **WID-5.** At its bot-token exchange the server MUST refuse the workload proof of a record that holds no identity, and MUST accept only a proof of the identity it holds:
  - signed by an asymmetric algorithm, RS256, RS384, RS512, PS256, PS384, PS512, ES256 or ES384, under a key of `jwks` that its header `kid` names. A proof whose `alg` is `none` or an HMAC algorithm MUST be refused, whatever its signature;
  - for `kubernetes`, `iss` is `issuer`; for both kinds, `sub` is `subject` and `aud` names the exchange's endpoint;
  - `iat` and `exp` are present, `exp` has not passed and is at most one hour after `iat`.

  The hour admits a projected ServiceAccount token, which Kubernetes mints for at least ten minutes, and bounds how long a proof can be presented again. A proof that is presented again proves the workload alone: the exchange also takes the record's own key's signature over a fresh `jti`, so a proof alone obtains nothing.

## Declarations

`GET /cluster-connection/v1alpha1/clusters/self/declarations?after=<cursor>&wait=<seconds>`

- **DECL-1.** `after` is an opaque cursor from an earlier answer. With no `after`, the server answers the full set: every live declaration placed on the record, each as `apply`, with `full: true`.
- **DECL-2.** With `after`, the server answers the changes written after that cursor, in the order they were written. Each change is `apply`, carrying the whole object, or `delete`, a tombstone carrying the identifier.
- **DECL-3.** When a change exists after the cursor, the server MUST answer at once. Otherwise it MUST hold the request up to `wait` seconds and answer as soon as a change is written. `wait` is from 0 to 50 and defaults to 50.
- **DECL-4.** An answer with no change carries the same cursor and an empty `changes`.
- **DECL-5.** An answer MAY carry `more: true`. The client then asks again at once with the new cursor. A full set is complete only at the answer with `more` absent or false.
- **DECL-6.** The server MUST keep a tombstone for at least 30 days. It records, per cluster record, the latest position up to which it has purged tombstones. A cursor at or before that position MUST be answered 410 `cursor_expired`, whether or not any tombstone remains. The client then reads the full set.
- **DECL-7.** A declaration's object carries `apiVersion`, `kind`, `metadata.namespace`, `metadata.name` and `spec`. Its `kind` MUST be a declared kind. The server MUST NOT store or send any other.
- **DECL-8.** A declaration's object MUST NOT carry a secret value. A secret is named only as `<secret-name>/<key>`, in the object's own namespace. The secret's name is a DNS-1123 subdomain, and the key matches `[-._a-zA-Z0-9]+` and is neither `.` nor `..`.
- **DECL-9.** A declaration's object MUST NOT name a container image. Images are the cluster's configuration.
- **DECL-10.** Applying is idempotent by `(id, generation)`. The client MUST NOT apply a generation lower than the one it has applied for that identifier, and MAY skip one it has already applied.
- **DECL-11.** The client applies an `apply` change as an object of the controller binding `garam` (interface 1's OWN-1, release 0.14.0), marked so: `bot.garam.sh/managed-by` `garam`; `bot.garam.sh/source` the object's record at garam, `grn:<org>/iam/<kind, lower case>/<declaration identifier>`, `<org>` its own record's organization, which for a Bot is the bot's GRN; `bot.garam.sh/source-generation` the declaration's generation; and garam's own annotation `garam.sh/cluster`, its own record's GRN. An object holds a declaration's identifier only where all four read so (release 0.8.0). It MUST NOT apply one whose namespace and name are held by any object other than its own garam-owned object for that identifier. That covers a cluster-owned object and a garam-owned object of another record. It reports the change as `conflict` instead.
- **DECL-12.** The client MUST NOT apply a change that breaks DECL-7, DECL-8 or DECL-9, and reports it as `invalid`. It also reports a change for a namespace it does not watch as `namespaceNotWatched`, and a change it declines for a reason of the place it serves, such as a workspace provider that cannot host the bot, as `refused` with the reason in the message. A server MUST accept `refused` as an outcome (release 0.6.0). A `refused` outcome MAY carry `reason`, one of the values this document names, for a refusal a server acts on (release 0.7.0); this release names none. A server MUST act on a `refused` outcome whose `reason` it does not know as on one with none, and MUST NOT read `reason` on any other outcome.
- **DECL-13.** The client deletes a garam-owned object only on a `delete` change for its identifier. It MUST NOT delete an object because a full set does not name it. It reports such an object as `orphaned` instead.
- **DECL-14.** The client MUST NOT change or delete a cluster-owned object, or a garam-owned object of another record, on any change.
- **DECL-15.** A client configured to report only applies nothing and deletes nothing, and still reports.
- **DECL-16.** A client loses a tombstone it has not carried out when it reads a full set, at a restart or after a 410 (DECL-6), and the object it names is then reported `orphaned`. The server tells that orphan from one it never asked to delete:
  - when it accepts a report (REP-5) naming a garam-owned object with `orphaned: true` and the `declarationId` of a declaration it has deleted on this record, it writes a `delete` change for that identifier again, with a generation past the last it wrote for it. It writes one such change per identifier per accepted report;
  - it writes none for an orphan whose declaration it never deleted, whether the declaration is live or was never placed on the record (REP-8), and none for an identifier whose deletion it no longer holds. Such an orphan stays reported and in place (DECL-13).

  The client needs no rule of its own: the re-sent tombstone is a `delete` change for the identifier, which DECL-13 has it carry out in the claimed namespaces, and the object's marker names the identifier.

- **DECL-17.** An answer MAY carry `trustPolicy`, the trusted signers of workspace plugins and images that the record's organization keeps for its clusters, in the form of the `spec` of the cluster-scoped `TrustPolicy` (`sandbox.garam.sh/v1alpha1`): `requireSignature`, `cosign` (`publicKeys`, `identities`, `trustedRoot`) and `notation` (`certificates`, `identities`). It holds keys, certificates and identities, all public, and no secret (DECL-8). It is a setting of the organization, not a declaration: it has no identifier or generation, and the latest answer carries the whole of it (release 0.11.0).
- **DECL-18.** A change MAY carry `traceparent`, the W3C `traceparent` of the request that wrote that revision of the declaration, as the server received or minted it (release 0.14.0). It is telemetry and not content, and a client uses it for nothing but parenting the spans it makes for the change, so that the trace of the request that wrote a declaration runs through the client's application of it. A server writes it on `apply` changes, in every full set and every change, and leaves it out where it kept none. It names a trace and a span and carries no message content, secret or token (DECL-8).
  - A server SHOULD carry it on every answer, the full set's pages and the changes' alike, where the organization keeps one, and MUST leave it out where the organization keeps none.
  - A client whose `trustPolicyAccess` is `write` (REP-13), and that does not report only (DECL-15), MUST make its cluster's `TrustPolicy` named `default` hold the latest one it received, creating it where the cluster holds none. Any other client MUST NOT write a `TrustPolicy`. An answer without the member changes nothing on the cluster: a client leaves the cluster's policy as it stands, so the organization's clearing its setting hands the policy back to the cluster's administrator.

- **DECL-19.** A change that applies carries `grn`, the GRN of the declared resource, `grn:<org>/iam/<kind, lower case>/<identifier>` with `<org>` its own record's organization (release 0.18.0). A Bot's `grn` is the Bot's GRN, and its identifier is the server's to give: where the organization names no Bot, the server draws it, and where the organization gave a declaration identifier, the identifier of `id` stays that declaration's alias and the `grn` is the one the Bot is known by. A client that reads `grn` MUST use it, in place of the GRN DECL-11 builds from `id`, as `bot.garam.sh/source` and as the Bot's GRN wherever it names the Bot to the server or to a gateway (CTOK-3). A client that reads a change without it, an earlier server's, builds the GRN from `id`, as DECL-11 says. It MUST refuse, reporting `invalid`, a `grn` of another kind or organization, or one that does not read as a GRN.
- **DECL-20.** An answer MAY carry `place`, what the server calls the record's organization (`organization`) and the record (`cluster`), each at most 256 characters, so that a client can tell its Bots where they are. A server leaves out a name it has none of, and a member never holds a secret, an address or an email (DECL-8). A client MUST treat each as display data a person wrote, and MUST NOT act on it. The latest answer carries the whole of it (release 0.19.0).
## Namespace claims

- **CLAIM-1.** A namespace's claim is a `coordination.k8s.io` Lease named `garam-connector-claim` in it. Its `holderIdentity` names one release of the client, as `<release-namespace>/<release-name>`, the identity the client is configured with. The claim is created and deleted by whatever installs the client: the connector chart renders it, so `helm uninstall` removes it. It has no duration and never expires.
- **CLAIM-2.** The client MUST NOT create, update or delete a claim. It acts in a watched namespace only while that namespace's claim exists and names its own release. In any other watched namespace, it applies nothing, deletes nothing and reports nothing, and lists the namespace as `claimedElsewhere`.
- **CLAIM-3.** The claim coordinates releases the cluster's administrator installed. It is not a security boundary. What keeps one record from changing or reporting another record's garam-owned objects is the record's GRN in their marker (DECL-11, DECL-14, REP-1).

## Connection tokens

`POST /cluster-connection/v1alpha1/connections/token`

The client is its cluster's token broker: the egress gateway (garamsh/sluice) asks it, by sluice's `sluice.token.v1.TokenBroker/IssueToken`, for a short-lived access token of an app connection the record's organization keeps at garam, for one workspace, and the client asks the server here (garam root ADR-0342 and ADR-0344, sluice ADR 0008). The server holds the connection's refresh token, which never leaves it. Release 0.15.0.

- **CTOK-1.** The request carries `connection`, the connection's name as the gateway asked for it, 1 to 253 visible ASCII characters; `bot`, the declaration identifier of the Bot whose workspace asks; `sandbox`, that workspace's Sandbox by `namespace`, `name` and `uid`; and `principal`, the Sandbox's annotation `sandbox.garam.sh/principal` as the gateway passed it, 1 to 1024 bytes of UTF-8 with no control character. It MAY carry `proofJwk`, the public half of the key the gateway made for this token: a JSON object of the members `kty` `EC`, `crv` `P-256`, and `x` and `y`, each 32 bytes in base64url without padding, and no other member (release 0.18.0, CTOK-7). The server answers a request that does not read so 400 `invalid_request`.
- **CTOK-2.** The client asks only for a workspace it made: a Sandbox, with the uid the gateway named, that its release made for a garam-owned Bot it applied from a declaration of its record it still holds (DECL-11), and that Bot's declaration identifier is `bot`. For any other it asks nothing and refuses the gateway itself. It decides nothing else of who may use a connection.
- **CTOK-3.** The server decides from its own records, and takes `principal` for nothing but a comparison. It refuses with 403 `connection_not_allowed` a request whose `bot` names no Bot placed on the record the token authenticates by a live declaration (AUTH-5 reads the same), or whose `principal` is not that Bot's GRN, the `grn` its declaration's change carried (DECL-19), `grn:<org>/iam/bot/<bot>` with `<org>` the record's organization where it carried none. It then answers 404 `connection_not_found` where the organization holds no connection of the name, 403 `connection_not_allowed` where the connection's allow list names neither that Bot nor every bot of the organization, and 409 `connection_unusable` where the connection must be connected again or was revoked. One answer covers each of the 403's causes, so a refusal tells a client nothing of the others. A server that ties a token to a run of the Bot refuses with 403 `bot.run_over` a token whose run has ended, and with 403 `bot.no_run` one that names no run where the record's client names them (release 0.21.0).
- **CTOK-4.** Otherwise the server answers 200 with `accessToken`, visible ASCII; `expiresAt`, after the time it answers; `hosts`, 1 to 256 destinations in the gateway's hosts grammar (sluice ADR 0007); and `header`, the `name` of the HTTP field the token goes in and the `scheme` put before it and a space, empty for none. A token due to expire within a minute is renewed with the provider first. A provider that cannot be reached is answered 503.
- **CTOK-5.** No side stores, logs or reports an access token. The client holds it only to answer the one gateway request it asked for. The server records each token it issues and each refusal with the record, the Bot, the Sandbox and the connection, and no token.
- **CTOK-6.** The client answers the gateway by the server's answer: a 200 whose members check as CTOK-4 says with the token; 403 with `PERMISSION_DENIED`; 404 with `NOT_FOUND`; 409 with `FAILED_PRECONDITION`; and any other answer, a 429, a 5xx and no answer among them, with `UNAVAILABLE`. A 401 is handled as AUTH-3 says. T-6 does not bind this route: the client answers the gateway at once rather than wait and send the request again, and the gateway asks again itself.
- **CTOK-7.** Where the request carries `proofJwk`, the server MAY bind the token to it, by `cnf.jkt` for a token it signs and by the same thumbprint, RFC 7638's SHA-256 of the key's members in order, for one it asks of a provider that binds. It then answers `tokenType` `DPoP`, and the client answers the gateway the same, so the gateway signs a proof with the key for each request it puts the token in (RFC 9449 §7.1). Where it does not bind, it answers `tokenType` `Bearer` or leaves the member out, which the client answers as `Bearer`. A client reads `tokenType` without case, and takes a value of neither as no answer (CTOK-4). The key is public and one the gateway holds the private half of in memory alone: the server and the client store it for nothing but the one answer.
- **CTOK-8.** The answer MAY carry `userAgentComment`, the text the gateway appends, in parentheses, to the `User-Agent` of each request it puts the token in, such as the bot and the owner it is made for: at most 256 bytes of visible ASCII with single spaces between them, and no parenthesis or backslash. The text is the server's and the client passes it on unread. A client takes an answer whose comment is not so as no answer (CTOK-4), since the gateway would refuse it and send nothing. A server that cannot write the comment within these bounds leaves it out, and does not shorten it.

## Reports

`POST /cluster-connection/v1alpha1/clusters/self/reports`

- **REP-1.** A report is the client's whole view, never a delta, but for its `usage` (REP-14). It carries:
  - `observedAt`, when the client observed the view;
  - `connector`, with its `version`, its `mode` (`apply` or `reportOnly`), the `namespaces` whose claim names its release, the watched namespaces it found `claimedElsewhere`, where it read them its cluster's `definitions` (REP-12), and its `trustPolicyAccess` with, where it read one, its cluster's `trustPolicy` (REP-13), and `hub` where it serves that tool to every Bot it applied (REP-17);
  - `declarations`, the outcome of each identifier the client last received: `applied`, `conflict`, `invalid`, `namespaceNotWatched` or `refused`, with the generation and a message;
  - `objects`, every own object (see Terms) of a declared kind in the namespaces whose claim names its release;
  - where the client takes its cluster's egress gateway's events, `usage`, the events no accepted report carried yet (REP-14);
  - where the client can list them, `routes`, every model and API route of its cluster, by name (REP-15);
  - where the client can read them, `capabilities`, what its cluster's sandbox implementation announces (REP-16);
  - where the client can tell them, `engines`, the engines its place runs (REP-18).
- **REP-2.** Each object carries `apiVersion`, `kind`, `namespace`, `name`, `uid`, `owner`, `generation` and `status`. A garam-owned object also carries its `declarationId` and `orphaned`. A cluster-owned object also carries its `spec`.
- **REP-3.** A report MUST NOT carry a Secret, a ConfigMap, or any object of a kind that is not declared. A secret is named only as DECL-8 names it.
- **REP-4.** The client MUST send a report within 10 seconds of a change it observed, and at least every 5 minutes. It MUST NOT send a report while an earlier one is unanswered, unless it has given that request up.
- **REP-5.** The server answers 204 to a report it accepts. It keeps the report it accepted last, whatever its `observedAt`: `observedAt` is the client's clock, which a replacement Pod may have set behind its predecessor's, and orders nothing. It records the time of every authenticated request as the record's `lastContactAt`.
- **REP-6.** A body over 4 MiB MAY be answered 413 `report_too_large`. The client then reports the error and goes on applying declarations. A client whose report, in the form REP-1 gives, would be over 4 MiB MUST send the degraded form instead: the same report with `objects` empty and `objectsOmitted` the number of own objects it left out, a whole number of 1 or more, and its `usage` and `routes` as they were. The server MUST accept a degraded report as it accepts any report, and MUST NOT take it as a statement that an object is absent; the objects it names none of are unknown, not gone. A server MUST refuse, with 400 `invalid_request`, a report that carries `objectsOmitted` with any object. A degraded report that is still over 4 MiB is answered and handled as the first sentence says.
- **REP-7.** A report is untrusted input. The server MUST refuse, with 400 `invalid_request`, a report carrying an object of a kind that is not declared, or a Secret or ConfigMap.
- **REP-8.** The server MUST ignore an outcome or an object that names a declaration identifier not placed on the reporting record. It records nothing of either.
- **REP-9.** The server MUST treat a cluster-owned object's `spec` and every `status` and `message` as display data. It never acts on them as a declaration, and it renders them only as text. REP-10 and REP-15 are the exceptions.

REP-10 and REP-11 are the requirements of release 0.2.0 (garam-bot ADR 0046), REP-12 of release 0.10.0, REP-13 of release 0.11.0, REP-14 of release 0.12.0, REP-15 of release 0.13.0, DECL-18 of release 0.14.0, CTOK-1 to CTOK-6 of release 0.15.0, REP-16 of release 0.16.0, and REG-9 and WID-1 to WID-5 of release 0.17.0, CTOK-7, CTOK-8 and DECL-19 of release 0.18.0, and DECL-20 and REP-17 of release 0.19.0, and REP-18 of release 0.22.0. Releases 0.20.0 and 0.21.0 add none.

Release 0.22.0 (bot ADR 0160, garam ADR-0526):

- **REP-18, an added member.** A report may carry `engines`. A server of 0.21.0 or earlier ignores it (T-4), and a server of 0.22.0 reads a report without it, a client of 0.21.0 or earlier's among them, as one from a place whose engines it does not know.

Release 0.21.0 (garam ADR-0481):

- **CTOK-3, two added codes.** A server of 0.21.0 that ties a token to a run of the Bot refuses with 403 `bot.run_over` or `bot.no_run`. A client of 0.20.0 or earlier acts on the status (T-5), and answers its gateway as for any other 403 (CTOK-6).

Release 0.20.0 (garam ADR-0442):

- **DECL-7, REP-7 and REP-12, two kinds in place of four.** The declared kinds are Bot and Workspace, as interface 1 removes WorkspaceClass and BotPool in its release 0.18.0. A client of 0.19.0 or earlier may still report an object of a removed kind, which a server of 0.20.0 refuses (REP-7), and a server of 0.19.0 or earlier may still send one, which a client of 0.20.0 reports as `invalid` (DECL-12). So a record's client moves to 0.20.0 before its server does.
- **DECL-7 and DECL-12, an earlier server's workspace class.** Interface 1's release 0.18.0 also removes a template's and a Workspace's `class`, and a server of 0.19.0 or earlier still writes both. While such a server may be in use, a client of 0.20.0 takes each of the two out of a declaration's object before it holds the object to interface 1's SCH-3, and applies and reports the rest as it does any other. It MAY write a value it took out where the cluster's installed definition still requires one. It still refuses every other field the schema does not name. This exception is for the change from 0.19.0 alone, and a later release removes it.

Release 0.19.0 (garam ADR-0386):

- **DECL-20, an added member.** An answer may carry `place`. A client of 0.18.0 or earlier ignores it (T-4), and a client of 0.19.0 reads an answer without it, an earlier server's, as naming neither.
- **REP-17, an added member.** A report may carry `connector.hub`. A server of 0.18.0 or earlier ignores it (T-4), and a server of 0.19.0 reads a report without it, an earlier client's, as one whose Bots are served `hub` only where they declare it.

Release 0.18.0 (garamsh/garam bot ADR 0107, garam ADR-0367):

- **CTOK-7 and CTOK-8, added members.** A request may carry `proofJwk`, and an answer `tokenType` and `userAgentComment`. A server of 0.17.0 or earlier ignores the first (T-4) and answers neither, which a client of 0.18.0 reads as a token bound to no key and no comment, and answers the gateway `Bearer`. A client of 0.17.0 or earlier sends no key and ignores the others, and a server of 0.18.0 then binds nothing.
- **DECL-19, an added member.** A change carries `grn`. A client of 0.17.0 or earlier ignores it (T-4) and builds a Bot's GRN from `id`, so it names a Bot whose identifier the server drew by a GRN the server does not hold; a server that draws identifiers MUST NOT place such a Bot on a record whose client it knows to be of 0.17.0 or earlier. A client of 0.18.0 reads a change without it as DECL-11 says.

Release 0.17.0 (garam-server ADR-0362 decision 8):

- **REG-9 and WID-1 to WID-5, an added member and an added route.** A registration may carry `workloadIdentity`, and a record replaces it at its own route. A server of 0.16.0 or earlier ignores the member (T-4) and answers the route 404 `not_found`, and holds no identity, so its bot-token exchange takes no workload proof. A client of 0.16.0 or earlier sends neither, and a server of 0.17.0 then holds no identity for its record and refuses its workload proof (WID-5).

Release 0.16.0 (garamsh/garam#3174, garam root ADR-0356):

- **REP-16, an added member.** A report may carry `capabilities`. A server of 0.15.0 or earlier ignores it (T-4), and a server of 0.16.0 reads a report without it, a client of 0.15.0 or earlier's among them, as one from a cluster whose capabilities it does not know, which it treats as the basic functions alone.

Release 0.15.0 (garamsh/garam#3120 and #3121, garam root ADR-0344):

- **CTOK-1 to CTOK-6, an added route.** A server of 0.14.0 or earlier answers the route 404 `not_found`, which a client of 0.15.0 answers the gateway as `NOT_FOUND`, so an app connection is unusable on such a server and nothing else changes. A client of 0.14.0 or earlier never asks.

Release 0.14.0 (garamsh/garam#3102, garam root ADR-0339):

- **DECL-18, an added member.** A change may carry `traceparent`. A client of 0.13.0 or earlier ignores it (T-4), and a client of 0.14.0 reads a change without it, a server of 0.13.0 or earlier's among them, as one whose request it cannot join.

Release 0.13.0 (garamsh/garam#2715, garam root ADR-0341, garam-bot-operator ADR 0120):

- **REP-15, an added member.** A report may carry `routes`. A server of 0.12.0 or earlier ignores it (T-4), and a server of 0.13.0 reads a report without it, a client of 0.12.0 or earlier's among them, as one from a cluster whose routes it does not know.

Release 0.12.0 (garamsh/garam#3103, garam-bot-operator ADR 0119):

- **REP-14, added members.** A report may carry `usage`, the egress gateway's usage and limit events the client took and no accepted report carried, and `usageDropped`. They are the one part of a report that is not the whole view (REP-1). A server of 0.11.0 or earlier ignores both (T-4), so its 204 drops the events: a client that sends `usage` to such a server loses them, and loses nothing else. A server of 0.12.0 reads a report without `usage`, a client of 0.11.0 or earlier's among them, as one that took no event.

Release 0.11.0 (garamsh/garam#3054, garam-bot-operator ADR 0116):

- **DECL-17 and REP-13, added members.** A declarations answer may carry the organization's `trustPolicy`, and a report `connector.trustPolicyAccess` and `connector.trustPolicy`. A client of 0.10.0 or earlier ignores the first (T-4) and writes no `TrustPolicy`; a server of 0.10.0 or earlier ignores the others, and a server of 0.11.0 reads a report without `trustPolicyAccess`, a client of 0.10.0 or earlier's among them, as `none`.

Release 0.10.0 (garamsh/garam#3083, garam-bot-operator ADR 0115):

- **REP-12, an added member.** A report may carry `connector.definitions.release`, the release of interface 1 its cluster's definitions carry. A server of 0.9.0 or earlier ignores the member (T-4), and a server of 0.10.0 reads a report without it, a client of 0.9.0 or earlier's among them, as one from a cluster whose release it does not know.

Release 0.9.0 (garamsh/garam#2997, root ADR-0326):

- **DECL-12 and REP-11, a breaking change before the first release.** The `reason` value `concurrentBotCap` and REP-11's verdict `False`, `ConcurrentBotCap` are removed: no plan caps the bots of a place. A server of 0.9.0 acts on a `refused` outcome that still carries `concurrentBotCap` as on one with no reason, as DECL-12 has it for a value it does not know, so a client of 0.7.0 or 0.8.0 still reaches it.

Release 0.8.0 (garamsh/garam#2276, #2277):

- **DECL-11, a breaking change before the first release.** The marker is interface 1's of release 0.14.0, naming the controller binding `garam`, with the declaration in `bot.garam.sh/source` and the record in `garam.sh/cluster`, where it was `bot.garam.sh/cluster`, `bot.garam.sh/declaration` and `bot.garam.sh/declaration-generation`. No client or server of an earlier release is installed, so neither form is read beside the other.

Release 0.7.0 (garamsh/garam#2744):

- **DECL-12, an added member.** A `refused` outcome may carry `reason`, and this release names `concurrentBotCap`: the place's plan admits no more concurrent bots for the organization. A server of 0.6.0 or earlier ignores the member and keeps the outcome as `refused`, so a client sends it to any server.
- **REP-11, an added verdict.** A bot with no `Available` condition whose declaration is `refused` for `concurrentBotCap` is `False`, reason `ConcurrentBotCap`, where it was `Unknown`, `NotReported`: the place said why it does not run the bot, so its availability is the place's word and not garam's want of one.

Release 0.6.0 (garamsh/garam#2723):

- **DECL-12, an added outcome.** `refused` joins `applied`, `conflict`, `invalid` and `namespaceNotWatched`: a client reports it for a change it declines for a reason of its place. A server of 0.5.0 or earlier answers a report carrying it 400 `invalid_request`, so a client sends it only to a server of 0.6.0 or later.

Release 0.5.0 (garam-bot#1217):

- **AUTH-5, a correction (see Compatibility).** AUTH-5 names the mint's refusals: 401 `invalid_token` for the actor token, 400 for the subject and the form. A server of 0.4.0 or earlier may answer a refused actor token 400 `invalid_request`, which a client reads as a refusal of the bot, so it never replaces an expired token on that answer.

Release 0.4.0 (garam-bot#1217):

- **REG-6, a correction (see Compatibility).** The record's GRN is of any `iam` type, where it was `iam/cluster` alone: garam answers `grn:<org>/iam/instance/<id>`, which the earlier pattern refused. A client of 0.3.0 or earlier that holds to `iam/cluster` cannot work with such a record. The marker such a client writes is interface 1's, which takes the GRN from its release 0.5.0.

Release 0.3.0 (garam-bot#1248, #1249, #1250):

- **DECL-16.** The server writes a `delete` again for an orphan of a declaration it deleted, so a tombstone the client lost is carried out. A client needs no change: it already deletes on a `delete` for an identifier whose object it holds (DECL-13).
- **ROT-3.** `predecessorRetiresAt` is the deadline the predecessor has: an earlier one from an earlier rotation is kept and answered, never moved later. A client that took it as 24 hours away reads a true time.
- **REP-5, a correction (see Compatibility).** The server keeps the report it accepted last, not the one with the latest `observedAt`. A server of 0.2.0 or earlier ignores a report whose `observedAt` is behind, so a client that depends on being kept after its Pod is replaced needs a server of 0.3.0.
- **REP-6, REP-4.** The degraded report: a client whose report would be over 4 MiB sends `objects` empty with `objectsOmitted`. A server of 0.2.0 or earlier ignores the member and takes the report as one with no objects. A client sends one report at a time.
- **T-6.** A client waits `Retry-After` up to 60 seconds.

- **REP-10.** A Bot object's `Available` condition (interface 1 STA-2) in a report is the client's statement of whether that bot can take a message. The server MAY read the condition's `status`, `reason` and `observedGeneration` to answer the bot's availability, and MUST NOT read them for anything else. It MUST take only the values STA-2 names, and acts on the `status` alone for a reason it does not know. The condition's `message` stays display data.
- **REP-11.** A client MAY send `connector.contactInterval`, a whole number of seconds from 30 to 300. A client that sends it MUST make an authenticated request at least that often while it runs. A server that answers availability MUST derive it from its own clock alone, in this order:
  - `Unknown`, reason `PlaceUnreachable`, once its clock is past `lastContactAt` (REP-5) by more than `contactInterval` plus 60 seconds, with a `contactInterval` of 300 seconds where the latest report sent none;
  - `Unknown`, reason `ReportStale`, once its clock is past the latest report's arrival by more than 360 seconds;
  - `Unknown`, reason `NotReported`, where the latest report holds no `Available` condition for the bot;
  - otherwise the reported condition's `status` and `reason`.

  A report's `observedAt` and a condition's `lastTransitionTime` are the client's clock. The server MUST NOT compare them with its own, nor an `observedAt` with another report's.

- **REP-12.** A client SHOULD send `connector.definitions.release`: the release of interface 1's `v1alpha1`, the version DECL-7 names, that its cluster's definitions carry. It reads it from the annotation `bot.garam.sh/spec-release.v1alpha1` of the CustomResourceDefinition of each declared kind (interface 1 VER-1), and sends the lower of the two. It MUST leave `definitions` out where it could not read both, or where one carries no such annotation or one that is not a release `<major>.<minor>.<patch>` of whole numbers. The connector's own `version` says nothing of this: whatever installs the definitions may install them apart from the client and never upgrade them.
  - A server MUST refuse, with 400 `invalid_request`, a report whose `definitions` carries no `release` or one that is not such a release.
  - A server MAY read the value to decide which fields of interface 1 it writes on this record, since a writer writes no field newer than the release the cluster's definitions carry (interface 1, §Versioning and compatibility). It MUST read a report that leaves `definitions` out as one from a cluster whose release it does not know, and MUST NOT read the value for anything else.

- **REP-13.** A client SHOULD send `connector.trustPolicyAccess`, the right its installer gave it on its cluster's `TrustPolicy` (DECL-17): `none`, `read` (read alone) or `write` (read, create and update). Where it is `read` or `write` and the cluster holds a `TrustPolicy` named `default`, the client SHOULD also send that policy's `spec` as `connector.trustPolicy`, as it read it, and MUST leave the member out otherwise.
  - A server MUST refuse, with 400 `invalid_request`, a report whose `trustPolicyAccess` is not one of the three, or that carries `trustPolicy` with an access of `none` or none sent.
  - A server MUST read a report without `trustPolicyAccess` as `none`. It MAY read the access to decide whether the organization's setting can reach this cluster, and to say so where the setting is shown. It MUST treat `trustPolicy` as display data (REP-9): the cluster's policy is its administrator's, shown as the policy in force, and never taken as the organization's setting.

- **REP-14.** A client MAY take its cluster's egress gateway's events (garamsh/sluice ADR 0006) and report them in `usage`. Each item is one CloudEvent the gateway sent, carrying its `id`, `source`, `type` and `time` as they came and, as `data`, the event's `data` with its workspace named as the Bot it runs:
  - `type` is `sh.garam.sluice.llm.usage`, a workspace's use of one model route for one model in one minute, or `sh.garam.sluice.llm.limit`, a request the gateway refused at one of the route's limits. These are the types of the gateway's release the client takes events from, as it names them.
  - `data` carries `declarationId`, the declaration identifier of the garam-owned Bot whose workspace the event names; `route`, the name of the model route (the gateway's secret) the request went through; and `model`. A usage event's `data` also carries `requests`, `inputTokens`, `outputTokens` and `refused`, whole numbers of 0 or more; a limit event's carries `limit`, `requestsPerMinute` or `tokensPerDay`, and `retryAfter`.
  - The client MUST send only an event whose workspace it resolved to a garam-owned Bot of its own record that it applied from a declaration it holds, and MUST NOT send an event it could not resolve. It MUST NOT send more than 1000 items in one report, oldest first.
  - Once the server answers 204 to a report, the client MUST NOT send again an event that report carried. After any other answer, or none, it sends those events again in a later report. An event it took is a change it observed (REP-4).
  - A client that holds events it has not yet sent MAY bound them, dropping the oldest. It then sends `usageDropped`, the number it dropped since the last report the server accepted, a whole number of 1 or more, and starts that count again at the 204.
  - A server MUST refuse, with 400 `invalid_request`, a report whose `usage` holds more than 1000 items, an item missing `id`, `source`, `type` or `time`, or an item of a type this rule names whose `data` is missing or misses `declarationId`, `route` or `model`, carries a count below 0, or names a `limit` this rule does not name. It MUST ignore an item of a type it does not know, and an item whose `declarationId` is not a Bot declaration placed on the reporting record (REP-8).
  - A server MUST keep an event of the record at most once by its `source` and `id`: an event it kept and receives again, in the same report or another, changes nothing. It MAY show the events, and MUST treat `route` and `model` as display data (REP-9).
- **REP-15.** A client SHOULD send `routes`: every model route its cluster's administrator registered, the cluster-scoped `ModelProvider` (`sandbox.garam.sh/v1alpha1`), where it can list them, and MUST leave the member out where it could not, so that a server tells a cluster with no route from one whose routes it does not know. Each item carries:
  - `name`, the route's name, the name an `EgressPolicy` names it by;
  - `hosts`, the provider's `spec.host`, as a list of one;
  - `llm`, with its `provider` and its `allowedModels` as the provider's spec names them. A server reads an item without it, as a client of a release before the `ModelProvider` sends for a route to another API, as no model route;
  - `ready`, the route's `Ready` condition: its `status`, `True`, `False` or `Unknown` where no condition is written yet, and its `reason` and `message` as the cluster wrote them.

  An item carries no key, nor where the key is kept: not the provider's `secretRef`. A route's key never leaves its cluster, and the client never reads it.
  - A server MUST refuse, with 400 `invalid_request`, a report whose `routes` holds more than 1000 items, an item whose `name` is not a DNS label of at most 63 characters or names the same route as another item, or an item whose `ready.status` is not one of the three.
  - A server MAY read an item's `name`, `llm` and `ready.status` to offer the route to the record's Bots as an account (interface 1's ACCT-1) and to check a Bot's model against the models it allows, and MUST NOT read them for anything else. It MUST NOT offer a route of a report that does not name it, nor one of another record. `hosts`, `reason` and `message` are display data (REP-9).

## Compatibility

- **REP-16.** A client SHOULD send `capabilities`: what its cluster's sandbox implementation announces, where it can read it, and MUST leave the member out where it could not, so that a server tells a cluster that announces nothing from one whose announcement it does not know. The announcement is the annotation `sandbox.garam.sh/capabilities` of the RuntimeClass the client places workspaces on, a comma-separated list of `<name>/v<N>` entries (the capabilities specification of [mica's lib/capabilityapi](https://github.com/garamsh/mica/tree/lib/capabilityapi/v1.0.0-rc.11/lib/capabilityapi), ANN-4).
- **REP-17.** A client that serves the tool `hub` to every Bot it applied from a declaration, whether or not the declaration names it, MUST send `connector.hub` true, and any other MUST NOT. A server MUST keep it, and reads it only to decide whether it names `hub` in the Bot declarations it writes for the record (release 0.19.0).
  - A name is lower-case kebab-case and a version a whole number from 1. The client sends each valid entry once as announced, one for each name and version, and drops an entry that is not valid, a name it does not know among those it keeps. An announcement of several versions of one name is sent as all of them. At most 100 entries.
  - A server MUST refuse, with 400 `invalid_request`, a report whose `capabilities` holds more than 100 entries, an entry that is not `<name>/v<N>` in that form, or an entry twice.
  - A server MUST ignore a name it does not know and a version of a known name it does not know. For a name it knows, it enables the highest version announced that it also knows, and for a capability that is not announced it offers no function that needs it: without `grow-disk` a workspace's disk is not grown, and without `suspend-memory` a workspace is suspended rather than paused. The names of version 1 are `node-api`, `suspend-memory`, `snapshot`, `template-restore`, `node-wake`, `plugins`, `display`, `grow-disk`, `egress`, `internet-egress`, `trust-policy` and `multi-container`.
  - Absent `capabilities`, a server offers the basic functions alone.
- **REP-18.** A client SHOULD send `engines`, one item for each engine its place runs, and MUST leave the member out where it cannot tell, so that a server tells a place that runs none from one whose engines it does not know. Each item carries `name`, the engine as `agent.harness` names it; `skills`, whether a bot on it can be given applied skills; and `routes`, where the engine does not run on every route of the cluster: the model routes it runs on, each by the `name` REP-15 reports and with the `models` of that route it runs. A client MUST list an engine only where it would make a bot's place for it, and from the same check that refuses one.
  - A server MUST refuse, with 400 `invalid_request`, a report whose `engines` holds more than 100 items, an item whose `name` is not of the form of openapi.yaml or names another item's engine, or a route that is not a DNS label of at most 63 characters, is named twice in one item, or lists more than 1000 models or an empty one.
  - A server MAY read the member to decide which engine it writes into a new declaration of the record, and to say whether a Bot of the record takes skills, and MUST NOT read it for anything else.
- **Within `v1alpha1`,** a release of either side MAY add an optional member, an error code or an outcome value. It MUST NOT remove or rename a member, or change what one means.
- **A correction is not a break.** A release MAY change what a member means where the earlier meaning could not be implemented correctly. Release notes name each such change. REP-5 is one: no conforming server could order reports by a client's clock across the replacement of a Pod, so it keeps the report it accepted last.
- **VER-1.** Each release has a number, `SpecRelease` in this package, from `0.1.0`, and the `api/` module's tag moves with every release.
- **A change that breaks the rule above is a new version at a new path,** `v1alpha2` or `v1`. A server serving the new version SHOULD keep serving the earlier one for 30 days.
- **A deprecated member** is marked so in this document with the date it is removed, and is removed only by a new version.
- **Interface 1 versions apart from this protocol.** A new version of interface 1 is carried by a new version of this protocol only if DECL-7's set of kinds changes. Release 0.20.0 is the one exception: garam ADR-0442 removes two kinds with both versions kept.

## Open questions

- Whether a cluster-owned bot gets a garam identity, and how.
- An explicit action to adopt or release an object, which changes its owner.
