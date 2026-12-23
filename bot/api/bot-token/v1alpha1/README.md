# Bot token v1alpha1

The normative specification of garam-bot's interface 6, the bot token, at version `v1alpha1`: the protocol by which a bot's process obtains its controller's token, the token the controller of the bot's controller binding issues it (interface 1's OWN-1), from the token server that binding names. The key words MUST, MUST NOT, SHOULD and MAY are used as RFC 2119 defines them. The schemas are `openapi.yaml` beside this file. The conformance tests are `conformance.md` beside this file.

## Contents
- Scope and implementations
- Transport
- The place's credential
- The proof
- The exchange
- The limit
- Renewal
- Secrets
- Versioning and compatibility
- Open questions

## Scope and implementations

- **The client is a bot's process, and the server is the token server its controller binding names** (ADR 0042, ADR 0051 decision 2). Every token a controller issues to a bot is bound to a key the bot's process makes and holds. The server holds the place's identity at the controller and obtains the token from it by a delegation exchange (EXCH-1). The process holds the key and signs a DPoP proof with it for the server. The server verifies the proof (PROOF-2), and asks the controller for a token bound to that key, which only the process's key proves.
- **The server never holds the client's key, and the client never holds the place's.** The server is shown the key's public part alone and the controller is shown the same key as the token's confirmation, and the place's own token never reaches the client.
- **What the protocol carries:** one call, which answers the controller's token for the bot the place's credential names, bound to the key that signed the proof.
- **A host of Bots.** A host, interface 9's client, runs a part for each Bot its place assigns it (ADR 0047 decision 6). Each part makes this call for its bot under the host's credential, naming its bot in the `Garam-Bot` header (BOT-3).

The package's constants are the schema's names: the path, the headers, `Garam-Bot` among them, and the error codes.

| Implementation | Place | State |
|---|---|---|
| `reference` | none: it issues its own place credentials, holds its bots in memory and mints its own tokens | the reference implementation, built, passing the server suite |
| `operator/cmd/connector`, garam's connector | a user's cluster (`operator/docs/architecture/connector.md`) | first production implementation, built, serving the binding `garam`; passing the server suite, checked by `make -C operator conformance-bot-token`, which skips the cases of a host; it serves no host of Bots (BOT-3) until `garam-bot#1357` |
| garam's host connector, in garam's repository | a PC (ADR 0039) | removed by garam ADR-0331 (garam#3017); no PC serves interface 6 |

## Transport

- **T-1.** The server MUST serve HTTPS, TLS 1.3 at least, and the client MUST verify the server's certificate against the trust the place gives it, and nothing else. The client MUST read that trust again when it changes, because the server makes and replaces its own certificate.
- **T-2.** The one call is `POST /bot-token/v1alpha1/token`, `TokenPath`, with no body. Answers are JSON. Both sides MUST ignore a member they do not know.
- **T-3.** Every refusal is `ErrorBody`, `{"error": <code>, "error_description": <text>}`, with RFC 6749's member names, and its code is one of `Code`'s. A client acts on the HTTP status when it does not know the code. A failure of the server's own, a panic among them, is answered 503 `temporarily_unavailable`, never with a code outside `Code`'s.

| Status | Code | Meaning |
|---|---|---|
| 200 | — | `Token`: the controller's delegated token for the bot, bound to the proof's key, living 10 minutes at most |
| 400 | `use_dpop_nonce` | Sign the proof again with the nonce in `DPoP-Nonce`, for the URL in `htu` (NONCE-1) |
| 400 | `invalid_dpop_proof` | the server refused the proof: it is not valid for this call (PROOF-2) |
| 401 | `invalid_credential` | The place's credential is missing, does not verify, has expired, names another audience or more than one, lives longer than an hour, is not bound to the bot's running workload, was issued before the server began to keep its pins, or obtained a token for another key (CRED-2, CRED-3) |
| 403 | `unknown_bot` | The credential names no bot the place runs of the server's controller binding, or a host's request names in `Garam-Bot` no bot the place assigned the host (BOT-1, BOT-3) |
| 403 | `refused` | the controller refused the bot its token (BOT-2) |
| 429 | `temporarily_unavailable` | The bot's limit, or the controller's, is reached: try again after `Retry-After` (LIMIT-1, REN-3) |
| 503 | `temporarily_unavailable` | the controller or the server cannot answer now: try again after `Retry-After` where it is given (BOT-2, REN-3) |

## The place's credential

- **CRED-1.** Every request MUST carry `Authorization: Bearer <credential>`, where the credential is one the place issues to the bot's process and that names the bot, or one it issues to a host instance and that names the host (BOT-3). An `Authorization` header without the `Bearer ` scheme carries no credential. The client MUST read it again for each request, because the place replaces it. At a cluster it is a projected ServiceAccount token (`operator/docs/architecture/connector.md`).
- **CRED-2.** The server MUST verify the credential before it reads anything else of the request, and answer one that is missing or does not verify, has expired, or names another audience than the server's or the server's with any other, with 401 `invalid_credential`. A credential's `aud` is exactly the server's one audience.
  - **Its life.** A credential whose life, `exp` - `iat`, is more than one hour, or that carries no `iat`, MUST be answered the same. The place issues credentials far shorter, so a long one was issued outside the place's course.
  - **Its workload.** Where the place's credential names the workload instance it was issued to, the server MUST answer it the same unless that instance exists as named, runs the bot, and runs under the bot's identity at the place. At a cluster the instance is a Pod, by name and UID, in the bot's namespace: the Pod of the StatefulSet the bot controls, under the bot's ServiceAccount.
- **CRED-3.** A credential that obtained a token is pinned to the key of that token's proof: the server MUST answer every later request carrying it under another key with 401 `invalid_credential`, and MUST answer one under the same key as before, with a token of its own, while the credential lives, so a process renews with the credential the place keeps fresh. A host's credential is pinned for each bot apart: it pins the first key that obtained a token for a bot, and obtains a token for each other bot under that bot's own key. A credential is pinned only by a 200, and of requests carrying the same credential at once under different keys, at most one is answered 200. So a credential read in transit or from a log after its first use obtains nothing: it needs the key. A credential taken before its first use obtains a token bound to the taker's key, and its rightful process's next request is refused, which shows the theft. A pin is dropped only by a credential of a runtime container whose id is known and new: a container that is not running, or whose id is unknown, drops none and keeps the pin it has, and one pinned with no id takes the first id its key is seen in. Nor does the id of a container that started no later than the pinned one drop it, as a late read names. A credential of a Pod that is being deleted is refused. A credential is one credential however its text is encoded.
  - **Across a restart.** A server that holds its pins in memory MUST answer a credential issued before it started with 401 `invalid_credential`, because the key a credential obtained a token for before the restart is no longer held. The place MUST run one such server at a time, so no two hold different pins. A server MAY keep its pins across restarts instead, and then takes the credentials issued since it began to keep them. It MUST write a pin before it answers the token, MUST answer 503 `temporarily_unavailable` and no token where it cannot read or write the pins, and MUST let no write undo a pin another server made. A process that finds its credential refused reads the credential file again for each request (CRED-1), and obtains a token with the credential the place issued after the restart.
  - **A restarted workload.** Where the place's credential names the workload instance it was issued to, a restart of that instance in place is a new instance, whose process makes a key of its own: the server MUST read the instance again and, where it restarted since the pin, drop the pin, so the new process pins its own key. At a cluster the instance is the Pod's `runtime` container, by its `containerID`, and the credential the kubelet keeps in the Pod is the same until it renews it.

## The proof

- **KEY-1.** The client MUST make an ES256 key when its process starts, and MUST NOT write the private key to a file, send it or give it to another process. A new process makes a new key, and so obtains a new token.
- **PROOF-1.** The request carries in `DPoP` one proof the client signed with that key, as RFC 9449 defines: a compact JWS with `typ` `dpop+jwt`, `alg` `ES256` and `jwk` the public key, and claims `htm` `POST`, `htu` the URL the server answered in `htu`, `iat`, a fresh `jti`, and `nonce` the one the server answered in `DPoP-Nonce`.
- **PROOF-2.** The server MUST verify the proof itself and MUST NOT sign one or send it to the controller. It MUST refuse with 400 `invalid_dpop_proof`, without asking the controller, a request with more than one proof, and a proof that is not an ES256 compact JWS with `typ` `dpop+jwt` and a public `jwk` it verifies by, whose `htm` is not `POST`, whose `htu` is not the URL the server answered in `htu`, whose `iat` is more than a minute from the server's clock, that has no `jti` or whose `jti` the server took within the last two minutes. The server takes the `jti` only of a proof it answers a token for or refuses after the nonce, so a proof answered `use_dpop_nonce` is not spent.
- **NONCE-1.** The server issues the nonce itself and holds no other. A request with no proof, or with a proof that is otherwise valid but carries no nonce the server holds, MUST be answered 400 `use_dpop_nonce` with `htu`, the URL of the server's own `TokenPath` as the process reached it, in the body, and the current nonce in `DPoP-Nonce`; so a client needs one request before the one that obtains a token. A nonce is accepted for at least five minutes after it was answered. The client signs once more with the nonce answered, and MUST NOT retry `use_dpop_nonce` more than twice in a row without a pause.

## The exchange

- **BOT-1.** The server MUST answer 403 `unknown_bot`, without asking the controller, a credential that names no bot the place runs of the server's controller binding: a bot the place does not hold, one declared at the place (`cluster`) or by another binding's controller, or one another place's record applied.
  - **What the server trusts.** It MUST resolve the bot, and its declaration, from what the place itself applied, and MUST NOT take them from a mark on the bot that another writer at the place can set. So a bot marked as the controller's by hand, one a moved declaration left behind, one whose declaration was deleted, and one made in place of the bot the place applied are each unknown.
- **BOT-3.** A host's request MUST name its bot in one `Garam-Bot` header, the bot's name in the host's namespace.
  - **A host's request.** The server MUST resolve the host, its namespace and the Bots the place assigned it from the credential and what the place runs, as interface 9's HOST-1 does, never from the request. It MUST answer 403 `unknown_bot`, without asking the controller, a request that names no bot, names one the place did not assign the host, or gives the header more than once. A bot it names is then held to BOT-1 as a single bot's credential is.
  - **A single bot's request.** A request under a single bot's credential MAY carry the header, and the server MUST answer it 403 `unknown_bot` where the header names another bot than the credential's or is given more than once. The header never widens what a credential reaches.
  - **A host is one trust boundary.** Bots hosted in one instance share a trust boundary, since every part of a host holds the host's credential, so Shared Bots of one pool can act for each other through their host. A user who wants a bot isolated declares it Dedicated, which runs it as a host of one under its own ServiceAccount (ADR 0047 decision 7).
- **EXCH-1.** For a bot of its binding, the server MUST obtain the bot's delegated token from the controller by the controller's delegation exchange, with the public key of the verified proof as the confirmation `cnf` of the token asked for, and with nothing of the client's but that key.
  - **What the server checks of the answer.** It MUST answer 503 `temporarily_unavailable`, and give the client nothing, for an answer whose lifetime is more than 600 seconds, whose type is not `DPoP`, whose `cnf.jkt` is not the RFC 7638 thumbprint of the proof's key, or whose actor `act.sub` is not the bot it asked for.
  - **What it asks for.** The token's audience is the controller's own identifier, and its scope is the action of the mailbox, chat, room and presence routes the process calls.
  - **What the client does with the token.** It presents it to garam's own routes, under the `DPoP` scheme with a proof it signs for each request that names the token by `ath`, and to nothing else: it exchanges it for no other audience and writes it nowhere, a workspace's file included (bot ADR 0108). A token for a service in a workspace is the egress gateway's, which the place's token broker obtains for the gateway's key. The token is a JWT the controller issued, and the client reads none of it.
  - *Note (non-normative).* garam's connector makes garam's delegation exchange (RFC 8693, garam-server ADR 0362): the cluster's own access token as `subject_token`, an assertion the connector signs as the cluster for the bot, carrying the process's key as `cnf.jwk`, as `actor_token`, the workload proof as `client_assertion`, the issuer's identifier as `audience` and `iam:message.send` as `scope`. The token's `sub` is the person the bot acts for and its `act.sub` the bot's GRN.
- **BOT-2.** The controller's answers are mapped so:
  - the controller's refusal of the bot, any 4xx other than 401 and 429, MUST be answered 403 `refused`.
  - the controller's 429 MUST be answered 429.
  - the controller's 401 refuses the server's own token. The server MUST obtain a fresh token of its own and ask once more. A second 401 MUST be answered 503.
  - Any other answer of the controller, a 5xx, no answer, or an answer EXCH-1 refuses MUST be answered 503 `temporarily_unavailable`, never `refused`: they are the controller's or the server's to cure, not the bot's.
- **TOK-1.** The server MUST answer the controller's token as `Token`, with its `access_token`, `token_type` (`DPoP`) and `expires_in`, which is 600 or less, and MUST NOT keep it once answered.

## The limit

- **LIMIT-1.** The server MUST limit, for each bot, a host's each bot among them, the tokens it asks the controller for, and answer a request past the limit 429 `temporarily_unavailable` with `Retry-After`, without asking the controller. A request answered without asking the controller takes nothing from a limit, and no bot's requests take from another bot's. The limit is the server's to choose, and MUST leave a process room for its renewals, each of which asks once: the nonce is the server's own, so asking for it asks the controller nothing.

## Renewal

- **REN-1.** The client MUST obtain a new token before two thirds of the current one's `expires_in` have passed, and at once when the controller refuses the current one with 401. It MUST keep using the current token while it lives until a new one is answered, and MUST NOT use it once `expires_in` has passed or the controller refused it.
- **REN-2.** A client whose request failed MUST wait before the next: from 1 second, doubling to 60 seconds, reset by a 200. A 401 `invalid_credential` is waited out the same way, because the place replaces a credential another key obtained a token for, or one issued before the server began to keep its pins, with a fresh one in its own time.
- **REN-3.** A 429 or 503 carrying `Retry-After` MUST be waited at least that long, at most 60 seconds.

## Secrets

- **SEC-1.** Neither side may write a token, a proof or a credential to a log, a metric, an event, a status, a file or a refusal: each MUST NOT. The client holds its token in memory only, and the server holds none past its answer.

## Versioning and compatibility

- **A release of `v1alpha1` may add** a member of an answer, an error code, or a header the server reads where it is optional. A client ignores an answer member it does not know (T-2), and acts on the status of a code it does not know (T-3).
- **A new version is required** to remove or rename anything, change the path, make a request header required, or change what a status means or when a credential is pinned. A new version is served at a new path, beside the earlier one while clients move.
- **A new requirement of the server** that no conforming client relies on, a tightening, is a release. Release 0.2.0 is one: CRED-2 refuses a credential whose `aud` names the server's own audience with another. A Kubernetes TokenRequest asked for the server's audience alone gives exactly that, so no conforming client relies on a credential of several. Release 0.3.0 adds `Garam-Bot` (BOT-3): the header is required only with a host's credential, which no earlier client holds, and a single bot's request without it is answered as before. Release 0.4.0 changes the conformance suite alone: a fixture may answer `cannotModel` to a subcommand it cannot do at its place, and the case that asked skips (`conformance.md` §The fixture). Release 0.5.0 names the bot's controller where earlier releases named garam (ADR 0051 decision 3, ADR 0101): a bot of a binding, the controller's token and its answers. No wire value changes, garam's connector meets it as it met 0.4.0, and the fixture's `bot` takes `--owner <binding>` where it took `garam`. Release 0.6.0 moves the proof's verification from the controller to the server and the token to the controller's delegation (bot ADR 0108): `htu` and the nonce are the server's own, the server takes the `jti`, the token lives 600 seconds at most, and the server checks the answer. A client of 0.5.0 signs the `htu` it is answered and the nonce it is given, so it meets 0.6.0 without a change, and renews at two thirds of a shorter life.
  Release 0.7.0 lets a server keep its pins across a restart (garam operator ADR 0131). One that holds them in memory answers as before, and no client changes.
- **VER-1.** Each release has a number, `SpecRelease` in this package, from `0.1.0`, and the `api/` module's tag moves with every release.
- **A deprecated element** is marked so here and in its Go doc comment, stays in its version, and is removed only by a new version.
- **The first stable version, `v1`,** needs two production implementations passing the suite: the cluster connector and the daemon.

## Open questions

- **A credential at a PC.** The credential is the daemon's place credential of its host child (interface 12's CRED-2, ADR 0042), which names no bot, so a request names it in `Garam-Bot` (BOT-3). No server at a mvmd host verifies one yet.
