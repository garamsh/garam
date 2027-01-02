# Workspace access v1alpha1

The normative specification of garam-bot's interface 7, workspace access, at version `v1alpha1`: the protocol by which a bot's process acquires its workspace from its execution place's connector, writes the workspace's token files, dials its agent's adapter, and obtains the session's model key and tool tokens. The key words MUST, MUST NOT, SHOULD and MAY are used as RFC 2119 defines them. The schemas are `openapi.yaml` beside this file. The conformance tests are `conformance.md` beside this file.

## Contents
- Scope and implementations
- Transport
- Answers and refusals
- Authentication
- Workspaces
- Files
- Dial
- Session tokens
- Limits
- Secrets
- Versioning and compatibility
- Open questions

## Scope and implementations

- **The client is a bot's process, and the server is its place's connector** (ADR 0043).
  - **The server's part.** It links interface 3's providers, holds their rights and credentials, and acts on a workspace only for the bot whose workspace it is.
  - **The client's part.** It holds no provider right. It is interface 2's caller: it writes the adapter's and the session's token files, and speaks to the adapter through this interface's dial.
- **What the protocol carries:**
  - acquiring a workspace for one of the bot's declared attachments, and reading its state;
  - writing files under the token directory;
  - connections to interface 2's port;
  - the session's model key, the egress gateway's placeholder, and its short-lived tool tokens;
  - a run's way to the place's own tools, and its end.

  It carries nothing else of interface 3: no exec, no read of a file, no snapshot and no delete. REACH-1 keeps it so.
- **A host of Bots** (interface 9, ADR 0047) is a client too: one process for several bots, whose credential names the host instance, and each of whose parts names its bot in `Garam-Bot` (BOT-2).
- **The server serves every bot the place runs,** whether a controller declared it or the place did. Interface 7 needs no controller's identity, so a bot declared at its place has a workspace too.
- **The package is the schema:** its constants name `SpecRelease`, the paths, the token directory, the dial's upgrade token, the error codes and the bounds (`doc.go`, `access.go`), its types are the bodies, and `CheckTokenPath` is FILE-1's path rule.

