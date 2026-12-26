# cluster-connection v1alpha2

v1alpha2 is v1alpha1 and the **live channel**: a connection the connector opens to garam and keeps open, over which garam sends the calls a person makes on a bot's workspace (its terminal, its files, its ports and their preview, waking and pausing it) and the connector passes each to the workspace's node, by the workspace node API v1 of [specs/sandbox-capabilities](https://github.com/garamsh/garam/tree/specs/sandbox-capabilities/v1.0.0-rc.2/specs/sandbox-capabilities). Decided in garam root ADR-0338 and garam-bot-operator ADR 0117 (garamsh/garam#2998). This directory's Go package holds the channel's paths, its calls, its problems and the server's end of the channel.

The key words MUST, MUST NOT, SHOULD and MAY are used as RFC 2119 defines them.

## Status and what it holds

- **Version:** `v1alpha2`, pre-stable. **Release:** `SpecRelease` in this package, from `0.1.0`; this text is `0.2.0`.
- **v1alpha1 stays as it is.** Every requirement of [`../v1alpha1/README.md`](../v1alpha1/README.md) holds in v1alpha2 unchanged, at its v1alpha1 paths: registration, authentication, key rotation, declarations, namespace claims and reports. v1alpha2 adds the channel and changes nothing of them. A client of v1alpha1 alone opens no channel, and garam then sends no call to its cluster.
- **What carries what.** Making, changing and deleting a workspace go by declaration alone (v1alpha1). The channel carries the calls below and nothing else: no Kubernetes API call, and no call that makes, changes or deletes a workspace.
- **Implementations:** the server end is `Accept` in this package, which garam's connection service in `garamsh/garam-server` runs; the client end is the connector's `internal/livechannel` in `bot/operator`.

## The channel

- **CH-1. The client opens it, outbound.** The client makes a WebSocket opening handshake (RFC 6455) at `GET /cluster-connection/v1alpha2/clusters/self/channel`, relative to the base URL v1alpha1's T-3 names, over HTTPS and HTTP/1.1, offering `http/1.1` alone in TLS ALPN since the server may offer `h2` beside it, through the proxy it reaches garam through, verifying garam as T-2 says. The request carries `Authorization: Bearer <token>`, a token of its record as AUTH-1 says, and `Sec-WebSocket-Protocol` naming `h2.cluster-connection.garam.sh`. The server authenticates it as AUTH-2 says, answering 401 where it fails, and otherwise answers 101 naming the same subprotocol. A client answered 401 exchanges once more and opens the channel once more (AUTH-3). T-1 holds: the server never connects to the client, and the client opens no port.
- **CH-2. What it carries.** Each side sends only binary messages, and the payloads of one side's messages, in order, are one byte stream. On the two streams the sides speak HTTP/2 (RFC 9113) with prior knowledge: **the server is the HTTP/2 client and the client the HTTP/2 server**, so the server sends the connection preface and every request, and the client answers them. Each call is one HTTP/2 stream; a request's body and its answer's body are streamed both ways at once. A text message ends the channel.
- **CH-3. One channel per record.** The server holds at most one channel for a record. A channel opened again replaces the one it held: the server sends that one's calls in flight no new call, and lets them end. The client keeps one channel open while it runs.
- **CH-4. Liveness.** Each side sends an HTTP/2 PING once it has read no frame for 30 seconds, and ends the channel when the PING is not answered within 15 seconds. The PINGs also keep a proxy between them from closing an idle channel.
- **CH-5. Opening it again.** The client opens the channel again after every end, waiting at least 1 second, doubling to 60 seconds, back to 1 second after a channel that stayed open 60 seconds or more. A 429 to the handshake is waited as T-6 says.
- **CH-6. The calls.** The server sends only the calls of this table, each on a workspace: a bot by its declaration identifier (the `<id>` of `grn:<org>/iam/bot/<id>`) and the name of one of its workspace attachments (interface 1's `spec.workspaces[].name`). Each is the workspace node API v1 call of the same name ([specs/sandbox-capabilities](https://github.com/garamsh/garam/tree/specs/sandbox-capabilities/v1.0.0-rc.2/specs/sandbox-capabilities) v1.0.0-rc.2), whose request and answer bodies, media types and status codes it carries unchanged. The client answers any other method or path `unknown-call`, and a path not in its clean form too.

  | Method | Path below `/v1alpha2/bots/{bot}/workspaces/{attachment}/` | Node API call | Query passed |
  |---|---|---|---|
  | POST | `wake` | wake | none |
  | POST | `pause` | pause | none |
  | POST | `terminal` | terminal | `container` |
  | GET, PUT, PATCH, DELETE | `file` | file read, write, patch, remove | `path`; `owner` for PUT and PATCH; `container` |
  | GET | `files` | file list | `path`, `container` |
  | GET | `files/search` | file search | `path`, `pattern`, `container` |
  | GET | `ports` | port list | none |
  | PUT, DELETE | `ports/{port}` | port expose, close | none |
  | any | `ports/{port}/proxy/{path...}` | port proxy (preview) | all |
  | POST | `ports/{port}/socket/{path...}` | port proxy, a WebSocket (CH-13) | all |

  Exec and restart are not calls of this release. Every request names the authority `connector`.
- **CH-7. Whose workspace.** The client serves a call only on a workspace it made: of a Bot it applied itself from a declaration of its record it still holds, at the place that declaration names and with the UID of the object it made (the bots interface 6 answers, AUTH-5), and of that Bot's attachment, the workspace its release made for it. Any other, a Bot of another record, a cluster-owned Bot and an attachment with no such workspace among them, is answered `unknown-workspace`, and none is told apart from a Bot that does not exist.
- **CH-8. What reaches the node.** The client passes a call to the node API of the node that runs the workspace, at the call's node API path on that workspace's Sandbox, with the query parameters the table names and no other, and with its own credential for the node API in `Authorization`. Of the request's headers it passes `Content-Type` and `Accept` alone, and of the answer's the same; the port proxy passes the end-to-end headers both ways but `Authorization`, which it replaces with its own. HTTP/2 carries no protocol upgrade (RFC 9113 §8.2.2), so a WebSocket to a guest port is the socket call of CH-13 rather than an upgrade of the port proxy.
- **CH-9. Who may ask.** The server authorizes the person, or the program acting for one, before it sends a call, and sends it only on the channel of the record the bot's declaration is placed on, which is of the bot's own organization. The client does not learn who asked: it checks only CH-6 and CH-7.
- **CH-10. Nothing of a call is logged.** Neither side logs a request's or an answer's body, a query value or a header value. The client logs a call's bot, attachment, call and status.
- **CH-11. The client's own answers.** Where the client answers a call itself, rather than relaying the node's answer, it answers an RFC 9457 problem (`application/problem+json`) whose `type` is `tag:garam.sh,2026:cluster-connection/v1alpha2/<name>`:

  | `<name>` | Status | When |
  |---|---|---|
  | `unknown-workspace` | 404 | CH-7 |
  | `unknown-call` | 404 | CH-6 |
  | `workspace-unreachable` | 503, `Retry-After: 1` | the workspace's Sandbox names no node endpoint yet, the node API did not answer, or the client could not read its own credential |

  A node API's own problem (`tag:sandbox.garam.sh,2026:node-api/<name>`) is relayed as the node answered it.
- **CH-12. A channel's end changes nothing in the cluster.** Ending a channel, or failing to open one, ends only the calls in flight. The client goes on applying declarations, reporting, answering interface 6 and serving workspaces, and every running workspace keeps running.
- **CH-13. A guest port's WebSocket.** The socket call carries one WebSocket (RFC 6455) between garam and a guest port, its opening handshake's headers in the call's headers and its frames, as bytes, in the call's request and answer bodies, both streamed at once (CH-2). The server sends it for an opening handshake it was asked, with that handshake's `Sec-WebSocket-Key`, `Sec-WebSocket-Version`, `Sec-WebSocket-Protocol` and `Sec-WebSocket-Extensions` and its other end-to-end headers, and without `Connection` and `Upgrade`. The client makes that handshake to the node API's port proxy at the call's path and query, over HTTP/1.1, as CH-8 says of the port proxy. Where the node answers 101, the client answers 200 carrying the node's `Sec-WebSocket-Accept`, `Sec-WebSocket-Protocol` and `Sec-WebSocket-Extensions`, and then writes to the answer's body every byte the node sends and to the node every byte of the request's body, until either side ends; the server takes only that 200 as the WebSocket's opening. Any other answer of the node is relayed as the port proxy relays one, without `Sec-WebSocket-Accept`. The client neither reads nor logs a frame (CH-10). This is the node API's own WebSocket at its port proxy; RFC 8441's extended CONNECT is not used, since Go's HTTP/2 server offers it only to a process started with `GODEBUG=http2xconnect=1` (garam root ADR-0343).
- **CH-14. Which Sandbox answered.** On every answer the client relays from the node API, and on the 200 of CH-13, the client names the UID of the workspace's Sandbox in `Garam-Sandbox-Uid`. The server builds a guest port's preview address from it, and takes a preview's answer only from the Sandbox the address names (garam root ADR-0343). The client's own answers of CH-11 carry none.
- **CH-15. Which container.** A workspace's Pod may hold several containers where the cluster announced `multi-container/v1` (v1alpha1 REP-16; [specs/sandbox-capabilities](https://github.com/garamsh/garam/tree/specs/sandbox-capabilities/v1.0.0-rc.2/specs/sandbox-capabilities), MULTI-1 to MULTI-11). The terminal, file and file-search calls then take the query `container=<name>`, which the client passes to the node API as every query of the table. Absent, the call acts in the main container: the one the Pod's annotation `kubectl.kubernetes.io/default-container` names, or its first container where that names none. A name the Pod does not hold is the node API's own problem `container-not-found`, 404, relayed as it came (CH-11). The server MUST NOT send `container` where the cluster did not announce `multi-container/v1`. Ports, the preview proxy and the socket act on the Pod.

## Compatibility

v1alpha1's §Compatibility holds for v1alpha2: within it a release may add an optional member, a call, a problem or a query parameter, and anything else is a new version at a new path.

Release 0.3.0 (garamsh/garam#3174, garam root ADR-0357):

- **CH-15, an added query parameter.** The terminal, file and file-search calls pass `container`. A client of 0.2.0 or earlier drops it (CH-8), so a server that sends it acts in the main container, and a server sends it only where the cluster announced `multi-container/v1` (v1alpha1 REP-16).

Release 0.2.0 (garamsh/garam#3010, garam root ADR-0343):

- **CH-13, an added call.** A client of 0.1.0 answers the socket call `unknown-call` (CH-6), and a server answers the WebSocket it was asked as not opened.
- **CH-14, an added header.** A server reads an answer without `Garam-Sandbox-Uid`, a client of 0.1.0's among them, as one from a workspace whose Sandbox it does not know, and serves no preview of it.
