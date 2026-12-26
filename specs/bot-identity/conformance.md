# Conformance

These are the checkable statements for each role in [spec.md](spec.md). IDs are stable. A statement that changes meaning gets a new ID, and a removed ID is not reused.

## Levels

Levels belong to apps ([spec.md Section 14](spec.md#14-app-levels)): 0 unaware, 1 records, 2 aware. Every role's checklist below is grouped by the app level that depends on it.

- An **app** conforms at level N when it passes every APP statement at level N and below.
- The **issuer, device, gateway, bot and external-service connection** have no level of their own. Each conforms when it passes every statement for its role at every level. Each app level relies on them.
- A first-party app conforms only at level 1 or 2.

## Issuer (ISS)

### Level 0

- **ISS-1.** A bot token is a JWT with `typ` `at+jwt`. Its `sub` equals the `sub` of a token the same issuer issues to the owner directly.
- **ISS-2.** `aud` is one JSON string, never an array.
- **ISS-3.** `exp` minus `iat` is at most 600 seconds.
- **ISS-4.** No refresh token is issued with a bot token.
- **ISS-5.** A token request asking for two audiences, or for an audience outside the bot's delegation limit, is refused.
- **ISS-6.** The issued scope is within the requested scope, the owner's authority and the delegation limit. A request that would leave an empty scope is refused.
- **ISS-7.** Withdrawn in 0.1.0. Replaced by ISS-34.
- **ISS-34.** On a desktop, a token request for a bot that was not declared by or permitted on the requesting device is refused.
- **ISS-8.** Every owner is a person or an organisation, a team being an organisation-type principal. A token's `sub` never names a device or a bot.
- **ISS-9.** Owner suspended: from that moment, every token request with that owner is refused on every device, and the owner's refresh tokens no longer work.
- **ISS-10.** Device disconnected: from that moment, every token request from that device is refused. The same owner's bots on another device still get tokens.
- **ISS-11.** Bot off: from that moment, every token request for that bot ID is refused, including a re-exchange of a token whose current actor is that bot. After the bot is switched on again, requests succeed.
- **ISS-12.** A desktop refresh token unused for 90 days no longer works.
- **ISS-13.** A desktop refresh token presented without proof of the device key is refused.
- **ISS-14.** Withdrawn in 0.1.0. Replaced by ISS-29.
- **ISS-29.** On a cluster, a broker request whose Sandbox UID and principal do not match the issuer's own record for that cluster is refused, even when the gateway's workload credential is valid.
- **ISS-15.** Withdrawn in 0.1.0. Replaced by ISS-30.
- **ISS-30.** On a cluster, a broker request whose workload credential is not that of a registered gateway of a registered cluster is refused. That covers an SVID that is not under the registered trust bundle, and a ServiceAccount token with an unregistered issuer or subject, a wrong audience or an expired `exp`.
- **ISS-16.** A bot ID matches `grn:<scope>/iam/bot/<value>`, and a device ID matches `grn:<scope>/iam/device/<value>`, per the grammar of spec Section 5. Neither contains the owner's name or email. Neither changes when the bot's owner changes, and a deleted ID is not issued again.
- **ISS-17.** The issuer shows each owner their devices and bots, with the state of each, and offers the three switches.
- **ISS-31.** A token whose owner is an organisation or a team is refused for an audience that is not recorded as level 2.
- **ISS-32.** A token request with no scope is refused. Every issued scope value is an action name of the audience.
- **ISS-33.** Withdrawn in 0.1.0. Replaced by ISS-35.
- **ISS-35.** For the same request, a token issued after the owner in the issuer's record of the bot has changed has the new owner as `sub`. The request does not name an owner.

### Level 1

- **ISS-18.** `act` has `iss` and `sub`. `act.sub` is the bot ID, and `act.iss` is the issuer that assigned it.
- **ISS-19.** `device` has `id`, `kind`, `attestation` and `managed`. `device.id` is the device the token was requested from.
- **ISS-20.** A re-exchange keeps `sub`, puts the new actor outermost and nests the previous `act`. It is refused when the result would have more than 4 `act` objects, or when the new actor is a bot of another owner.
- **ISS-21.** Each issued token has a matching exchange record with subject, actor, previous actor, device, audience, scope and both `jti` values.
- **ISS-27.** `client_id` equals `device.id`. On a cluster, tokens obtained through different node gateways of the same cluster have the same `client_id`.

### Level 2

- **ISS-22.** `cnf.jkt` equals the JWK SHA-256 thumbprint of the public key in the broker request, or in the bot assertion's `cnf.jwk`.
- **ISS-28.** A bot token has exactly one of `cnf.jkt` and `cnf.x5t#S256`. `cnf.x5t#S256` equals the SHA-256 hash of the DER encoding of the certificate in the broker request.
- **ISS-23.** A bot assertion with a `jti` that has already been used, an `exp` more than 60 seconds after `iat`, or a signature by a key other than the device key, is refused.
- **ISS-24.** `managed` is `true`, or `attestation` is other than `none`, only with a verified Attestation Result (carried as a Client Attestation) or a verified workload credential from a registered cluster.
- **ISS-25.** A bot whose delegation limit requires `managed` gets no token on a device whose `managed` is `false`.
- **ISS-26.** Token introspection, where offered, reports a token as inactive once any of the three switches covers it.

## Device (DEV)

### Level 0

- **DEV-1.** Withdrawn in 0.1.0. Replaced by DEV-10.
- **DEV-10.** A desktop has one key-bound login session of its own, with its own key. Two desktops of the same owner have different client IDs, device IDs and keys.
- **DEV-2.** The device key cannot be exported from the TPM, secure enclave or platform keychain.
- **DEV-3.** Withdrawn in 0.1.0. Replaced by DEV-9.
- **DEV-9.** The desktop refresh token is in no log, environment variable or workspace, and in no place a bot can read. It is stored in the platform keychain or TPM-backed storage (RECOMMENDED).
- **DEV-4.** No token issued to the owner, and no refresh token, is given to a bot or a workspace.
- **DEV-5.** Withdrawn in 0.1.0. Replaced by DEV-8.
- **DEV-8.** A cluster is registered once, with its attestation kind (`k8s-sa` or `spiffe`), what verifies its gateways' credentials (the ServiceAccount issuer keys and gateway ServiceAccounts, or the trust bundle and gateways' SPIFFE IDs) and its owning organisation. No owner secret is stored in the cluster. No bot has a SPIFFE ID.
- **DEV-6.** The daemon declares a bot automatically the first time it starts it, and later runs of that bot use the same bot ID.

### Level 1

- **DEV-7.** The bot assertion's `sub` is the bot ID of the socket the request came in on, whatever the bot sends.

## Gateway (GW)

### Level 0

- **GW-1.** Each bot reaches the gateway over its own channel. On a desktop, one bot cannot open another bot's socket. On a cluster, the gateway takes the Sandbox from the request's origin, not from anything the bot sends.
- **GW-2.** The gateway puts a token only into requests to hosts that both the broker answer and the workspace's egress policy allow.
- **GW-3.** The gateway keeps a token for at most 5 minutes, and never past its `exp`.
- **GW-4.** No token or private key appears in the workspace, a VM's memory or disk, a snapshot, a file, a log or an API answer.
- **GW-5.** When the workspace ends, the gateway drops its keys and tokens. A later request for the same bot in a new workspace uses a new key.
- **GW-6.** After a gateway restart, requests use new keys and newly obtained tokens.
- **GW-7.** A workspace resumed from a snapshot gets no token bound to a key that the gateway no longer holds.

### Level 1

- **GW-8.** A request into which the gateway puts a token, from an answer that has a User-Agent comment, carries that comment at the end of `User-Agent`. Requests into which it puts no token are unchanged.
- **GW-9.** A User-Agent comment that does not match the grammar of spec Section 16.2 is not appended.

### Level 2

- **GW-10.** The gateway generates a separate P-256 key for each (workspace, bot, connection), and sends only its public JWK.
- **GW-11.** For a `DPoP` answer, each request carries `Authorization: DPoP` and a DPoP proof signed by that key, with `htm`, `htu` and `ath`, and with `nonce` when the app asks for one.
- **GW-12.** For an `mTLS` answer, the gateway sends the token as a bearer token and makes the TLS connection to the app with a client certificate over its own key, whose SHA-256 thumbprint equals `cnf.x5t#S256`. It uses this only for a connection whose client cannot send DPoP proofs.

## Bot (BOT)

### Level 0

- **BOT-1.** The bot reaches connections only through its gateway. It holds no token, key, refresh token or owner credential.

### Level 1

- **BOT-2.** Where the workspace provides the commit hook, a commit the bot creates ends with exactly one `Acted-By: <bot-id>` trailer. Its author and committer are the owner, and there is no `Co-authored-by` for the bot.

## App (APP)

### Level 0

- **APP-1.** The app accepts a bot token whose `iss`, signature, `exp` and `aud` are valid, and decides by `sub` as for the owner's own token.
- **APP-2.** The app does not reject a token because it carries `act`, `device`, `cnf`, `bot_run` or another claim the app does not know.
- **APP-3.** The app refuses a token whose `aud` does not name it.
- **APP-4.** The app does not pass a received token to another system.

### Level 1

- **APP-5.** Every allowed action that the app audits records `sub`, `act.iss`, `act.sub` and `device.id`, and `bot_run` and nested `act` when present.
- **APP-6.** The app shows the action as done by the bot for the owner.
- **APP-7.** Where the app reports the current caller, the answer includes the actor.

### Level 2

- **APP-8.** An operation outside the token's `scope` is refused, even if the owner could do it.
- **APP-9.** A DPoP-bound token without a valid proof, or sent with the `Bearer` scheme, is refused.
- **APP-15.** A token whose `cnf` is `x5t#S256` is refused unless the TLS connection has a client certificate with that thumbprint. A token with no `cnf` is refused.
- **APP-10.** A token whose `aud` is an array, whose lifetime is more than 600 seconds, or that has more than 4 `act` objects, is refused.
- **APP-11.** Two tokens that differ only in a nested `act`, `bot_run` or `act.sub_profile` get the same decision.
- **APP-12.** Withdrawn in 0.1.0. Replaced by APP-17.
- **APP-17.** An AuthZEN request for a bot token has the owner's `subject`, unchanged, and `context.actor` as in spec Section 15. Without `act` there is no `context.actor`. Where the token has `device`, the request SHOULD have `context.device` as in Section 15.
- **APP-13.** No request is permitted with `context.actor` or `context.device` that would be denied without them.
- **APP-14.** Withdrawn in 0.1.0. Replaced by APP-16.
- **APP-16.** The app's Protected Resource Metadata has `dpop_bound_access_tokens_required` set to `true` where it requires DPoP, and `tls_client_certificate_bound_access_tokens` set to `true` where it accepts certificate-bound tokens.

## External services (EXT)

### Level 0

- **EXT-1.** The owner connects an external service once. A bot's request to it goes out with the owner's token for the service, put in by the gateway.
- **EXT-2.** The bot and its workspace never hold the service's access token, refresh token or other credential.
- **EXT-3.** A broker request for a connection outside the bot's delegation limit, or for a bot that is switched off, is refused.

### Level 1

- **EXT-4.** Requests that carry the owner's token for the service carry the User-Agent comment `(bot <bot-id>; owner <owner-id>)`.
- **EXT-5.** Where the service accepts key-value metadata on what the bot creates, the key `acted-by` holds the bot ID.
- **EXT-6.** When the owner's identifier has characters outside the set of spec Section 16.2, the issuer sends no User-Agent comment at all.
