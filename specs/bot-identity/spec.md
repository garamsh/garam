# Bot identity

Version 0.1.0, Draft. See [README.md](README.md) for status and [CHANGELOG.md](CHANGELOG.md) for changes. Sources are in [references.md](references.md).

## 1. Introduction

A bot is software that acts for someone. This spec says how a bot gets a token, what is in the token, how the bot is stopped, and what an app that receives the token does with it.

The model is delegation. A bot has no authority of its own. It acts for its owner, and only within the owner's authority, narrowed for the task. An app that knows nothing of bots sees the owner and works unchanged. An app that knows about bots can see which bot of which owner is acting, from which device, and can use that in its decisions.

Three parties appear in every token:

- the **owner**, a person or an organisation (a team is an organisation-type principal), who is the token's `sub`;
- the **bot**, which acts, and is the token's `act`;
- the **device**, a desktop or a cluster where the bot runs, which authenticates once and obtains tokens for its bots. The token records the device for audit and policy. The device is never the token's `sub`.

The spec is assembled from existing standards: OAuth 2.0 Token Exchange and its `act` claim, JWT access tokens, DPoP, mutual-TLS certificate-bound tokens, resource indicators, SPIFFE and Kubernetes workload identity, the RATS architecture and the AuthZEN Authorization API. [Section 18](#18-defined-here-vs-left-to-the-standards) lists what this spec adds to them.

### 1.1 Notational conventions

The key words "MUST", "MUST NOT", "REQUIRED", "SHALL", "SHALL NOT", "SHOULD", "SHOULD NOT", "RECOMMENDED", "NOT RECOMMENDED", "MAY", and "OPTIONAL" in this document are to be interpreted as described in BCP 14 [RFC2119] [RFC8174] when, and only when, they appear in all capitals, as shown here.

Grammar is ABNF [RFC5234]. JSON examples are not normative.

### 1.2 Out of scope

- How a person proves who they are to the issuer. This spec covers only what happens after they do.
- Identities for jobs that act for no one, such as a server calling another server. Those are workloads, not bots.
- The policy language an app uses.
- A bot misled into misusing authority it legitimately holds ([Section 17.11](#1711-a-misled-bot)).

## 2. Terms

- **Principal**: an entity the issuer can name in a token's `sub`.
- **Owner**: the principal a bot acts for. It is a person or an organisation. A team is an organisation-type principal, and the issuer MAY give it its own type, so `sub` may be a person, an organisation or a team. Every bot has exactly one owner at a time.
- **Bot**: an actor declared under an owner. It has no account, password, key or token of its own.
- **Device**: a place where bots run that has authenticated to the issuer once. It has a device ID, a non-exportable key and a kind ([Section 6](#6-devices)). Desktops and clusters are devices. A desktop is a key-bound login session of its owner, which is not necessarily a new client registration ([Section 6.4](#64-registering-a-desktop)).
- **Daemon**: the per-desktop process that is the desktop's device. It is part of the desktop app, which is the app that launches bots on a desktop and in which the owner logs in. The daemon holds the device's login session, declares bots and is the desktop's gateway.
- **Gateway**: the component on a device that holds a key for each bot, obtains tokens for that bot from a broker, and puts them into the bot's outgoing requests. On a desktop the daemon is the gateway. On a cluster the gateway runs on each node.
- **Workspace**: the isolated environment one bot runs in. On a cluster it is a Sandbox [SANDBOX-CAP]. On a desktop it is whatever the daemon starts the bot in. A workspace has an ID that is unique on its device.
- **Issuer**: the OAuth 2.0 authorization server that knows owners, devices and bots, issues bot tokens, and runs the switches. It is the token exchange endpoint (an STS in [RFC8693] terms).
- **Broker**: the component a gateway asks for a token ([Section 10.2](#102-broker-request-and-answer)). On a cluster the broker is part of the issuer's side. On a desktop the daemon is the broker, and it asks the issuer by token exchange.
- **Connection**: a named target a bot may reach through the gateway. It is either an app that accepts bot tokens, or an external service the owner has connected.
- **Delegation limit**: the connections, audiences, scopes and device conditions a bot may ever receive. The issuer records it for each bot.
- **Bot token**: an access token whose `sub` is the owner and whose `act` is the bot ([Section 7](#7-bot-token)).
- **App** or **resource server**: a system that accepts bot tokens. An app is at level 0, 1 or 2 ([Section 14](#14-app-levels)).
- **External service**: a system that does not accept the issuer's tokens at all, such as a public code host or mail provider ([Section 16](#16-external-services)).

## 3. Roles

| Role | Does | Conformance |
|---|---|---|
| Issuer, with its broker | Records owners, devices and bots. Issues bot tokens. Runs the switches. Shows owners their bots and devices. | [ISS](conformance.md#issuer-iss) |
| Device | Registers once. On a desktop, the daemon also holds the owner's refresh token and declares bots. | [DEV](conformance.md#device-dev) |
| Gateway | Holds one key for each bot. Obtains tokens, puts them into requests, and marks them. | [GW](conformance.md#gateway-gw) |
| Bot | Works through the gateway, and holds no credential. | [BOT](conformance.md#bot-bot) |
| App | Validates bot tokens and acts on them at its level. | [APP](conformance.md#app-app) |
| External-service connection | Lets a bot use the owner's connection to an external service, and marks what it does. | [EXT](conformance.md#external-services-ext) |

## 4. Authority

### 4.1 Delegation

A bot acts only within its owner's authority. For a request, its effective authority is the intersection of:

1. what the owner is allowed to do,
2. the bot's delegation limit, and
3. the scope and audience of the bot token.

The issuer MUST NOT issue a bot token that grants anything outside the first two. An app that makes its own decisions MUST NOT grant a bot anything the owner would not be granted for the same request.

### 4.2 Owners

The owner is a person or an organisation. A team is an organisation-type principal. A device is never an owner, and neither is a bot.

A bot that needs more authority than one person has MUST be owned by an organisation. It MUST NOT be given authority beyond its owner's by any other means.

A token whose owner is an organisation or a team MUST be issued only for an audience that is an app at level 2 ([Section 14](#14-app-levels)). An app below level 2 decides by `sub` alone, so it would give the bot the whole organisation's authority. The issuer records the level of each audience, as the app's operator states it. Tokens whose owner is a person MAY go to apps at any level.

The owner exists for accountability and control. The issuer MUST show each bot's owner to people who can see the bot. The owner MUST be able to switch the bot off ([Section 13](#13-switches)). For an organisation, this means the people the issuer allows to act for the organisation.

A bot's owner MAY change, for example when a person hands a bot over to their organisation. The bot ID stays the same ([Section 5.3](#53-rules-for-both)). Tokens issued before the change keep the old owner as `sub` until they expire.

## 5. Identifiers

Bots and devices are named by GRNs (garam Resource Names).

### 5.1 Bot ID

```
bot-id     = "grn:" grn-scope "/iam/bot/" grn-value
```

Example: `grn:acme/iam/bot/0193f1d4-7c4e-7b2a-9d61-3f0c2a8e5b17`.

### 5.2 Device ID

```
device-id  = "grn:" grn-scope "/iam/device/" grn-value
grn-scope  = 1*grn-char          ; assigned by the issuer, see Section 5.3
grn-value  = 1*grn-char          ; opaque, unique
grn-char   = ALPHA / DIGIT / "-" / "." / "_" / "~" / ":" / "@" / "+" / "="
```

Example: `grn:acme/iam/device/0193f1d2-0a7b-7f11-8c3d-5e6f7a8b9c0d`.

### 5.3 Rules for both

1. The issuer assigns the ID when the bot is declared or the device registers. Nobody else chooses it.
2. An ID is at most 255 characters long.
3. `grn-value` is opaque. It MUST NOT contain or be derived from a name, an email address, a host name or any other personal or descriptive data. A UUID [RFC9562] is RECOMMENDED. Version 7 is RECOMMENDED, and version 4 MAY be used. A bot ID is never a meaningful name. A name that an organisation gives a bot is a separate display alias attribute of the bot's record, and it MUST NOT be used as, or inside, `grn-value`.
4. `grn-scope` is assigned by the issuer. It is the slug of the organisation that owns the bot or device, and `root` for a personal bot or device outside any organisation. It MUST NOT name a person. It is fixed when the ID is assigned and MUST NOT change when the owner changes, so after a hand-over it can differ from the new owner's slug. Apps and gateways MUST NOT parse it or give it meaning.
5. An ID never changes and is never reassigned, not even after the bot or device is deleted.
6. An ID is unique within its issuer. In a token, the canonical actor identifier is the pair (`act.iss`, `act.sub`), as in [I-D.ietf-oauth-actor-profile] Section 3.4.
7. IDs are compared as exact, case-sensitive strings.
8. A run of a bot, such as a session or a process, is not a bot. A new run uses the same bot ID.

The grammar admits no whitespace, parentheses or backslashes, so an ID can be placed in an HTTP comment or a commit trailer without escaping.

## 6. Devices

A device authenticates once and then obtains tokens for the bots that run on it. Each device has:

- a **device ID** ([Section 5.2](#52-device-id));
- a **device key**: a non-exportable key unique to the device ([Section 6.2](#62-device-key));
- a **kind** ([Section 6.1](#61-device-kinds));
- an **attestation** kind, `none` until something stronger is used ([Section 6.3](#63-device-attestation));
- the **owner** that registered it. The owner is a person for a personal desktop, and an organisation for a managed desktop or a cluster.

### 6.1 Device kinds

The kind is an open value, not a closed list. The values defined so far are:

| Kind | Meaning | Defined in |
|---|---|---|
| `desktop` | A personal computer with a daemon | This version |
| `cluster` | A Kubernetes cluster whose nodes run a gateway | This version |

Values expected later include `phone`, `ci-runner` and `browser`. A new value is added to this table by a minor version of this spec. A value used before it is in this table MUST be a collision-resistant name under a domain its author controls, such as `com.example.kiosk`. Recipients MUST accept unknown kinds, and MUST NOT grant anything because of a kind they do not know.

### 6.2 Device key

The device key MUST be non-exportable and unique to the device.

- **Desktop**: an asymmetric key that the daemon generates in a TPM, a secure enclave or the platform keychain. The private key never leaves it.
- **Cluster**: the cluster's workload identity. Each node gateway holds a workload credential, and its private key never leaves the node or the cluster's own control plane. The cluster registers what verifies those credentials, not a single key: either a SPIFFE trust bundle for X.509-SVIDs or JWT-SVIDs [SPIFFE-ID], or the public keys of the cluster's Kubernetes ServiceAccount token issuer [K8S-SA]. The install chooses ([Section 6.3](#63-device-attestation)).

### 6.3 Device attestation

Device attestation tells the issuer facts about a device that the device cannot simply claim, such as whether its key is in hardware or whether it is managed. It is a slot with pluggable kinds:

| Attestation kind | Evidence and appraisal | Defined in |
|---|---|---|
| `none` | No evidence. The issuer knows only that the device holds its key. | This version |
| `tpm` | A TPM quote, and a key attested by the TPM | Slot defined; profile in a later version |
| `spiffe` | The SPIFFE implementation's node attestation. The SVID itself is the attestation result. | This version, for `cluster` |
| `k8s-sa` | A Kubernetes projected ServiceAccount token, verified by OIDC federation with the cluster's ServiceAccount issuer [K8S-SA] [K8S-SA-DISCOVERY]. The verified token is the attestation result. | This version, for `cluster` |
| `cloud-instance` | A cloud provider's signed instance identity document | Slot defined; profile in a later version |

The attestation kind is also an open value, with the same rules as device kinds ([Section 6.1](#61-device-kinds)).

**Model.** Attestation follows the RATS architecture [RFC9334]. The device is the Attester and produces Evidence. A Verifier appraises the Evidence and produces Attestation Results. The issuer is the Relying Party: it consumes Attestation Results, never raw Evidence. Evidence formats, such as a TPM quote or an EAT [RFC9711], are the business of the Verifier and of the profile for each attestation kind.

**Carrying attestation results.** When the attestation kind is not `none`, `spiffe` or `k8s-sa`, the device presents its Attestation Result to the issuer as a Client Attestation JWT, with proof of possession, as defined by [I-D.ietf-oauth-attestation-based-client-auth]. The Client Attester of that draft is the RATS Verifier. The `cnf` key of the Client Attestation is the device key. The device presents the attestation at registration and on every token request. For `spiffe` and `k8s-sa`, the workload credential already carries the result, and nothing else is sent.

We follow that draft because:

- it is an OAuth working group document that has reached working group consensus;
- it binds the attestation to a key the client holds, which matches the device key;
- it keeps the Verifier apart from the authorization server, which is the RATS split;
- it lets the attestation be an extra security signal alongside ordinary client authentication, which is how this spec uses it.

It is still a draft. This version pins revision -12 and will follow later revisions in minor versions.

**Device attributes.** From the Attestation Result and the registration, the issuer derives these attributes, which it puts in the token's `device` claim ([Section 7.2](#72-claims)):

| Attribute | Type | Meaning |
|---|---|---|
| `id` | device ID | The device |
| `kind` | string | Device kind ([Section 6.1](#61-device-kinds)) |
| `attestation` | string | The attestation kind that the issuer verified for this token request. It is `none` when nothing was verified. |
| `managed` | boolean | `true` only if the issuer has verified that the device is managed by its owning organisation. This means either an Attestation Result that says so, or a cluster registered by the organisation with `spiffe` or `k8s-sa` attestation. It is `false` otherwise, and always `false` with attestation `none` on a desktop. |

**First release.** Issuers MAY support only `none` for desktops. An issuer that registers clusters MUST support at least one of `k8s-sa` and `spiffe`. `k8s-sa` is the RECOMMENDED default, because projected ServiceAccount tokens work on any Kubernetes. An install that runs SPIFFE MAY use `spiffe` instead, or in addition. The install chooses, and a cluster is registered with exactly one of them. A delegation limit that requires a condition the issuer cannot verify, such as `managed` on a desktop with `none`, is not met.

### 6.4 Registering a desktop

1. The owner logs in once through the daemon. The daemon uses the authorization code grant with PKCE in the system browser [RFC8252]. On a device without a browser, it uses the device authorization grant [RFC8628].
2. The daemon binds its device key to the login, so that the desktop has a key-bound login session of its own. This is not necessarily a new client registration. The issuer MAY register a new OAuth client with Dynamic Client Registration [RFC7591] or an equivalent issuer-specific step, or MAY make a key-bound session of an existing client. Either way, the issuer assigns the device ID, and the device ID is the `client_id` of the session's tokens. Two desktops never share a client ID, a device ID or a key.
3. The issuer gives the daemon a refresh token whose subject is the owner, bound to the device key. The binding is either DPoP [RFC9449] Section 5 or client authentication with that key, so that the refresh token alone is useless ([RFC9700] Section 2.2.2).
4. The daemon SHOULD store the refresh token in the platform keychain or in storage held by a TPM. It MUST NOT put the token in a place that a bot or a workspace can read, in a log or in an environment variable. It MUST NOT give the token, or any token issued to the owner, to a bot or a workspace.
5. **Idle expiry.** The issuer MUST invalidate a desktop's refresh token after 90 days in which it was not used. Using it means a refresh grant, or a token exchange authenticated with that device key. After that, the owner logs in again.

An organisation registers a managed desktop through a person whom the issuer allows to act for it. The registration's owner, and so the subject of its refresh token, is the organisation.

### 6.5 Registering a cluster

A cluster authenticates once, when a person allowed to act for the owning organisation registers it. The registration holds:

- the attestation kind, `k8s-sa` or `spiffe` ([Section 6.3](#63-device-attestation));
- for `k8s-sa`, the cluster's ServiceAccount issuer URL and the keys that verify its tokens (published at its discovery endpoint, or given at registration), and the namespace and name of each ServiceAccount that a gateway uses;
- for `spiffe`, the cluster's SPIFFE trust domain and trust bundle, and the SPIFFE IDs of its gateways;
- the owning organisation.

The issuer assigns the device ID, and the device ID is the cluster's `client_id`. Each node's gateway authenticates individually, but all of them act as the one cluster device and share its `client_id`. After that, a node's gateway proves with its workload credential that it is a gateway of a cluster this organisation registered ([Section 10.4](#104-cluster)). The workload identity belongs to the gateway. It never belongs to a VM, a workspace or a bot, and a bot is never given a SPIFFE ID. No owner secret is stored in the cluster.

### 6.6 What the issuer shows

For each owner, the issuer MUST show:

- every device, with its kind, attestation and when it was last used;
- every bot, with its bot ID, the device it runs on, its delegation limit and whether it is on;
- the switches of [Section 13](#13-switches).

## 7. Bot token

### 7.1 Format

A bot token is a JWT access token [RFC9068], signed by the issuer, with the JOSE header `typ` set to `at+jwt`.

```json
{
  "iss": "https://issuer.example",
  "sub": "<owner principal id>",
  "aud": "https://app.example",
  "exp": 1797846600,
  "iat": 1797846000,
  "jti": "5d1c0e0a-6f39-4c35-a1b9-0b1f8f2d6e44",
  "client_id": "grn:acme/iam/device/0193f1d2-0a7b-7f11-8c3d-5e6f7a8b9c0d",
  "scope": "repo.read repo.write",
  "act": {
    "iss": "https://issuer.example",
    "sub": "grn:acme/iam/bot/0193f1d4-7c4e-7b2a-9d61-3f0c2a8e5b17"
  },
  "device": {
    "id": "grn:acme/iam/device/0193f1d2-0a7b-7f11-8c3d-5e6f7a8b9c0d",
    "kind": "cluster",
    "attestation": "k8s-sa",
    "managed": true
  },
  "cnf": { "jkt": "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I" },
  "bot_run": "8f6f2b1e-3a3c-4f0e-9c55-1d2e3f4a5b6c"
}
```

### 7.2 Claims

| Claim | Requirement |
|---|---|
| `iss` | REQUIRED. The issuer. |
| `sub` | REQUIRED. The owner. It MUST be exactly the value the same issuer puts in `sub` when the owner authenticates directly. This is what makes the token work in apps that know nothing of bots. It is never a device or a bot. |
| `aud` | REQUIRED. Exactly one audience, as a JSON string, never as an array. |
| `exp`, `iat` | REQUIRED. `exp` minus `iat` MUST NOT be more than 600 seconds (10 minutes). |
| `jti` | REQUIRED. Unique per token. |
| `client_id` | REQUIRED. The client that asked for the token [RFC8693] Section 4.3, [RFC9068] Section 2.2. It MUST be the device ID of the device the token was obtained for, so it MUST equal `device.id`. On a desktop, the device ID is the daemon's client identifier ([Section 6.4](#64-registering-a-desktop)). On a cluster, every node gateway authenticates on its own, but all of them share the cluster device's client identifier. The place of a call is this claim. It is not recorded in `authorization_details` or in any other claim. A level 1 app MAY read `client_id` as the device. A level 2 app reads `device.*` ([Section 14.3](#143-level-2-aware)). |
| `scope` | REQUIRED. Narrowed as described in [Section 10.6](#106-scope). It is never empty. Its values are the action names of the target service ([Section 10.6](#106-scope)). |
| `act` | REQUIRED. The bot ([Section 7.3](#73-the-act-claim)). |
| `device` | REQUIRED. The device the token was obtained for, as a JSON object with the attributes of [Section 6.3](#63-device-attestation): `id`, `kind`, `attestation` and `managed`. `device.id` MUST equal `client_id`. It records the device for audit, and gives policy the device's conditions ([Section 15](#15-authzen)). It MUST NOT be used as, or instead of, `sub` or `act`. |
| `cnf` | REQUIRED. Exactly one of two members ([Section 9](#9-sender-constraint-the-gateway-held-key)): `{"jkt": ...}`, the DPoP key thumbprint [RFC9449] (the default), or `{"x5t#S256": ...}`, the thumbprint of the client certificate [RFC8705]. Both are made from the key the gateway holds for this bot. |
| `bot_run` | OPTIONAL. An opaque identifier of the workspace or run, at most 128 characters. It is for audit only. |
| `authorization_details` | OPTIONAL. [RFC9396] details, when the issuer narrows by more than scope. They are defined by the app that consumes them. |

The issuer MUST NOT issue a refresh token with a bot token.

### 7.3 The `act` claim

- `act.sub` MUST be the bot ID.
- `act.iss` MUST be the issuer that assigned the bot ID. In this version it is the token's `iss`.
- `act.sub_profile` is OPTIONAL. When it is present, it holds a value defined by [I-D.ietf-oauth-actor-profile] and the drafts that draft points to, such as `ai_agent`. Apps MUST NOT refuse a token because `act.sub_profile` is missing or unknown, and MUST NOT base a decision on it while the draft is at an early revision.
- Only the issuer writes `act`. Nobody else can, because the issuer signs the token.
- `act` MAY contain a nested `act` that records the delegation chain ([Section 8](#8-delegation-chains)).

## 8. Delegation chains

An app or service that holds a bot token can pass work on by exchanging that token again [RFC8693]. The new token names the new actor in `act`, with the previous actors nested inside:

```json
"sub": "<owner>",
"act": {
  "iss": "https://issuer.example",
  "sub": "grn:acme/iam/bot/<bot B>",
  "act": { "iss": "https://issuer.example", "sub": "grn:acme/iam/bot/<bot A>" }
}
```

1. The outermost `act` is the current actor. A nested `act` is an earlier actor.
2. The chain is for audit only. Apps and policy decision points MUST NOT use any nested `act` in an authorisation decision. A decision uses only the top-level claims and the outermost `act` ([RFC8693] Section 4.1).
3. `sub` does not change along the chain.
4. When the new actor is a bot, its owner MUST be the token's `sub`.
5. The new scope MUST be a subset of the scope of the token being exchanged, and MUST fit the new actor's delegation limit.
6. A token MUST NOT carry more than 4 `act` objects in total. The issuer MUST refuse an exchange that would produce more, and level 2 apps MUST reject such a token. [I-D.ietf-oauth-actor-profile] Section 3.6.1 requires implementations to set a limit.
7. The `device` claim of the new token is the device the new actor's token request came from.
8. The issuer MUST keep a record of every exchange: subject, actor, previous actor, device, audience, scope, the `jti` of the token exchanged and the `jti` of the token issued.

## 9. Sender constraint: the gateway-held key

Every bot token is bound to a key that the gateway holds for the bot. There are two profiles. "The bot's key" in this spec means this key.

- **DPoP** [RFC9449]. The token carries `cnf.jkt`. This is the default.
- **mutual TLS** [RFC8705]. The token carries `cnf.x5t#S256`. It is for clients that cannot send DPoP proofs, such as Git smart HTTP, an OCI registry client or npm.

A token carries exactly one of the two. The broker chooses the profile from the key material in the broker request ([Section 10.2](#102-broker-request-and-answer)): a public JWK means DPoP, and a certificate means mutual TLS. The gateway uses mutual TLS only for a connection whose client cannot send DPoP proofs.

A bot never holds this key or a token. A bot's workspace can be read by the bot and can be copied. A VM snapshot, for example, copies memory and disk. So a key or token inside the workspace would be readable by the bot and would be cloned with it.

1. The gateway MUST generate a separate key pair for each tuple (workspace, bot, connection). On a cluster the workspace is the Sandbox, named by its UID. The key is a P-256 key, used with `ES256`.
2. The private key MUST be held in the gateway's memory only. It MUST NOT be written to disk, logs, metrics or any API answer, and MUST NOT enter the workspace.
3. The gateway sends only public material to the broker. For DPoP, that is the public key as a JWK, and the issuer sets `cnf.jkt` to its JWK SHA-256 thumbprint [RFC7638]. For mutual TLS, it is a self-signed X.509 certificate over the same key, and the issuer sets `cnf.x5t#S256` to the SHA-256 hash of the certificate's DER encoding ([RFC8705] Section 3.1). The certificate MUST NOT be valid for longer than the token lifetime limit of 10 minutes. The private key still stays in the gateway.
4. The gateway binds each key to the live tuple. It MUST drop the key, and every token bound to it, when the workspace ends, when the bot changes, or when the connection is removed.
5. **Gateway restart.** When a gateway restarts, it MUST generate new keys and obtain tokens again. Tokens bound to the old keys are unusable, because their private keys are gone.
6. **Snapshots.** A workspace resumed from a snapshot cannot use an old key, because no key or token was ever inside it. The gateway serves the resumed workspace from the keys it holds for the live tuple. If the workspace has a new identity, for example a new Sandbox UID, the gateway uses new keys.
7. When the token's `token_type` is `DPoP`, the gateway adds a DPoP proof to each request into which it puts the token, signed with that key (`htm`, `htu`, `ath` and, when the app asks, `nonce`).
8. When the token type is `mTLS`, the gateway sends the token as a bearer token ([RFC8705] Section 3), and it makes the TLS connection to the app with the certificate and the key, so that the app sees the certificate whose thumbprint is in `cnf`.

A desktop has the same shape. The daemon is a local gateway, with one socket pair per bot ([Section 12](#12-per-bot-channel)).

Binding protects a token only where the app checks it, which is at level 2 ([Section 14](#14-app-levels)). [Section 17.4](#174-token-theft-and-replay) covers what this costs.

## 10. Obtaining bot tokens

### 10.1 Overview

1. The bot sends a request to a connection, through its gateway.
2. The gateway finds the workspace, the bot and the connection. If it has no token for them, it sends a broker request.
3. The broker checks the request, has the issuer issue the bot token by token exchange, and answers.
4. The gateway puts the token into the request and sends it on.

### 10.2 Broker request and answer

The broker request carries:

| Field | Value |
|---|---|
| connection | The connection's name |
| workspace | The workspace ID. On a cluster, the Sandbox's namespace, name and UID. |
| principal | The bot ID. On a cluster, this is the value of the Sandbox's `sandbox.garam.sh/principal` annotation [SANDBOX-CAP], which the issuer's side sets to the bot ID. The gateway passes it on as an opaque string. |
| key | For DPoP, the public JWK of the gateway-held key for this tuple. For mutual TLS, a self-signed certificate over that key ([Section 9](#9-sender-constraint-the-gateway-held-key)). |

The broker answer carries:

| Field | Value |
|---|---|
| token | The access token |
| token type | `DPoP`, `mTLS` or `Bearer`. This is the scheme the gateway uses. `DPoP` means the gateway adds a proof to each request. `mTLS` means the gateway presents the certificate in the TLS handshake. |
| expires in | Seconds until the token expires |
| hosts | The hosts the token may be sent to |
| User-Agent comment | OPTIONAL. The comment the gateway appends to `User-Agent` ([Section 16.2](#162-marking)) |

The wire format of the broker request and answer is the broker's own. Examples are a local gRPC service, or an HTTP API on the issuer's side. This version fixes the content, not the encoding.

The broker answers `Bearer` for apps that do not check the binding, which are level 0 or 1 apps. The token is still bound (`cnf` is present) in that case.

### 10.3 Desktop

On a desktop, the daemon is both gateway and broker. Each bot reaches it over its own socket pair, so the daemon knows the workspace and the bot from the socket ([Section 12](#12-per-bot-channel)). If a separate local gateway process is used, its broker request names the workspace ID, so that the daemon can tell two bots apart.

The daemon obtains the token from the issuer by token exchange [RFC8693]. It authenticates as its own client (its `client_id` is the device ID) with the device key, using `private_key_jwt` [RFC7523], and adds a Client Attestation when its attestation kind needs one ([Section 6.3](#63-device-attestation)).

| Parameter | Value |
|---|---|
| `grant_type` | `urn:ietf:params:oauth:grant-type:token-exchange` |
| `subject_token` | The device's access token. On a desktop it is the access token of the owner's session, issued to this daemon and bound to the device key. The daemon obtains it with its refresh token. |
| `subject_token_type` | `urn:ietf:params:oauth:token-type:access_token` |
| `actor_token` | A bot assertion (below), which identifies the bot by its bot ID |
| `actor_token_type` | `urn:ietf:params:oauth:token-type:jwt` |
| `resource` or `audience` | Exactly one value, naming the app ([RFC8707]) |
| `scope` | The scope needed |

The request does not name the owner. The issuer reads the owner from its own record of the bot, and the issued token's `sub` is that owner ([Section 10.7](#107-issuer-checks)). The device's access token proves which device asks, and does not decide the owner. An organisation never logs in, so a bot owned by an organisation uses the same flow: the device's token is the daemon's own, and the owner comes from the record. A cluster uses the same two inputs ([Section 10.4](#104-cluster)).

The **bot assertion** is a JWT signed with the device key, with the JOSE header `typ` set to `bot-assertion+jwt`:

| Claim | Value |
|---|---|
| `iss` | The daemon's client ID, which is the device ID |
| `sub` | The bot ID, taken from the socket, never from anything the bot says |
| `aud` | The issuer's token endpoint URL |
| `iat`, `exp` | `exp` at most 60 seconds after `iat` |
| `jti` | Unique. The issuer MUST reject a `jti` it has seen before, until `exp`. |
| `cnf` | `{"jwk": <public JWK of the gateway-held key>}`, or `{"x5c": [<certificate>]}` for mutual TLS ([RFC7800]) |
| `bot_run` | OPTIONAL. The workspace ID. It is copied into the issued token. |

The issuer's token response MAY include the additional parameters `user_agent_comment` ([Section 16.2](#162-marking)) and `hosts`. The daemon uses them as it uses the broker answer. The `token_type` of the RFC 8693 response is `DPoP` or `Bearer` ([RFC9449]); an mTLS-bound token is `Bearer` or not applicable ([RFC8705]). It is distinct from the token type of the broker answer ([Section 10.2](#102-broker-request-and-answer)).

### 10.4 Cluster

On a cluster, the node gateway sends the broker request to the issuer's broker. The cluster device proves that the request comes from a registered gateway, and so proves the bot, with a workload identity. It authenticates with one of these, as registered ([Section 6.5](#65-registering-a-cluster)):

- `k8s-sa`: a projected Kubernetes ServiceAccount token [K8S-SA], sent as a bearer credential over TLS. Its audience MUST be the broker, and it SHOULD be short-lived. The broker verifies it by OIDC federation: the signature against the keys of the registered ServiceAccount issuer, `iss`, `aud`, `exp`, and the `sub` of a registered gateway ServiceAccount.
- `spiffe`: an X.509-SVID over mutual TLS, or a JWT-SVID with the broker as audience [SPIFFE-ID].

The broker then:

1. verifies the credential as above, and that it belongs to a registered gateway of a registered cluster;
2. verifies that the Sandbox named by the UID runs on that cluster and carries that principal, according to its own record. The issuer's side keeps this record when the Sandbox is created for the bot. The gateway's word alone is not enough.
3. verifies that the bot is owned by the organisation that registered the cluster;
4. performs the token exchange with the issuer, with the registered cluster device's access token as `subject_token` and the bot ID as the actor, for audience and scope. The issuer reads the owner from its record of the bot. It sets the token's device, and sets `cnf` from the key or certificate in the request ([Section 9](#9-sender-constraint-the-gateway-held-key)). The token's `client_id` is the cluster device's ID, whichever node gateway asked.

The workload in the Sandbox has no workload identity of its own, and plays no part in this.

### 10.5 External connections

When the connection is an external service, the owner, a person or an organisation, has connected it, and the bot presents nothing. The gateway asks the broker, and the broker answers the owner's access token for that service, instead of a bot token ([Section 16](#16-external-services)). The bot never receives it.

### 10.6 Scope

The issued scope MUST be a subset of each of:

1. the scope requested,
2. the scope of the subject token, which is the device's access token, and the owner's authority,
3. the bot's delegation limit for that audience.

Scope values are the action names of the target service, for example `repo.read`. The issuer includes only those requested actions that the bot's delegation limit and the owner's authority allow. A token request with no scope is refused (`invalid_scope`).

For a re-exchange ([Section 8](#8-delegation-chains)), item 2 is the scope of the token being exchanged. If nothing is left, the issuer refuses. [RFC8693] does not require narrowing. This spec does.

### 10.7 Issuer checks

The issuer, including its broker, MUST issue a bot token only if all of the following hold. Otherwise it MUST refuse. For a token exchange, it refuses with `invalid_grant`, or with `invalid_target` for an audience problem ([RFC8693] Section 2.2.2).

1. The device authenticated with its device key or its workload credential, and it is connected ([Section 13](#13-switches)). Any Client Attestation it sent is valid.
2. The owner is not suspended. The subject token is the device's access token: it is valid and was issued to this client, and on a desktop it is bound to this device key.
3. On a desktop, the bot assertion is valid, signed by this device key and not replayed. On a cluster, the Sandbox check of [Section 10.4](#104-cluster) passed.
4. The bot exists and is on. The issuer's record names its owner, and the token's `sub` is that owner. On a desktop, the bot was declared by, or permitted on, this device.
5. The connection and its single audience are within the bot's delegation limit.
6. The device attributes meet every device condition in the bot's delegation limit ([Section 11](#11-declaring-bots)).
7. The scope rule of [Section 10.6](#106-scope) leaves a non-empty scope.
8. For a re-exchange, the current actor of the token being exchanged is not switched off, and the depth limit holds.
9. When the owner is an organisation or a team, the audience is an app that the issuer has recorded as level 2 ([Section 4.2](#42-owners)).

## 11. Declaring bots

A bot is declared without a person handling any token.

1. **Desktop.** The daemon declares a bot automatically the first time it starts that bot. The issuer assigns the bot ID. The daemon keeps a local mapping, so that later runs of the same bot keep the same ID.
2. **Cluster.** The issuer's side declares the bot when it creates the bot's first Sandbox. It sets the Sandbox's principal annotation to the bot ID, and records which Sandbox UID runs which bot on which cluster.
3. The issuer records the bot ID, the owner, the device or devices it may run on, the delegation limit and the state, which is on.
4. The delegation limit is set from the owner's or issuer's defaults when the bot is declared. The owner MAY narrow it later. It MUST NOT exceed what the owner may do.
5. A delegation limit MAY include device conditions on the attributes of [Section 6.3](#63-device-attestation), such as "only on a device whose `managed` is true" or "only on kind `cluster`". Device conditions can only narrow.

The wire format of a desktop declaration is issuer-specific in this version.

## 12. Per-bot channel

The gateway MUST be able to tell which bot a request comes from, without asking the bot.

- **Desktop.** The daemon gives each bot its own socket pair when it starts the bot. It takes the workspace and the bot ID from the socket a request comes in on. One bot MUST NOT be able to open another bot's socket.
- **Cluster.** The gateway knows the Sandbox from the network origin of the request on its node, and reads the Sandbox's principal annotation. The broker then checks both against its own record ([Section 10.4](#104-cluster)).
- Only requests to connections cross the channel. The bot never receives a token, a key, a refresh token or the owner's credential.
- When a bot is switched off or its workspace ends, the gateway closes the channel and drops its keys and tokens.

## 13. Switches

There are three switches. Each takes effect at the issuer immediately.

| Switch | Who | Effect |
|---|---|---|
| **Owner suspended** | The issuer's administrators, or the owner's lifecycle (for example a person leaving, or an organisation closing) | All the owner's refresh tokens are invalid. Every token request with that owner is refused. All the owner's bots stop, on every device. |
| **Device disconnected** | The owner of the device | A desktop's refresh token is invalid, or a cluster's registration is removed. Every token request from that device is refused. Only that device's bots stop. |
| **Bot off** | The bot's owner | Every token request for that bot ID is refused, whether the bot is the new actor or the current actor of a token being exchanged. The bot can be switched on again. |

The issuer's own paths, which read its records on each request, MAY check the three switches every time and block a token at once. A token that another system accepts stays valid there until it expires, at most 10 minutes. A gateway MUST NOT keep a token longer than 5 minutes, nor past its `exp`. So after a switch, a gateway may still use a cached token for up to 5 minutes, and may reuse a token for that long. Anyone who holds a copy of the token can use it at another system until it expires, which is at most 10 minutes. The issuer SHOULD offer token introspection [RFC7662] that reflects the switches at once. An app that needs faster stopping SHOULD introspect.

Deleting a bot or a device switches it off for good. Its ID is not reused.

## 14. App levels

| Level | Name | The app |
|---|---|---|
| 0 | Unaware | Validates the token and decides by `sub`. It sees the owner. |
| 1 | Records | Level 0, plus it keeps and shows `act` and `device`. |
| 2 | Aware | Level 1, plus it uses the actor and device in its decisions and enforces `aud`, `cnf` and `scope`. |

A first-party app, meaning one built by an organisation that follows this spec, MUST reach level 1 to conform. Level 2 is the goal: first-party apps SHOULD reach it, starting with their most sensitive operations. Other apps that accept the issuer's tokens need only level 0.

### 14.1 Level 0: unaware

- Validates the signature, `iss`, `exp`, and that `aud` names this app ([RFC9068] Section 4).
- Decides by `sub`, exactly as for the owner's own token.
- MUST NOT reject a token because it carries `act`, `device`, `cnf`, `bot_run` or another claim it does not know.
- MUST NOT pass on a token it received. It exchanges the token instead ([Section 8](#8-delegation-chains)).
- SHOULD cap the lifetime it accepts at 10 minutes, if it has such a setting.

At this level, the bot has the owner's full authority in this app for the token's lifetime. Only the audience and the lifetime limit it. For this reason the issuer gives such an app only tokens whose owner is a person ([Section 4.2](#42-owners)).

### 14.2 Level 1: records

- Records with every allowed action that it audits: `sub`, `act.iss`, `act.sub`, `device.id`, and `bot_run` and nested `act` if present.
- Shows the action as done by the bot for the owner, never by the owner alone.
- When it reports the caller, for example in a "current principal" answer, it includes the actor.

The issuer never issues a token owned by an organisation or a team for a level 0 or level 1 audience ([Section 4.2](#42-owners)).

### 14.3 Level 2: aware

- Passes the actor and the device to its decisions. Where it uses AuthZEN, it does so as in [Section 15](#15-authzen).
- Enforces `scope`. An operation outside the scope is refused, even if the owner could do it.
- Enforces whichever `cnf` is present, and refuses a token with none. For `cnf.jkt` it checks the DPoP proof [RFC9449], and refuses a DPoP-bound token without a valid proof or sent with the `Bearer` scheme ([RFC9449] Section 7.2). For `cnf.x5t#S256` it requires a client certificate in the TLS connection, and refuses the token when the certificate's thumbprint differs ([RFC8705] Section 3).
- Rejects a token whose `aud` is an array, whose `exp` minus `iat` is more than 600 seconds, or that has more `act` objects than the limit.
- Uses only `sub`, the outermost `act` and `device` in decisions. It never uses a nested `act`, `bot_run` or `act.sub_profile`.
- Publishes Protected Resource Metadata [RFC9728] with `dpop_bound_access_tokens_required` set to `true` where it requires DPoP, and `tls_client_certificate_bound_access_tokens` set to `true` where it accepts certificate-bound tokens, so that brokers know to answer `DPoP` or `mTLS`.

## 15. AuthZEN

The AuthZEN Authorization API 1.0 [AuthZEN] has no member for an actor or a device. A request made for a bot token puts the owner in `subject`, unchanged, and the bot and the device in `context`:

```json
{
  "subject":  { "type": "<owner type>", "id": "<owner principal id>" },
  "action":   { "name": "repo.write" },
  "resource": { "type": "repository", "id": "123" },
  "context": {
    "actor": {
      "type": "bot",
      "id": "grn:acme/iam/bot/0193f1d4-7c4e-7b2a-9d61-3f0c2a8e5b17",
      "properties": { "iss": "https://issuer.example" }
    },
    "device": {
      "type": "device",
      "id": "grn:acme/iam/device/0193f1d2-0a7b-7f11-8c3d-5e6f7a8b9c0d",
      "properties": { "kind": "cluster", "attestation": "k8s-sa", "managed": true }
    }
  }
}
```

1. `subject` MUST be exactly what the app sends when the owner acts directly. A policy that knows nothing of actors gives the owner's answer, and the bot cannot get more.
2. `context.actor` MUST be present when the token has `act`, and absent otherwise. `type` is `bot`, `id` is `act.sub`, and `properties.iss` is `act.iss`.
3. `context.device` SHOULD be present when the token has `device`. In v0.1.0 it is not required of a level 2 app. `id` is `device.id`, and `properties` holds `kind`, `attestation` and `managed` from the token.
4. Nested actors and `bot_run` MUST NOT be sent.
5. A policy decision point MUST NOT permit, because of `context.actor` or `context.device`, what it would deny for the same request without them. They can only narrow.

`context.actor` is the wire format. How a policy decision point uses it is its own business. As a non-normative implementation example, a decision service whose policy language has no member for an actor MAY evaluate the same request twice, once with the owner as the subject and once with the bot as the subject, and allow only when both evaluations allow. The answer for the bot is then the bot's delegation limit, and the service does not put `context.actor` into the policy context.

The workspace node API of [SANDBOX-CAP] carries `context.actor` as that spec's `node-api.md` defines. That definition is normative there, not here.

If a later AuthZEN version defines members for these, a later version of this spec will move to them.

## 16. External services

An external service does not accept the issuer's tokens. In such a service the bot acts as its owner, through the owner's own OAuth connection.

### 16.1 Connections

1. The owner, a person or an organisation, connects the service once, through that service's OAuth flow. The issuer's side keeps the resulting tokens. The bot connects nothing and presents nothing. The gateway asks the broker.
2. A broker request for that connection is checked as in [Section 10.7](#107-issuer-checks), including the bot's delegation limit for the connection. Item 9 of that section applies only to bot tokens that the issuer signs. It does not apply to an external connection answered by the broker, so an organisation-owned bot can use its owner's external connections. The broker then answers a short-lived access token for the service, and the hosts it may be sent to.
3. The gateway puts the token only into requests to hosts that both the answer and the workspace's egress policy allow.
4. Neither the bot nor its workspace ever receives the token, the owner's refresh token for the service, or any other long-lived credential of the service.
5. The service sees only the owner, with the authority the owner granted when connecting. The delegation limit check in item 2 is the only narrowing specific to the bot.

Where an external service trusts the issuer directly, the cross-domain patterns of [RFC10092] and [I-D.ietf-oauth-identity-assertion-authz-grant] MAY be used instead. This version does not require them.

### 16.2 Marking

The marks are for people and audit tools. They grant nothing, and a service or reader MUST NOT treat a mark as proof.

**User-Agent.** The issuer's side writes the comment, and the gateway only appends it. The comment is an HTTP `comment` in `User-Agent` ([RFC9110] Section 10.1.5). The broker answer's User-Agent comment MUST be:

```
user-agent-comment = "(bot " bot-id "; owner " owner-id ")"
owner-id           = 1*grn-char-or-owner
grn-char-or-owner  = grn-char / "/"
```

`owner-id` is the token's `sub` for the owner. If the owner's identifier has characters outside this set, the issuer MUST NOT send the comment at all. It does not escape or shorten the identifier, and it does not send the bot part alone. The broker answer then has no User-Agent comment.

- Example: `User-Agent: ExampleTool/2.1 (bot grn:acme/iam/bot/0193f1d4-7c4e-7b2a-9d61-3f0c2a8e5b17; owner 7f3a9c2e-41b0-4d8e-9a6b-2c1d0e9f8a7b)`
- The gateway MUST append the comment, separated by one space, to the `User-Agent` of every request into which it puts a token from that answer. If the request has no `User-Agent`, the comment becomes the whole value. The gateway MUST NOT change requests into which it puts no token.
- The gateway MUST NOT append a comment that does not match the grammar.
- Traffic that the gateway only tunnels, and cannot read, carries no token and no mark.

**Commit trailer.** A commit that a bot creates SHOULD end with this trailer, in the commit message's final trailer block as `git interpret-trailers` defines it:

```
trailer = "Acted-By: " bot-id
```

- Example: `Acted-By: grn:acme/iam/bot/0193f1d4-7c4e-7b2a-9d61-3f0c2a8e5b17`
- There is at most one `Acted-By` trailer per commit.
- The author and committer are the owner, as the service knows the owner. The bot MUST NOT be named in `Co-authored-by`, because a bot has no email address of its own.
- The trailer is advisory. It is added inside the workspace, for example by a commit hook that the workspace's environment provides, and the bot can skip it. A gateway cannot add or check it, because a push carries commits as a packfile. The reliable record is the `act` claim on the token that authorised the push, which a level 1 code host keeps.

**Metadata.** Where an external service lets the caller attach key-value metadata to what it creates, the bot SHOULD set the key `acted-by` to the bot ID. Where the service restricts keys, the bot uses the closest allowed form, such as `acted_by`.

## 17. Security considerations

### 17.1 Privilege escalation through exchange

A device or gateway could ask for a wider scope, another audience or another bot. The checks in [Section 10.7](#107-issuer-checks) prevent this. Scope is intersected with the owner's authority and the delegation limit. There is exactly one audience, and it must be in the limit. A re-exchange never widens. On a cluster, the Sandbox and principal are checked against the issuer's own record. Because `sub` is always the owner, no exchange can produce authority the owner lacks. A bot that needs more is owned by an organisation, and then its tokens go only to level 2 apps ([Section 4.2](#42-owners)).

### 17.2 Forged `act` or `device`

`act` and `device` are trusted only because the issuer signed the token. Apps MUST read them only from tokens signed by an issuer that they trust to assert actors ([I-D.ietf-oauth-actor-profile] Section 3.6.1). A bot cannot write them. A bot cannot claim another bot's ID either. The desktop gateway takes the ID from the socket. The cluster broker checks the principal against its own record of the Sandbox, so changing the annotation alone does not work. Nested `act` objects are for audit only, so splicing two valid chains together cannot change a decision.

### 17.3 Confused deputy

A token with one audience is refused by every other app. Apps never pass a token on; they exchange it, which records them in the chain and narrows the scope. The gateway puts a token only into requests to hosts that both the broker answer and the egress policy allow, so a bot cannot steer the owner's token to a host of its choice.

### 17.4 Token theft and replay

The bot never holds a token or key, so a compromised or misled bot cannot leak one. The gateway's keys are in memory only, so a disk image, a log or a snapshot does not contain them. At a level 2 app, a token copied off the wire is useless without the gateway's key. At level 0 or 1, a copied token works as a bearer token for one app until it expires. That is the known cost of letting unaware apps accept bot tokens, and it is why the lifetime is capped at 10 minutes. Apps with sensitive data should move to level 2 first. Bot assertions are short-lived and single-use (`jti`). A stolen desktop refresh token is useless without the non-exportable device key.

### 17.5 Revocation lag

A switch stops new tokens at once. A gateway may use a cached token for up to 5 minutes after the switch, and a copied token lives until it expires, at most 10 minutes. Apps that cannot accept this delay introspect. A later version may add push signals, such as the OpenID Shared Signals Framework and CAEP.

### 17.6 Owner offboarding

When a person leaves, suspending them stops all their bots on all devices. A bot that must outlive a person is owned by an organisation. For such bots, the issuer SHOULD record a person who is accountable for the bot, a role that grants no authority. The issuer SHOULD ask the organisation to name another when that person leaves. Handing a person's bot over to an organisation changes the owner, not the bot ID.

### 17.7 Compromised device

An attacker who controls a running desktop can use that desktop's bots, up to their delegation limits, until the owner disconnects the device. They cannot copy the device key off it. An attacker who controls a cluster node's gateway can obtain tokens for the bots in that node's Sandboxes, not for other bots. That is because the broker checks every Sandbox against its own record. Disconnecting a device does not affect the owner's other devices. Device conditions ([Section 11](#11-declaring-bots)) keep sensitive bots off devices whose attestation is weak.

### 17.8 Weak attestation

With attestation `none`, the issuer knows only that a device holds its key. It does not know what software runs there, or who manages the device. `managed` is then `false`, and policies that need more cannot be met. Issuers MUST NOT set `managed` to `true`, or `attestation` to anything but `none`, without a verified Attestation Result or a verified workload credential from a registered cluster.

### 17.9 Wide delegation limits

The default delegation limit decides how much a bot can do before anyone narrows it. Issuers SHOULD default to a narrow limit, and SHOULD let owners see and narrow limits easily.

### 17.10 Organisation-owned tokens at unaware apps

An app below level 2 decides by `sub`. If the token's owner is an organisation, the app would decide for the organisation, and the bot would have the authority of the whole organisation in that app, not only what was delegated to it. So the issuer MUST issue a token whose owner is an organisation or a team only for level 2 audiences ([Section 10.7](#107-issuer-checks) item 9). A level 2 app narrows the decision to the bot's limit ([Section 15](#15-authzen)). An issuer that cannot tell the level of an audience MUST treat it as below level 2.

### 17.11 A misled bot

A bot can be tricked into misusing authority it legitimately holds. Identity cannot prevent that. Narrow delegation limits and device conditions reduce the damage, and level 1 records show what happened. Asking the owner to confirm risky actions out of band is a possible later addition.

## 18. Defined here vs. left to the standards

| Topic | Left to | Defined here |
|---|---|---|
| Token exchange, `act`, nested `act` | [RFC8693] | That bot tokens are issued only by exchange. That `sub` is the owner and `act` is the bot. The narrowing rule. The depth limit of 4. The exchange record. |
| Actor object | [I-D.ietf-oauth-actor-profile] (draft) | That `act.iss` is the issuer that assigned the bot ID. That `sub_profile` is optional and never used in decisions. |
| Access token format | [RFC9068], [RFC7519] | Exactly one `aud` as a string. A lifetime of at most 600 seconds. The `device` and `bot_run` claims. |
| Audience | [RFC8707] | One audience per bot token |
| Sender constraint | [RFC9449], [RFC8705], [RFC7638] | Two `cnf` profiles, DPoP (default) and mutual TLS, both made from the gateway-held key: a key per (workspace, bot, connection) in gateway memory only, with its restart and snapshot rules. Level 2 apps enforce whichever is present. |
| Fine-grained authorisation | [RFC9396] | Nothing; optional |
| Owner login on a desktop | [RFC8252], [RFC8628], [RFC7591], [RFC7523], [RFC9700] | One key-bound login session per device. The refresh token bound to the device key. The 90-day idle expiry. The bot assertion. |
| Cluster identity | [K8S-SA], [K8S-SA-DISCOVERY], [SPIFFE-ID], [I-D.ietf-oauth-spiffe-client-auth] (draft) | The cluster registration. The two accepted workload credentials, a projected ServiceAccount token and an SVID. The gateway proving Sandbox and principal, checked against the issuer's record. |
| Device attestation | [RFC9334], [RFC9711], [I-D.ietf-oauth-attestation-based-client-auth] (draft) | The attestation slot, the kinds `none`, `spiffe` and `k8s-sa`, and the device attributes |
| Revocation and introspection | [RFC7662], [RFC7009] | The three switches, the 5-minute gateway cache limit, and the 10-minute bound for other systems |
| Authorisation requests | [AuthZEN] | `context.actor` and `context.device` |
| Resource metadata | [RFC9728] | That level 2 apps say which binding they require |
| Sandbox names | [SANDBOX-CAP] | That the principal annotation holds the bot ID |
| Identifiers | GRN | The bot ID and device ID forms and their rules, including the scope values `root` and the organisation slug |
| Device and attestation kinds | none | The open value sets of [Section 6](#6-devices) |
| Broker request and answer | none | Their content ([Section 10.2](#102-broker-request-and-answer)) |
| Per-bot channel | none | A socket pair per bot on a desktop, and the Sandbox on a cluster |
| App levels | none | Levels 0, 1 and 2 |
| External services | each service's OAuth; [RFC10092], [I-D.ietf-oauth-identity-assertion-authz-grant] (optional) | The connection rules. The `User-Agent` comment, the `Acted-By` trailer and the `acted-by` metadata key. |

Watched but not used in this version: Transaction Tokens [I-D.ietf-oauth-transaction-tokens], the WIMSE drafts including [I-D.ietf-wimse-aims], OAuth 2.1 [I-D.ietf-oauth-v2-1], and the OpenID Shared Signals Framework and CAEP. None of them replaces a part of this spec today.

## 19. References

Every source, with its URL, exact status and the date it was checked, is in [references.md](references.md).
