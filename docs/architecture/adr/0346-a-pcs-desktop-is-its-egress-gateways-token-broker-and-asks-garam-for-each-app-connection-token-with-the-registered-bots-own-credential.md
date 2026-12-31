# ADR 0346: A PC's desktop is its egress gateway's token broker, and asks garam for each app connection token with the registered bot's own credential

> Status: accepted; superseded in part by
> [ADR-0367](./0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)
> (decisions 2 and 3: every bot is named, and garam is asked with an
> exchanged token) and by
> [ADR-0374](./0374-the-desktop-calls-garam-as-a-bot-with-a-delegated-dpop-token-for-the-one-action-each-path-needs-and-keeps-and-reads-no-registered-bot-credential.md)
> (the connection token is asked for with a delegated token); decision 5
> amended by
> [ADR-0483](./0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)
> (a stand-in is bound for a connection with no tools alone; not built)
> Date: 2026-12-19

Drafted for #2991. The issue asked for a PC section added to ADR-0344;
that record is merged and frozen, so this is the new record that
carries it, as ADR-0344 did for ADR-0342. The gateway's side is sluice
ADR 0008 and mvmd ADR 0174; the route is `api/openapi.yaml`
`issueRegisteredBotConnectionToken`; how garam-server answers and
records it is garam-server's `clusters.md`; the desktop's side is
[desktop-hub.md](../desktop-hub.md) §Organizations.

## Context

- **ADR-0342 lets a registered personal bot use its organization's
  app connections** through its gateway: the PC's sluice asks a broker
  for a short access token, and garam decides from the caller's
  credential and its own records which bot asks. ADR-0344 built the
  cluster's side; a PC had none.
- **sluice asks one broker, at one address** (sluice ADR 0008 item 5):
  `--token-broker unix:///<path>` on a PC, whose permissions are the
  authentication. On a PC the request's `workspace` and `principal`
  are empty and "the broker knows the workspace by the socket the
  request came in on". The desktop runs one sluice for every bot on the
  PC (bot ADR 0096 decision 5), each bot a workspace known by its own
  sockets, so the one broker socket does not tell the bots apart.
- **A sluice table's workspace may still name a Sandbox.** The control
  API takes a workspace with `sandbox` (a DNS label namespace, a DNS
  subdomain name, a uid) and no principal, and the gateway passes both
  on and judges neither (sluice ADR 0008 item 2). Only the desktop
  writes the table, over its control socket in a folder of mode 0700.
- **A registered bot already acts with its own credential**
  (ADR-0255): the desktop keeps it in the keyring and presents it for
  the bot's mail, chat, presence and access trace. It stands for one
  active registration and stops when that ends.

## Decision

1. **The desktop is the PC's token broker.** It serves
   `sluice.token.v1.TokenBroker/IssueToken` on a Unix socket of mode
   0600 in the gateway's folder (`egresssocket.TokenBroker`), whose
   parent is the owner's and mode 0700, and starts sluice with
   `--token-broker unix://<that socket>`. No workspace's sandbox binds
   that folder, so no bot can reach the socket. There is no
   TokenReview and no bearer token: the socket's permissions
   authenticate the gateway.
2. **The desktop names the workspace in its own table.** For each
   active registered bot whose credential it holds, the workspace it
   writes names `sandbox` {namespace `garam-desktop`, name the
   workspace's id, uid the registration's id on this PC} and no
   principal. The broker takes the bot from that Sandbox by its own
   records (the active registration with that id whose bot has that
   workspace id) and refuses `PERMISSION_DENIED` for any other, and
   `INVALID_ARGUMENT` for a request with no Sandbox. It never reads the
   request's principal. This departs from sluice ADR 0008's and mvmd
   ADR 0174's wording that a PC names neither, and changes neither's
   wire: the gateway passes on what the table gave it.
3. **garam is asked with the bot's own credential.** The broker calls
   `POST /v1/orgs/{org}/registered-bots/{bot}/connections/token` with
   the connection's name, presenting the credential of the bot it
   named, once per gateway request, and answers at once with garam's
   token or the gRPC code of garam's refusal: 403
   `PERMISSION_DENIED`, 404 `NOT_FOUND`, 409 `FAILED_PRECONDITION`,
   and any other answer, an answer that does not check (as CTOK-4
   checks one) and no answer `UNAVAILABLE`. It carries none of
   garam's message.
4. **garam decides from its own records, in this order:** the
   credential stands for the active registration the path names, or the
   answer is 404 as for every route the credential reaches; the
   organization holds the connection; its allow list names the bot or
   every bot; its status. An allow list may name an active registered
   bot of the organization by its GRN, as it names a declared bot.
   garam records each issue and each refusal past the credential with
   the organization, the bot and the connection and no cluster or
   Sandbox, beside the cluster's in the same record.
5. **The desktop binds what the allow list grants.** On each round of
   its registered bots' carrier it reads, with the owner's session, the
   organization's connections and the providers' hosts, and binds to
   each such bot's workspace a `broker` secret for every connection
   whose allow list names that bot or every bot: the provider's hosts,
   and a stand-in `{{connection:<name>}}` the bot writes as the whole
   value of the header the token goes in. The hub tool
   `list_app_connections` answers a registered bot its connections, the
   hosts and the stand-in of each. A connection the owner cannot read
   is bound to nothing; garam still decides every token.
6. **No side keeps a token.** The broker holds one only to answer the
   one gateway request it asked for, and logs none; sluice keeps it in
   memory until the earlier of its expiry and five minutes (sluice ADR
   0008 item 8); the refresh token never leaves garam.

## Consequences

- garam-desktop links sluice's `tokenapi` and runs sluice of the same
  release as its `egressapi` (v0.1.0-dev.3 here), as ADR 0001 of sluice
  asks of a caller.
- A PC whose garam-server is older than this route gets 404 for every
  token, answered `NOT_FOUND`; nothing else changes.
- A registered bot whose credential the PC lost gets no broker secret,
  so its app requests leave without a token and the app refuses them.
- Each request that needs a token costs one HTTPS call to garam at most
  every five minutes per bot and connection.

## Signs the decision was wrong

- sluice gains a way to tell a PC's broker the workspace, such as one
  broker socket per workspace, and the Sandbox the desktop writes is
  the odd one out.
- A registered bot's credential reaches enough routes that a stolen
  one costs more than the bot's mail; a token for the gateway alone
  would then be its own credential.
- An organization wants a PC's tokens refused by where the bot runs,
  which the registration records and this route does not read.

## Options considered

- **One sluice for each registered bot, each with its own broker
  socket.** It matches "the socket the request came in on", and costs a
  process, a key, a CA and a socket folder per bot, with the host
  sandbox routing each bot to its own gateway.
- **Ask sluice to send a PC workspace's id.** The cleanest wire, and a
  change to sluice's contract and a new tag the PC would wait on.
- **A body that names the bot, at a route of its own.** The credential
  already names one bot; a second name could only disagree with it, and
  every other route the credential reaches takes the bot from the path.
- **Let the bot's credential list the connections it may use.** It
  would widen the credential to the organization's connection list;
  the owner is a member who reads that list already.