| Implementation | Place | State |
|---|---|---|
| `reference` | none: it issues its own place credentials, models workload instances and their restarts, holds its bots and workspaces in memory, echoes on each workspace's interface 2 port, and issues stub session tokens | the reference implementation, built, passing the server suite |
| `operator/cmd/connector` | a user's cluster (`operator/docs/architecture/connector.md`, garam-bot-operator ADR 0099) | first production implementation, built in `operator/internal/workspaceaccess`, passing the server suite over a harness (garam-bot#1281) |
| the daemon | a PC (ADR 0039) | second production implementation, built in `internal/daemon` over the container provider. Its server suite run over a harness skips what needs the deletion sweep, which it does not have (garam-bot#1439) |

## Transport

- **T-1.** The server MUST serve HTTPS, TLS 1.3 at least. The client MUST verify the server's certificate against the trust the place gives it, and nothing else, and MUST read that trust again when it changes. At a cluster, the listener and the trust are interface 6's.
- **T-2.** Every call is under `PathPrefix`, `/workspace-access/v1alpha1/`.
  - **Bodies** are JSON with the members named below.
  - **Unknown members.** Both sides MUST ignore a member they do not know in an answer. The server MUST refuse a request body naming a member it does not know with 400 `invalid`, so a newer client learns its member was not taken.
- **T-3.** Every refusal is `ErrorBody`, `{"error": <code>, "error_description": <text>}`, with one of `Code`'s codes. A client acts on the HTTP status when it does not know the code. A failure of the server's own, a panic among them, is answered 503 `temporarily_unavailable`, never with a code outside `Code`'s.

| Call | Meaning |
|---|---|
| `PUT .../workspaces/{attachment}` | Acquire the workspace of the bot's attachment: create, start or recover it, and answer its state (WS-1) |
| `GET .../workspaces/{attachment}` | The workspace's state (WS-2) |
| `PUT .../workspaces/{attachment}/files` | Write one or more files under the token directory (FILE-1) |
| `GET .../workspaces/{attachment}/dial` with `Upgrade` | One connection to interface 2's port (DIAL-1) |
| `POST .../workspaces/{attachment}/session-tokens` | The session's model key and tool tokens (TOK-1) |
| `PUT .../workspaces/{attachment}/ways/{way}` | Open a run's way, or keep it open, and answer its tool tokens (WAY-1) |
| `DELETE .../workspaces/{attachment}/ways/{way}` | End that way (WAY-2) |
| `DELETE .../workspaces/{attachment}/ways` | End every way of the bot (WAY-2) |

## Answers and refusals

| Status | Code | Meaning |
|---|---|---|
| 200 | — | `Workspace` (WS-1, WS-2) or `SessionTokens` (TOK-1, WAY-1) |
| 204 | — | The files are written (FILE-1), or the ways are ended (WAY-2) |
| 101 | — | The dial is open (DIAL-1) |
| 400 | `invalid` | A body, member, path or header the specification refuses, a path that passes through a link, or a subject TOK-1 does not take (T-2, FILE-1, DIAL-1, TOK-1), or a name that is no way's (WAY-1) |
| 401 | `invalid_credential` | The place's credential is missing, does not verify, has expired, names another audience or more than one, lives longer than an hour, was issued before the server began to keep its pins, or is not bound to a running instance of the bot (CRED-2) |
| 401 | `invalid_dpop_proof` | The proof is missing, does not verify, names another method, URL or credential, is outside the clock window, or replays a `jti` (PROOF-1) |
| 401 | `invalid_key` | The proof's key is not the key pinned to the instance, or to the host's bot (PIN-1) |
| 403 | `unknown_bot` | The credential names no bot the place runs: a workload that is not a bot's, or a bot in a namespace the place does not serve (BOT-1). Or `Garam-Bot` names no bot the credential reaches: a host's request naming none, or one the place did not assign it, and a single bot's naming another (BOT-2) |
| 404 | `not_found` | An attachment the bot does not declare, or the bot's workspace for it does not exist yet (BOT-1, WS-2) |
| 409 | `not_running` | The workspace is not running (FILE-1, DIAL-1) |
| 409 | `deleting` | The workspace's earlier incarnation is still being deleted; acquire again after `Retry-After` (WS-1) |
| 409 | `run_over` | The bot's controller says that the run a way is asked for stands no more (WAY-1) |
| 413 | `invalid` | The files' content is above 64 KiB (FILE-1) |
| 422 | `unsupported` | The server cannot serve the attachment as declared: its form, its class or its harness (WS-1) |
| 429 | `temporarily_unavailable` | A limit of the bot or of its instance is reached: try again after `Retry-After` (LIMIT-1 to LIMIT-3) |
| 429 | `machine_limit` | The place's cluster holds the workspaces it allows at most, so the create waits for a slot to free (#2869); try again, the back-off increasing |
| 503 | `waiting_for_gateway` | The place has no issuer of session tokens, holds no view yet of the tools of a bot that declares tools, or the call carries no subject for a tool WS-1's answer names `federated` (WS-1, WS-2, TOK-1) |
| 503 | `temporarily_unavailable` | The server, a provider or an issuer cannot answer now: try again after `Retry-After` where it is given |

Interface 3's errors reach the client so:

| Provider error | Answer |
|---|---|
| `ErrInvalid` from the spec the server built, the class's resources among them | 422 `unsupported`, with the reason |
| `ErrUnsupported` (NET-1, EXEC-2, SNAP-3) | 422 `unsupported`, with the reason |
| `ErrConflict` | 503 `temporarily_unavailable`: the server's names are its own, so a conflict is the server's to cure |
| `ErrDeleting` | 409 `deleting` with `Retry-After` |
| `ErrNotRunning` | 409 `not_running` |
| `ErrNotFound` | 404 `not_found` on a read, acquire creates |
| `ErrFileNotFound`, `ErrSnapshotNotFound` | not reachable: interface 7 reads no file and restores no snapshot |
| `ErrMachineLimit` | 429 `machine_limit` (#2869) |
| any other failure | 503 `temporarily_unavailable` |

## Authentication

- **CRED-1.** Every request MUST carry `Authorization: Bearer <credential>`, a place credential naming the bot's workload instance, or its host's (BOT-2), of this interface's own audience. The client MUST read it again for each request. At a cluster it is a projected ServiceAccount token of the audience `garam-workspace`.
- **CRED-2.** The server MUST answer 401 `invalid_credential` to a credential that:
  - is missing or does not verify;
  - has expired, names another audience, or names the server's own with any other: its `aud` is exactly the server's one audience;
  - lives longer than an hour, or carries no `iat`;
  - was issued before the server began to keep its pins (PIN-1): for a server that holds them in memory, before it started;
  - is not bound to a running workload instance of the bot, where the place's credential names one.

  Unlike interface 6's, the credential is not spent by use, and serves every request while it lives.
  - **The instance.** At a cluster it is the Pod the credential names, by name and UID, with its `runtime` container's `containerID`, read from `status.containerStatuses` while that container's state is `running`. A Pod whose `runtime` container is not running is no running instance.
  - **Caching the binding.** The server MAY keep a credential's binding to its instance for at most 10 seconds.
- **KEY-1.** The client MUST sign every request with the ES256 key its process made at start, interface 6's KEY-1 key, and MUST NOT write, send or hand over its private key.
- **PROOF-1.** Every request MUST carry in `DPoP` one proof (RFC 9449): a compact JWS with `typ` `dpop+jwt`, `alg` `ES256` and `jwk` the public key, and the claims below.
  - **The claims.** `htm` the method, `htu` the request's URL without its query, `iat`, a fresh `jti`, and `ath` the base64url SHA-256 of the credential.
  - **What the server refuses.** It MUST answer 401 `invalid_dpop_proof` to a proof that:
    - does not verify;
    - names another method or credential;
    - names a `htu` whose scheme, host and port are not one of the server's configured origins, or whose path is not the request's;
    - carries an `iat` more than 60 seconds from the server's clock;
    - carries a `jti` the server has seen in the last 120 seconds;
    - was signed before the server started, with a credential an earlier server may have served: that server may have seen its `jti`. The server MAY allow for clocks that are ahead of its own, and refuse a proof whose `iat` is up to 5 seconds after its start and a credential whose `iat` is up to 30 seconds after it. A server that keeps no pins across a restart refuses such a credential already (CRED-2).
  - **The challenge.** Every 401 carries `WWW-Authenticate: DPoP error="<code>", algs="ES256"`.
- **PIN-1.** The server MUST pin the first key whose proof verifies for a workload instance, and MUST answer every later request of that instance under another key with 401 `invalid_key`, the one answer for that case. For a host the pin is each bot's: the first key whose proof verifies for a request naming the bot, so each part of the host signs with its own key (BOT-2).
  - **Why the first key is the right one.** A credential is projected into its instance alone, so the first key presented is the instance's process's. A credential read later, from transit or a log, obtains nothing without that key.
  - **A restarted container** is a new instance, so its new process pins its own key. Only a container that started after the pinned one is a restarted one: a late read of an earlier container takes no pin. Before it answers `invalid_key`, the server MUST read the instance again from its source, not from a cache, so a restart it has not yet seen is not refused.
  - **One server.** The place MUST run one such server at a time, so no two hold different pins.
  - **Across a restart.** A server that holds its pins in memory loses them, and CRED-2 has it refuse the credentials issued before it started, so one leaked before the restart cannot pin a foreign key after it. A server MAY keep its pins across restarts instead, and takes those credentials then. It MUST write a pin before it answers what the pin allows, and MUST answer 503 `temporarily_unavailable` where it cannot read or write the pins.
  - **Dropping pins.** The server MUST drop the pin of an instance that no longer exists, and a host's pin for a bot no longer assigned to it.
- **BOT-1.** The server MUST resolve the bot, and its attachments, from the credential and what the place runs, never from the request.
  - **A workload that is not a bot's,** or a bot in a namespace the place does not serve, is answered 403 `unknown_bot`.
  - **An attachment the bot does not declare** is answered 404 `not_found`, the same answer as an attachment of another bot.
- **BOT-2.** A request MAY carry `Garam-Bot: <name>`, the bot it is for, and MUST carry it with a host's credential: one naming a host instance of interface 9.
  - **A host's request.** The server MUST resolve the bot from the header against what the place assigned the host instance (interface 9's ASSIGN-1), and MUST answer a request naming none, naming one more than once, or naming one the place did not assign the instance, 403 `unknown_bot`. A bot unassigned is no longer reached, nor is a bot made again under its name since it was assigned, which is another bot (BOT-1).
  - **A single bot's request.** A header naming another bot than the credential's is answered 403 `unknown_bot`. The header selects a bot and never widens what the credential reaches.
  - **Each bot's own.** For a host, PIN-1's pin, LIMIT-2's limit and DIAL-3's bound on an instance's dials are each bot's, so one part of the host neither steals nor starves another's.
  - **A host is one trust boundary.** Bots hosted in one instance share a trust boundary, since every part of a host holds the host's credential, so Shared Bots of one pool can act for each other through their host. A user who wants a bot isolated declares it Dedicated, which runs it as a host of one under its own ServiceAccount (ADR 0047 decision 7).
- **AUTH-2.** A client that is answered 401, whatever its code, MUST wait before its next request: from 1 second, doubling to 60 seconds, reset by an answer that is not 401. The place replaces a credential in its own time, and a server that restarted without its pins refuses the earlier one until then.

## Workspaces

- **WS-1.** `PUT` acquires the workspace of the attachment, with no body.
  - **What it does.**
    - It creates the workspace where none exists, and starts it where it is stopped.
    - A workspace its place stopped on its own (interface 3 LIFE-6), as a Machine its host stopped for its egress, is not started: it is answered `stopped` with the place's reason, `egress-limit` for that stop, until someone answerable for it starts it. The server starts it once on that word: where the Bot's `spec.workspaceStart` (interface 1's START-1) is after the time the place stopped it (interface 3's `Status.StoppedAt`), it starts it and answers it as any started workspace; where the word is absent, or came before the stop, it stays stopped (release 0.10.0).
    - The workspace of a Bot someone had stop (interface 1's PAUSE-1) is neither created nor started, whoever stopped it: where it does not run, it is answered `stopped` with the reason `paused`, or with its place's own reason for a stop of its own (release 0.22.0).
    - Where the workspace was made under another workload, as before an upgrade of the place's image, interface 3's `Create` replaces the workload and keeps the data volume (its LIFE-7). Where the class asks a larger disk and the provider grows a data volume in place (interface 3's LIFE-8), the volume grows and keeps its data. Where it holds another data volume than the class asks otherwise, a smaller disk or a larger one the provider does not grow, it is answered 422 `unsupported` naming the difference, and nothing of its data is deleted.
    - Where it has failed, it recreates the workspace's workload, keeping its data volume as a stop and a start do. An interface 3 implementation whose failed workspace has lost its volume answers `failed` with that reason.
    - Otherwise it changes nothing.
    - **What a start loses.** A stop and a recovery keep the data volume alone, and the token directory is not on it, so an acquire that started or recovered the workspace leaves no token there. The client writes its tokens again with FILE-1 after such an acquire, as TOK-2 writes them.
  - **Naming.** The server names the workspace from the bot's identity and the attachment, so no bot reaches another's, and a bot made again under the same name, with a new identity, gets a new workspace.
  - **The spec.** It builds the workspace's interface 3 spec from the attachment's `resources` and the place's configuration, which has the provider and the size of one that names none: the image for the bot's harness, interface 2's `Port`, and the egress the place gives that provider's workspaces.
  - **What it refuses.** An attachment the server cannot serve is answered 422 `unsupported` with its reason: a provider the place does not run, a harness with no image, a class interface 3 refuses, or a form of attachment this release does not serve.
  - **No view of the bot's tools yet.** Where the bot declares tools and the place holds no view yet of which it holds available, the server MUST answer 503 `waiting_for_gateway` with `Retry-After` in place of the workspace, as TOK-1 does. The acquire is still made, and a later one changes nothing more. An answer of no tools would have a client that reads it once run without the tools it waits on.
- **WS-2.** `GET` answers the same `Workspace` and changes nothing. It answers 404 `not_found` before the first acquire, and waits as WS-1 does while the place holds no view of the bot's tools.
- **The answer.** `Workspace` is:
  - `attachment`: the attachment's name;
  - `phase`: one of interface 3's phases;
  - `reason`: why it is pending, failed or unknown, and empty otherwise, but on a workspace its place stopped on its own, which is answered `stopped` with the place's reason (interface 3's LIFE-6, `egress-limit` for a Machine its host stopped for its egress). Release 0.8.0. A pending workspace its place finds nowhere to run is answered interface 3's `no-room` (LIFE-9), release 0.19.0;
  - `model`: `{"baseUrl": <url>}`, the LLM listener of the place's egress gateway this workspace reaches its model at, which puts the route's own key in place of TOK-1's placeholder (bot ADR 0096). It is absent where the bot's harness reaches its model by the place owner's own login, whose token TOK-1 does not answer (release 0.9.0);
    - `runs` is optional, beside `baseUrl`: the models the route's key is for, where they go by names the bot's declaration does not know, as a cloud's deployments do. The client has the harness run the model the declaration names, for the session or for a task, where that is one of them, and the first otherwise. Absent, it runs the declared one (release 0.18.0, bot ADR 0137);
    - `cloud` is optional, beside `baseUrl`: `{"api": "bedrock" or "vertex", "region": <region>, "project": <project>}`, where `baseUrl` is not the LLM listener but the cloud's own model API, which the harness asks in the cloud's form through the workspace's proxy. The egress gateway puts the key in place of TOK-1's placeholder there, for that host and the path of its models alone. `project` is `vertex`'s (release 0.24.0, bot ADR 0137);
  - `tools`: an array in order of name, one per tool the bot may use, each `{"name": <tool>, "url": <MCP URL>, "trust": <PEM>, "federated": {"audience": <audience>}}` at the tool proxy this workspace reaches, or `{"name": <tool>, "socket": <path>}` at a socket.
    - `trust` is the roots the tool proxy's certificate chains to, where TRUST-1 asks for them.
    - `socket` is the absolute, clean path in the workspace of the Unix socket a controller-mode tool is served at, its MCP endpoint at the socket's root, as interface 8's controller mode serves it (CTRL-2). The place binds the socket's directory into the workspace (interface 3's SOCK-1), so a workspace with no network reaches it. Such a tool has no `url`, `trust` or `federated`, and its token is TOK-1's as any tool's. Added in release 0.7.0. A place whose tool proxy relays the entry (interface 8's CTRL-4) answers it with `url` and `trust` instead, as any tool at the proxy (release 0.15.0).
    - `federated` is present only for a tool whose token the place obtains by an exchange of the bot's own token at the tool's issuer. Its `audience` is the audience that token is issued for, which TOK-1's subject carries.
    - `way` is `true` on a tool that is reached by a run's way: WAY-1 answers its tokens, and WAY-3 says which of them the client writes (release 0.20.0).
  - `services`: an object of each declared service's name (interface 1's SVC-1) to the placeholder the workspace's client sends where it takes a token, absent where the place reaches none. The place binds the placeholder to a route of its egress gateway that obtains the bot's token for the service (interface 3's GATE-2); the workspace holds no token. At a cluster the route is the app connection of the service's name in the workspace's `EgressPolicy`, and its placeholder `{sandbox-route:<name>}`; at a PC it is `{{connection:<name>}}`. **A service the place reaches by no route is absent**, and a place MUST NOT answer a token file, a token or another stand-in for it, so a client holds the service unavailable instead of sending a request that fails with a 401 (release 0.14.0, bot ADR 0108).
  - `identity`: `{"name": <name>, "owner": <owner>}`, what the bot's controller calls the bot and whom it belongs to, each a text a person wrote, which a client passes on as data alone (interface 2's IDENT-1). It is optional, and so is each member: a server answers what its controller told it, and no guess (release 0.25.0).
  - **A tool the place holds unavailable is absent** from `tools`, so TOK-1 waits on none of them. Among them are:
  - **An entry the place serves every bot.** A place MAY answer a controller-mode entry, relayed or at a socket, for bots that do not declare it, and holds its name for itself: a bot's declared tool with a `server` of that name is then absent, and `tools` names the entry once (release 0.16.0, garam ADR-0386).
    - a controller-mode tool at a place that does not serve interface 8's controller mode, or that cannot bind its socket into this workspace;
    - a `secretRef` tool whose Secret does not opt in for its server (interface 1's TOOL-2);
    - a `federated` tool whose `audience` a service of the place's own accepts (TOK-1).
- **TRUST-1.** Where the workspace's system roots do not verify the tool proxy's certificate, a tool's `trust` MUST carry the roots it chains to, as `CheckTrust` takes them: one or more PEM `CERTIFICATE` blocks, `MaxTrustBytes`, 16 KiB, at most, and nothing else. Where they do, it MAY be absent. A server MUST NOT answer a root the proxy's chain does not end in.
  - **The model's `trust`,** the model gateway's roots of releases 0.3.0 to 0.10.0, is removed in release 0.11.0: the egress gateway's listener is reached as the place gives it. At a PC the roots the gateway makes for a workspace reach it outside this interface: the daemon's host sandbox puts them in the workspace's trusted roots (garam#3059).
  - **A root that replaces another** MUST be answered beside it for `TrustOverlap`, an hour, before the tool proxy serves a chain ending in it. The root replaced stays in the answer while a chain ending in it is still served.
  - **Why an hour.** A client writes the trust with its tokens (TRUST-2), at least every 40 minutes, so a new root reaches the workspace before the proxy's chain ends in it.
- **WS-3.** While the phase is `pending`, the answer MUST carry `Retry-After`, and the client MUST NOT read again sooner. A client that is given none backs off from 1 second, doubling to 60.
- **VER-2.** A client MUST read a phase it does not know as `unknown`.
- **What the server deletes.** It deletes a workspace once the bot that owned it is gone, as the place decides it safely (at a cluster, garam-bot-operator ADR 0099). The client deletes nothing.

## Files

- **FILE-1.** `PUT .../files` writes the files of the body, `{"files": [{"path": <path>, "content": <base64>}, ...]}`, each whole, through interface 3's `WriteFile`.
  - **The paths.** A path `p` is taken only where `path.Clean(p) == p`, `p` begins with `TokenDir`, `/run/garam-bot/`, and `p` is longer than it. Any other path MUST be answered 400 `invalid`, and nothing of the body is written.
  - **Links.** The server MUST NOT follow a symbolic link at any component of a path. Code in the workspace can plant a link, and a token written through it would land where that code chose, outside `TokenDir` among other places.
    - **At the final component**, the server replaces the link, never the file the link names.
    - **At any other component**, the directory `TokenDir` itself among them, it writes nothing through the link, and answers 400 `invalid` with that path as a failure of the order below.
    - **How a server holds it.** It resolves each component with no link followed, as `openat2` with `RESOLVE_NO_SYMLINKS` does, and not by reading the path first, which code in the workspace can change between the read and the write.
  - **The size.** The body holds 1 to 16 files. Content above 64 KiB in all MUST be answered 413 `invalid`.
  - **The order.** The files are written in the body's order. A failure answers which path it reached, `{"error": ..., "path": <path>}`, and the files before it stay written.
  - **The answer.** It is 204 once every file is written. A workspace that is not running is answered 409 `not_running`.
- There is no read. The client knows what it wrote.

## Dial

- **DIAL-1.** The dial is an HTTP/1.1 upgrade alone.
  - **The protocol.** The client MUST offer only `http/1.1` by ALPN on the connection it dials on. An upgrade does not exist in HTTP/2.
  - **The request.** `GET .../dial` carries `Connection: Upgrade` and `Upgrade: workspace-access-dial/v1alpha1`, `DialProtocol`, and no body. Any other upgrade token is answered 400 `invalid`. The request names no port.
  - **The answer.** Once the server holds a connection to interface 2's `Port`, 7700, in the workspace, it answers `101 Switching Protocols` with `Connection: Upgrade` and `Upgrade: workspace-access-dial/v1alpha1`.
  - **The splice.** From then on the server MUST pass bytes both ways unchanged until either side closes, and MUST NOT read or log them.
  - **A workspace that is not running** is answered 409 `not_running`.
- **Authentication inside.** The connection authenticates nothing. The adapter's own token, interface 2's AUTH-1, is what the adapter takes.
- **DIAL-2.** A connection broken by the server, a restart among them, MUST be dialled again by the client after a back-off from 1 second, doubling to 60, reset by a 101. The adapter keeps its session and events, so the client reads on from the last event it read.
- **DIAL-3.** The server MUST bound its dials:
  - at most 4 open at once for a workload instance, or for each bot of a host instance (BOT-2), a dial past it answered 429 `temporarily_unavailable`;
  - at most the place's configured number open in all, a dial past it answered 503 `temporarily_unavailable`;
  - a dial idle for 120 seconds closed. That is above interface 2's `MaxWait` of 50 seconds, so a long poll never idles a dial out.
- **DIAL-4.** The server MUST close an instance's open dials when the instance ends, when its bot is gone or is unassigned from its host (BOT-2), and when the workspace stops or is deleted. A dial never outlives the authority it was opened under.

## Session tokens

- **TOK-1.** `POST .../session-tokens` answers `SessionTokens`:
  - `model`: `{"token": <key>, "expiresIn": <seconds>}`, the model's key: the placeholder the place's model route gives this workspace, which the egress gateway's listener replaces with the route's own key, so the key never enters the workspace (bot ADR 0096). `expiresIn` is how long the client keeps it before it asks again, an hour at most, since the place may bind another route meanwhile. It is absent where the bot's harness reaches its model by the place owner's own login (interface 2's MODEL-1 `userLogin`), as a harness at a PC does (release 0.7.0) unless WS-1 names a model for its workspace (release 0.9.0);
  - `tools`: an object keyed by each tool name of WS-1's answer, each `{"token": <token>, "expiresIn": <seconds>}`.

  Each token lives at most an hour, and grants nothing outside its own service and this bot's workspace. The model's key grants nothing outside the egress gateway's listener for this workspace.
  - **A shorter `expiresIn`.** A server MAY answer a token a life shorter than the one it has left, to be asked again sooner, as where it cannot yet say which controller-mode tools it serves the bot, after its own start. A client writes its tokens again by the shortest life answered, as TOK-2 says, so it needs no change.
  - **The issuers.** The server obtains the model's key from the place's binding of the bot's model route by name (bot ADR 0096) and the tool tokens from the place's tool proxy for the bot, and MUST NOT keep them past its answer. A controller-mode tool answered at a socket has its token from the place's own issuer (interface 8's CTRL-1).
  - **No issuer.** A server with no issuer of a token its answer names, or no model route bound for a bot that reaches its model through the egress gateway, MUST answer 503 `waiting_for_gateway`. An answer with no model key, of controller-mode tools at sockets alone, needs only the place's own issuer.
  - **No view of the bot's tools yet.** Where the bot declares tools and the place holds no view yet of which it holds available, the server MUST answer 503 `waiting_for_gateway` with `Retry-After`, and no token is issued. A tool absent from a view the place holds is unavailable, and is not waited for. WS-1 and WS-2 wait the same way.
  - **The body.** The call carries no body, or `TokensRequest`, `{"subjects": {<tool>: <token>}}`.
    - **What a subject is.** For each tool WS-1's answer names `federated`, the client sends the bot's own token issued for that tool's `audience`. The server passes it to the tool proxy, which exchanges it at the tool's issuer (interface 8's FED-1).
    - **What the server takes.** A subject is a JWT the place issued for the calling workload, as it issues the call's credential (CRED-2), and the server MUST check that it:
      - has an `aud` of exactly one audience, the tool's;
      - names the calling bot: the claims that name its workload resolve, as BOT-1 resolves the call's credential, to the same bot's namespace, name and uid. At a cluster those claims are `sub`, `system:serviceaccount:<namespace>:<name>`, and `kubernetes.io`'s `namespace` and `pod`, and the bot is the one whose Pod that is;
      - carries `exp` and `iat`, has not expired, and lives at most `MaxCredentialLife`, an hour;
      - is at most `MaxSubjectBytes`, 16 KiB.

      At a cluster the server may check it as it checks the call's credential for CRED-2, verifying its signature against the API server's ServiceAccount issuer and keys and reading the live Pod it is bound to, whose name and uid must be the calling instance's. A TokenReview of the tool's audience is another way: the API server then verifies its signature, its audience and the Pod it is bound to, but admits a token naming the tool's audience among others and answers no `exp` or `iat`. Either way the server reads the JWT's `aud`, `exp` and `iat` itself, as it reads the call's credential for CRED-2, and refuses one that names more than one audience or that the bullets above refuse.
    - **What is refused.** A subject for a tool the answer does not name `federated`, or one the server does not take, MUST be answered 400 `invalid`, and no token is issued.
    - **A federated tool with no subject.** The call MUST be answered 503 `waiting_for_gateway`, and no token is issued, nor the model's key. A client of an earlier release sends none, and its bot waits as a bot with no issuer does.
    - **Keeping them.** The server MUST NOT keep a subject past its answer. A subject is a token, so SEC-1 binds it.
  - **The place's own audiences.** The place MUST NOT issue a subject for an audience any service of its own accepts, and MUST hold such a tool unavailable (WS-1). At a cluster those are `garam-workspace` (this interface), `garam-connector` (interface 6) and `garam-tool-proxy` (interface 8), and the Kubernetes API server's own audiences, its `--api-audiences`, which default to its service account issuer. Otherwise a Bot could name one of them and have its own credential for that service sent to the tool's issuer.
  - **The order.** A call is refused in this order, the first that applies answering:
    1. the body and its subjects, 400 `invalid`;
    2. a workspace not acquired, 404 `not_found`;
    3. no issuer, or no view of the bot's tools yet, 503 `waiting_for_gateway`;
    4. a federated tool with no subject, 503 `waiting_for_gateway`;
    5. the bot's limit, 429 (LIMIT-1).

    A subject is checked against the tools the view names, so a call the place holds no view for yet may be answered 503 before its subjects are checked.

    None of them takes from the bot's limit.
- **TOK-2.** The client MUST write the tokens into the workspace's token files with FILE-1, and MUST obtain and write new ones before two thirds of the shortest `expiresIn` have passed. So none in the workspace is more than an hour old (interface 2's CRED-1).
- **TRUST-2.** A client that gives its harness a tool's `trust` MUST write it into one file for each tool under `TokenDir` in each of TOK-2's writes, from a read of the workspace (WS-2) made for that write. Where the answer carries no trust, it writes none. A trust `CheckTrust` refuses MUST NOT be written, and the client writes no tokens with it. The trust is no secret, and interface 2's `tools[].trustFile` names its file to the adapter. The model's trust of releases 0.3.0 to 0.10.0, which interface 2's `model.trustFile` named, is removed (TRUST-1).

### A run's way

A **way** is the reach of one of a bot's runs to the place's own tools, those WS-1 marks `way`. The client names it, and its tokens are taken until it ends.

- **WAY-1.** `PUT .../ways/{way}` opens the way of that name, or keeps it open, and answers `SessionTokens` with `tools` alone: a token of the way for each tool WS-1's answer marks `way`, each as TOK-1 says of a tool's token, a shorter `expiresIn` among it.
  - **The name** is 1 to `MaxWay`, 64, letters, digits and `-`, drawn by the client. Any other is 400 `invalid`.
  - **The run.** The call carries no body, or `WayRequest`, `{"run": <name>}`: the name the bot's controller gave the run, of a way's form (release 0.21.0). The server ties it to the way as it opens it, and takes it for each token of a controller's that a call of the way needs, from no call, argument or header beside it. A way stays of the run it was opened for, so one asked for as another's, or as none's, is 400 `invalid`.
  - **A run that ended.** Where the bot's controller says that a run stands no more, the server MAY end its way as WAY-2 does, and answers one asked for it again 409 `run_over` (release 0.23.0, bot ADR 0155). The client MUST ask for none for that run again, SHOULD end the run, and goes on with the workspace without one. It ends the way all the same once its run has ended (WAY-3).
  - **Several may be open,** as where a bot runs more than one task at a time. The server MAY bound them, at no fewer than 16 for each bot, and answers one more 503 `temporarily_unavailable` with `Retry-After`. A way whose last token has expired is ended.
  - **The refusals** are TOK-1's, in its order, but for those of a subject and of the model's key, and the name's comes with the body's. It takes from the bot's limit as TOK-1 does (LIMIT-1).
- **WAY-2.** `DELETE .../ways/{way}` ends that way and no other, and `DELETE .../ways` ends every way of the calling bot. Both answer 204, for one that is not open too.
  - **What an end does.** From the answer on, each token the way was answered is refused at the tool, 401 `invalid_token` (interface 8's CTRL-1), the latest and the ones before alike. A call the tool was asked to make before is answered. One whose body comes after it is not made, whatever was checked of its head.
  - **A name opened again** is another way: it MUST NOT have the tokens of before taken again. Nor does a start of the server, after which no way of before is open.
  - **No limit keeps a way open.** Neither call takes from the bot's limit, and LIMIT-2 alone bounds them.
- **WAY-3.** A client that has each run reach the tools marked `way` by one of its own:
  - MUST draw a name for each run that no run had before, say the run's name where the controller gave it one, and write that way's token for each such tool in place of the one TOK-1 answers;
  - MUST NOT write them before nothing of the run before is left in the workspace (interface 2's LEFT-1), and MUST end the way once its run has ended, trying again where that fails, before it opens another there;
  - MUST end every way with `DELETE .../ways` before it opens its first, and at the end of a run that a process before it gave, since it knows none that one left;
  - MUST open none for a run in a workspace whose adapter cannot tell what is left of a run (interface 2's `seesLeft`), and writes TOK-1's token there;
  - calls neither where WS-1 marks no tool, as at a server of an earlier release, but to end a way it opened, for which a 404 there says that none is open.

  Any other client, one of an earlier release among them, writes TOK-1's token of the tool, which is of no way and ends as every other tool's does.
- **A server that marks no tool `way`** need not serve these calls, and answers them 404 `not_found`.

## Limits

- **LIMIT-1.** The server MUST limit, for each bot, the calls that reach a provider or an issuer: acquire, a write of files, a dial, session tokens, and a way's opening. A call past the limit MUST be answered 429 `temporarily_unavailable` with `Retry-After`, to that bot alone.
  - **What takes from it.** A call refused before a provider or an issuer is asked takes nothing, and no bot's calls take from another bot's. A read of the workspace (WS-2) takes nothing from it.
  - **Its size.** The limit is the server's to choose, and MUST leave room for a client's course: a renewal is one session tokens call and one write of files, a run and each renewal of its way one opening and one write, and a reconnect one dial.
- **LIMIT-2.** The server MUST limit, for each workload instance, every request it takes; for a host instance, for each bot assigned to it, and once more for every request naming none of them, so the limits of one instance stay bounded (BOT-2). The check comes right after the credential verifies against keys the server holds, and before anything else is read for it. A request past the limit is answered 429 `temporarily_unavailable` with `Retry-After`, refused, 404 and 401 requests among them. So a process that sends refused requests costs no one but itself.
- **LIMIT-3.** DIAL-3's bounds are limits too.
- **REN-1.** A 429 or 503 carrying `Retry-After` MUST be waited at least that long, at most 60 seconds. A 503 `waiting_for_gateway` alone MAY be asked again sooner, where interface 9 says that the Bot's login came back (its ASSIGN-4).

## Secrets

- **SEC-1.** Neither side may write a credential, a proof, a token, a file's content or the bytes of a dial to a log, a metric, an event, a status or a refusal: each MUST NOT. The server logs a call with the bot, the call and its outcome, and nothing more.

## Versioning and compatibility

- **A release of `v1alpha1` may add:**
  - a call that reaches nothing in a workspace REACH-1 names;
  - a member of an answer;
  - an error code;
  - a form of attachment WS-1 serves;
  - a phase.

  A client ignores an answer member it does not know (T-2), and reads a phase it does not know as `unknown` (VER-2).
- **REACH-1.** The interface's reach into a workspace is FILE-1's writes under `TokenDir` and DIAL-1's one port, and nothing else. A call that runs a command in a workspace, reads anything from it, writes outside `TokenDir` or reaches another port needs a new version and a decision record. A release of this version MUST NOT add one.
- **A new version is required** to:
  - remove or rename anything, or change a path;
  - widen REACH-1;
  - make a request header required;
  - change what a status means.

  A new version is served at a new path, beside the earlier one while clients move.
- **An added member of an answer** is a release, as `model.trust` was (release 0.3.0), and a tool's `trust` and `federated` are (release 0.4.0). A client of an earlier release ignores it (T-2), and its workspace verifies the server against its system roots, as before. TRUST-2 binds only a client that reads it.
- **A request body that an added answer member asks for** is a release, as TOK-1's `TokensRequest` is (release 0.4.0).
  - **No earlier server is sent one.** A client sends it only to a server whose answer names that member.
  - **No earlier client loses a tool it had.** A tool answers `federated` only where its declaration names a `federated` credential, which no declaration before interface 1's release 0.2.0 does. A bot whose declaration names one waits, the model's key with its tools', until its client sends the subject, as TOK-1 states.
- **A tool's `socket` and an answer with no model key** are release 0.7.0. A client of an earlier release would read a tool with no `url`, and session tokens with no model, so a server answers them only where its clients are of this release or later. At a PC its client is the daemon's host child, `garam-bot run` of the daemon's own build (garam-bot ADR 0063).
- **`Garam-Bot`** is a release, 0.6.0, though BOT-2 requires it of some requests: it is required only with a host's credential, which a place issues only to a host of interface 9, so no client of an earlier release holds one. A single bot's request that carries no header is answered as before.
- **CRED-2's single audience** is a tightening of release 0.4.0: a credential whose `aud` names the server's own audience with another is refused. A Kubernetes TokenRequest asked for the server's audience alone gives exactly that, so no conforming client relies on a credential of several.
- **The wait for a view of the bot's tools** of WS-1, WS-2 and TOK-1 is a tightening of release 0.5.0: a server that answered such a bot no tools and its model key alone answers 503 `waiting_for_gateway` with `Retry-After`, which every client of an earlier release already waits on (REN-1).
- **A new requirement of the server** that no conforming client relies on, a tightening, is a release, as FILE-1's refusal of a link at any component is (release 0.2.0). One a client must act on is a new version.
- **A model at a PC** is release 0.9.0: WS-1 names a model only where TOK-1 answers its token, and a client that reaches its model by the place owner's login uses the model WS-1 names where it names one, with TOK-1's token. At a PC the daemon named one only for a workspace that bound a model API's key at mvmd's LLM gateway (interface 12's LINK-6), which interface 12's release 0.22.0 removes. It now names the egress gateway's listener, with the key's placeholder in TOK-1, for a workspace whose Bot the desktop gave a model key of its harness's model API at the gateway and that declares no subscription (garam#3059). A client of an earlier release ignores the model at a PC and runs on the owner's login, as it did; its client is the daemon's host child of the daemon's own build.
- **A stop by the place** of WS-1 is release 0.8.0: a server answers a workspace its place stopped on its own `stopped` with the place's reason, and starts it no longer. A client of an earlier release reads it as any stopped workspace and acquires it again, which a server of this release answers the same, so it waits as it does for a pending one; a client of this release learns why it waits from `reason`.
- **A start on a word** of WS-1 is release 0.10.0: a server starts a workspace its place stopped on its own where the Bot's `spec.workspaceStart` is after the stop, and leaves it stopped otherwise, as before. No member is added, and a client reads the started workspace as any other.
- **The egress gateway** is release 0.11.0 (bot ADR 0096): WS-1's `model.baseUrl` is the gateway's LLM listener, TOK-1's `model` is the placeholder of the place's model route, and `model.trust` is removed. The removal is made before the first release, where the rule above would otherwise ask a new version: no place runs interface 5's model gateway any more, so no server had a trust to answer, and every client is built in this repository. A client of an earlier release writes the placeholder as it wrote the model's token, and its harness sends it to the listener as it sent the token to the gateway.
- **`machine_limit`** is release 0.12.0 (#2869): a create the place's cluster refuses at its workspace cap is answered 429 `machine_limit`, so a client waits and tries again with an increasing back-off instead of answering the limit as `temporarily_unavailable`. A client of an earlier release acts on the 429 as it does any `temporarily_unavailable` one, waiting and trying again, and loses nothing but the word.
- **`tools` in order of name** is release 0.13.0, a tightening (garam#3042): the client gives its harness the tools in the answer's order, and an ACP harness takes its MCP servers as a list, so a Bot at a PC and at a cluster are given them in the same order (bot ADR 0099 decision 6). The reference server and the cluster's connector already answered so, and the daemon answered its controller-mode tools in the order its Bot declared them. No conforming client relies on an order, so no client changes.
- **`services`** is release 0.14.0 (bot ADR 0108), a member of WS-1's answer: a client reads an answer without it as one of a place that reaches no service.
- **A controller-mode tool by `url`** is release 0.15.0: a place whose tool proxy relays the entry answers it at the proxy (interface 8's CTRL-4). The members are a tool's own, so no client changes.
- **An entry the place serves every bot** is release 0.16.0. The members are a tool's own, so no client changes.
- **Pins kept across a restart** are release 0.17.0 (garam operator ADR 0131): a server that keeps them takes the credentials issued before it started, and one that holds them in memory answers as before. A client signs a proof for each request, so one refused for being signed before the server started, or up to 5 seconds after, is followed by one that is taken: within 7 seconds by AUTH-2's back-off, and later by as much as the client's clock is behind.
- **A model's `runs`** is release 0.18.0 (bot ADR 0137), an added member of WS-1's answer. A client of an earlier release ignores it and asks for the declared model, which the route's gateway then refuses where it is none of them.
- **`no-room`** is release 0.19.0 (bot ADR 0143): a value of WS-1's `reason`, which a client of an earlier release reads as text.
- **A run's way** is release 0.20.0 (bot ADR 0149): `way` on a tool of WS-1's answer, and WAY-1 and WAY-2's calls, which reach nothing in a workspace. A client of an earlier release ignores the member and writes TOK-1's token as before, and one of this release meets a server of an earlier one as a server that marks no tool.
- **A way's run** is release 0.21.0 (bot ADR 0149): `WayRequest`, which a server of release 0.20.0 answers 400 `invalid` (T-2). A client sends it all the same and begins no run until it is taken, since a run named to no one could do nothing at the controller. A cluster's connector and its bots are of one chart.
- **`paused`** is release 0.22.0 (bot ADR 0154): a value of WS-1's `reason` on a stopped workspace. A client of an earlier release reads it as a workspace its place stopped, and waits.
- **A run that ended** is release 0.23.0 (bot ADR 0155): `run_over`, WAY-1's refusal of a way for a run the bot's controller says stands no more. A client of an earlier release takes it as any refusal of a way, and may hold the message until it is told to stop it. A cluster's connector and its bots are of one chart.
- **A model's `cloud`** is release 0.24.0 (bot ADR 0137), an added member of WS-1's answer. A client of an earlier release ignores it and has the harness ask the cloud as it asks the LLM listener, which the cloud refuses. At a PC the client is of the daemon's own build.
- **`identity`** is release 0.25.0: an added member of WS-1's answer. A client of an earlier release ignores it, and one of this release reads an answer without it as one that names neither.
- **VER-1.** Each release has a number, `SpecRelease` in this package, from `0.1.0`, and the `api/` module's tag moves with every release.
- **A deprecated element** is marked so here and in its Go doc comment, stays in its version, and is removed only by a new version.
- **The first stable version, `v1`,** needs two production implementations passing the suite: the cluster connector and the daemon.

## Open questions

- **The rest of an attachment.** This release serves an attachment by `template` with the `Bot` lifetime and `Exclusive` access. A `ref` to a Workspace object, `SharedRead` access and the `Session` lifetime are refused (WS-1). ADR 0050 decides a release that serves a `ref` held `Exclusive` (garam-bot#1361). `SharedRead` stays refused, since interface 3 has no read of one workspace from another, and so does `Session`.
- **A bot's own egress.** Its `permissions.egress` names hosts, which the server does not resolve into interface 3's prefixes in this release. The daemon gives a bot that declares none no network, and one that declares any the place's rule where the place allows internet, and says in the bot's status that the hosts are not enforced.
- **The issuers' wire.** The server obtains a tool token by interface 8's issue surface (ADR 0045), and the model's key from the place's binding of a model route, which the connector's agent-sandbox place makes for a route the Bot names (garam#2715, garam-bot-operator ADR 0120). How a server at a PC reaches them is decided with the daemon.
- **A credential at a PC** is decided with the daemon, as interface 6's is (ADR 0039).
- **Several workspaces for one bot.** A client drives its first attachment. Whether interface 2 reaches more than one is not decided.
