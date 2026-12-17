# ADR 0338: A connector dials garam a live channel that carries fixed workspace calls; garam authorizes the person and the connector checks the workspace

> Status: accepted
> Date: 2026-12-17

Drafted for #2998. The issue named ADR-0327 for this record; that number
was already taken by the browser API's `/v1` record, so this record takes
0338. The connector's side is garam-bot-operator
[ADR 0116](../../../bot/operator/docs/architecture/adr/0116-pass-the-live-channels-calls-to-mvmds-node-api-only-for-a-workspace-the-connector-made-under-its-own-credential.md).
The wire is `bot/api/cluster-connection/v1alpha2/README.md`.

## Context

- **What a person does on a workspace needs a path into the cluster.**
  A terminal, the workspace's files, a guest port's preview, waking and
  pausing the workspace: each is a call on the node that runs the
  workspace, and each answers in under a second or streams both ways.
  Interface 4 (v1alpha1) carries declarations down and reports up by the
  connector's long poll, which suits neither.
- **garam holds no right in an organization's cluster.** No kubeconfig,
  no token of it and no inbound port
  ([ADR-0184](./0184-a-connected-cluster-is-a-machine-identity-that-registers-once-with-a-one-time-token-and-a-key-it-generates.md),
  garam-bot-operator ADR 0091). The organization holds the cluster's
  operation and its security.
- **mvmd serves the node's calls.** mvmd's node API (mvmd ADR 0125,
  built in mvmd#1085) answers wake, pause, terminal, files and ports on
  the node that runs a Sandbox, to a caller whose ServiceAccount the
  cluster's administrator binds to the `mvmd-node-api` ClusterRole.
- **A cluster often reaches garam only through an outbound proxy.** The
  connector's long poll already goes through one.

## Decision

1. **The connector dials, garam never does.** The connector opens a
   channel to garam at the URL it registered at, authenticated as its
   record as every interface 4 call is, with no new certificate, key or
   port, and keeps it open, opening it again after every end.
2. **The channel is one WebSocket carrying HTTP/2.** The connector makes
   a WebSocket handshake over HTTPS and HTTP/1.1, which a forward proxy
   and most reverse proxies pass; on its byte stream garam is the
   HTTP/2 client and the connector the HTTP/2 server. Each call is one
   HTTP/2 stream, so many calls run at once and a terminal streams both
   ways. HTTP/2 PINGs keep it alive through a proxy and end a dead one
   within 45 seconds.
3. **It carries a fixed table of calls and nothing else.** Wake, pause,
   terminal, file read, write, patch and remove, file list and search,
   port list, expose and close, and a guest port's proxy, each on a
   workspace named by its bot's declaration identifier and attachment.
   No Kubernetes API call travels it, and no call that makes, changes or
   deletes a workspace: those go by declaration alone. Exec and restart
   are not in it.
4. **garam authorizes the person; the connector checks the workspace.**
   garam decides whether the person, or the program acting for one, may
   make the call on that bot, and sends it only on the channel of the
   record the bot is placed on, which is of the bot's organization. The
   connector serves it only on a workspace it made for a Bot it applied
   from a declaration of its own record it still holds, and answers any
   other as unknown, so a garam that erred, or anyone who took a
   channel's other end, reaches nothing the connector did not make.
5. **The connector calls the node API under its own credential.** A
   ServiceAccount token of the connector's, issued for mvmd's node API,
   which the chart binds to `mvmd-node-api` in the agent-sandbox
   namespace alone. garam's credential never reaches the node, and the
   node's never reaches garam.
6. **Nothing of a call is logged**, on either side: no body, no query
   value, no header value.
7. **A channel's end changes nothing in the cluster.** Declarations,
   reports and the running workspaces go on; only the calls in flight
   end.
8. **The wire is interface 4's new version, v1alpha2**, beside v1alpha1,
   which stays as it is. A connector of v1alpha1 alone opens no channel,
   and garam then offers its cluster's bots no live call.

## Consequences

- garam-server holds one channel per cluster record, routes a call to
  the channel of the bot's placement, and refuses one of another
  organization before it is sent.
- The browser API's routes and permission actions for these calls, the
  console's view of a channel's state (#2996) and a WebSocket to a
  guest port (#3010, by HTTP/2's extended CONNECT) are each their own
  work.
- An organization turns the channel on by naming, in the chart, the CA
  that its nodes' node API is verified against; without it the
  connector opens no channel and all else works as before.

## Rejected

- **garam dialing the cluster, or the connector opening a port.** It
  needs an inbound path or a credential of the cluster in garam, which
  ADR-0184 and garam-bot-operator ADR 0091 rule out.
- **Forwarding the Kubernetes API, or `kubectl exec`, over the channel.**
  It hands garam the cluster's API under the connector's rights, which
  are far wider than the calls a person makes, and the node API already
  serves those calls.
- **HTTP/2 directly over TLS, or gRPC.** Many outbound proxies and load
  balancers in front of garam pass HTTP/1.1 upgrades but end or
  downgrade HTTP/2, and gRPC adds a framework neither end needs; the
  WebSocket costs one handshake and carries the same HTTP/2.
- **A multiplexer of our own on WebSocket messages.** HTTP/2 already
  gives streams, flow control, cancellation and liveness, and both ends
  have it in the Go module set they already use.
- **Long polling for the calls.** A terminal and a file transfer stream
  both ways; a poll adds a round trip to every keystroke.
