# Clusters

What an organization records about a cluster it connected, as the units
here meet it: a user's own cluster, EKS or any conformant one, whose
connector dials garam and authenticates as that record
([ADR-0184](./adr/0184-a-connected-cluster-is-a-machine-identity-that-registers-once-with-a-one-time-token-and-a-key-it-generates.md)).
The record is an instance of the organization's installation of the
`garam-bot-connector` app, `grn:<org>/iam/instance/<id>`, and what it
authenticates with is every instance's ([apps.md](./apps.md)),
superseding ADR-0184 decisions 1, 2 and 9
([ADR-0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md)).
What garam declares for it, what it reports and its bots' tokens are
the bot domain's ([bots.md](./bots.md)).

Four specifications are authoritative for the wire, and this document
states only what a client here relies on of them:

- `bot/api/cluster-connection/v1alpha1/openapi.yaml`, interface 4, for
  what a connector calls (registration, the exchange, rotation, the
  declarations and the report), with `README.md` beside it for the
  behaviour;
- `bot/api/cluster-connection/v1alpha2/README.md`, interface 4's live
  channel, for the calls garam sends a connector;
- `api/openapi.yaml`, tag `instance`, for what a person's client calls
  (an instance, its registration token and its keys);
- `api/machine.yaml`, tags `identity` and `default-cluster`, for the
  token exchange and the default cluster's operator.

No unit is a cluster's own: this document holds what is true of an
instance because it is a connected cluster, and the terms the app
system's registration, exchange and rotation hold for every instance,
first met here. How garam-server stores and serves them is
garam-server's `clusters.md`.

## Current decisions

- **Only an organization registers a cluster, and garam.sh offers none**
  ([ADR-0323](./adr/0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md),
  [ADR-0325](./adr/0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md)).
  An organization's bots run on a cluster it registered and operates, or
  on a desktop connected to it, and a personal bot runs on its owner's
  PC alone, so no person registers a cluster or holds an instance. The
  code still holds the default cluster, which the bullets below
  describe as built; it is off unless garam-server's deployment turns
  it on (`GARAM_DEFAULT_CLUSTER`, #2996), and off, no organization gets
  a default instance and no list or placement offers one made before.
  An administrator registers a cluster as
  [guides/organization-cluster.md](../guides/organization-cluster.md)
  states.
- **No plan and no limit counted in bot run time**
  ([ADR-0326](./adr/0326-garam-has-no-plan-or-limit-counted-in-bot-run-time.md)).
  The default cluster sets no plan, cap of concurrent bots or machine
  size of a plan, and counts no hours (#2997).

- **A connected cluster is an instance of `garam-bot-connector`,
  `grn:<org>/iam/instance/<id>`, in one organization** (ADR-0192
  decisions 1 and 11). garam mints the identifier, sixteen hex digits
  from a cryptographically secure source, because the connector learns
  its identity at registration and is configured with none before it.
  The organization installs the app once, and each cluster is an
  instance of that installation, which `garam-bot-connector`'s
  `instances` setting of `many` admits. The record, its routes, the
  actions they are decided on and the roles that hold them are
  [apps.md](./apps.md)'s, and every instance's registration, exchange,
  rotation and revocation are what the bullets below describe for a
  cluster.
- **Every cluster garam reaches is such a record**, the one garam's
  own deployment runs on included, and garam issues no PEM for a
  cluster
  ([ADR-0185](./adr/0185-every-cluster-garam-reaches-aurora-included-connects-by-the-connector-and-its-one-time-token.md)).
- **A registration token is answered once, and stored only as a
  hash** (ADR-0184 decision 3). It is 256 bits from a cryptographically
  secure source behind `garam_crt_`, answered by `createInstance` and
  by `reissueInstanceRegistrationToken`, under `Cache-Control:
  no-store`. A record holds one at a time: minting another replaces
  it. It is refused an hour after it was minted (REG-5), and it is
  spent when it is presented, however the registration fares (REG-3):
  it is spent before the key is read. A record deleted between the
  spend and the bind is refused as an unknown token is. The answer
  carries where the connector reaches garam, `connection`: the machine
  listener's URL, the machine origin and the root its certificate
  chains to, which a cluster's chart is given beside the token. It is
  absent where the deployment configures no machine listener for the
  browser API to name (#2996).
- **Registration is throttled per source address before the token is
  read** (REG-8): `GARAM_INSTANCE_REGISTRATION_LIMIT` a minute, ten
  unless set, past which a request is answered 429 and spends
  nothing. No deployment runs without the bound, and a conformance
  run raises it. A listener with no token endpoint configured serves
  no registration, since it would have no `tokenUrl` to answer.
- **`tokenUrl` is the one a caller outside the cluster reaches**
  ([ADR-0214](./adr/0214-the-token-endpoint-is-also-accepted-and-answered-under-the-machine-issuer.md)): `<GARAM_MACHINE_ISSUER>/oauth/token` where
  the issuer's host differs from the configured token URL's, and the
  configured URL otherwise. The exchange and a rotation are accepted
  under either name.
- **A registration binds the public half of an RSA key of 3072 to 4096
  bits** (REG-1, REG-2). REG-1 sets the floor, and the cap is garam's,
  the operator's key bound (`operator.MaxKeyBits`). A JWK naming a
  private member (`d`, `p`, `q`, `dp`, `dq`, `qi`, `oth`), another
  algorithm or another use is refused. The key becomes the record's
  only live key: every key held before is withdrawn, with its tokens
  (REG-6).
- **The connector's assertion is exchanged on `/oauth/token`**, under
  the operator's `private_key_jwt` profile, verified against the
  record's live keys (AUTH-1). The exchange picks the instance's
  profile by `client_id`'s GRN type, and an instance's token names no
  audience.
  A token is `garam_ct_` and 256 bits, valid for an hour, stored only
  as a hash, and read on every request against the record and the
  key it was exchanged under, so a deleted record or a withdrawn key
  refuses it on the next request (AUTH-2).
- **A cluster's token reaches the cluster-connection routes alone**
  (AUTH-4): garam refuses an instance's token on every route of
  `api/machine.yaml` its app's machine operations do not list, and
  garam-bot-connector lists none of them. The declarations and reports
  routes refuse with 401 a token of an instance whose app does not list
  them, and any other caller's; the registration and the rotation are
  the app system's own, which every instance reaches. The bot-token mint
  AUTH-4 also names is the bot domain's exchange ([bots.md](./bots.md)).
- **A rotation needs the current key's authorization and the
  successor's proof** (ROT-1, ROT-2), verified before anything is
  written, so the bearer token alone rotates nothing. Each cluster's
  rotations are bounded, ten a minute, before any signature is
  verified, and past it answered 429 `throttled`. A listener whose
  token URL does not end in `/oauth/token` serves no rotation, and
  answers it 503 rather than `invalid_proof`. Both JWSs' jtis
  are spent in the transaction that adds the key. The predecessor
  retires 24 hours after the rotation, and both are live until then
  (ROT-3). A record holds two live keys at most: a third is refused
  409 `too_many_keys`. A rotation to a key a rotation made live, while
  it is live, is answered as the first was, from the key it succeeded,
  which the key's row names. A rotation to any other key the record
  has held is refused 400 `invalid_request`, the key registration
  bound included (ROT-4).
- **An organization withdraws a key, re-registers or deletes the
  record**, and each takes effect on the connector's next request
  (ADR-0184 decision 7): `revokeInstanceKey` withdraws one key and its
  tokens, a registration withdraws every key held before, and deleting
  the record, or the installation it is an instance of, cascades to its
  keys and tokens, and to what the bot domain keeps for it
  ([bots.md](./bots.md)). `listInstanceKeys` answers each key held,
  with its state.
- **`lastContactAt` is the time a record's token last resolved**, to
  within a second (ADR-0188 decision 4).
- **The wire is the interface's own specification, read in place**
  ([ADR-0186](./adr/0186-the-cluster-connection-routes-are-served-from-the-interfaces-own-specification-vendored-at-a-pinned-commit.md),
  superseded in part by ADR-0196).
  `bot/api/cluster-connection/v1alpha1/openapi.yaml` is authoritative
  for the shapes, and `README.md` beside it for the behaviour;
  garam-server generates its routes from that file and serves every
  route the interface defines, and no copy of it remains.
- **A connector is told apart by the address it connects from and by
  its subject**
  ([ADR-0200](./adr/0200-the-machine-listener-reads-a-clients-address-from-a-proxy-protocol-header-only-from-configured-proxies-and-labels-an-exchange-by-the-subject-it-issued-to.md)).
  The per-address bounds read the TCP peer, or, from a peer listed in
  `GARAM_MACHINE_TRUSTED_PROXIES`, the source address of the PROXY
  protocol header it opens each connection with; no forwarded HTTP
  header is read. `garam_machine_token_exchanges_total` carries
  `client_id`, the subject a token was issued to, and an instance's
  exchange reads apart from an operator's by it.
- **Decided, not built: the interface and the connector move here**
  ([ADR-0196](./adr/0196-garams-connectors-are-the-module-connector-tagged-and-released-on-their-own-and-interface-4-is-garams-lib-cluster-connection.md),
  #2133). Interface 4 becomes garam's library
  `lib/cluster-connection/`, authoritative for the wire and the
  behaviour, and the vendored copy, its pin and `check-vendor` go.
  The connector is garam's module `connector/`, released on its own
  `connector/v*` tags, and garam-bot ships none.
- **Built in part, decided in the rest: every organization has a
  default-cluster instance, served by one connector garam runs**
  ([ADR-0246](./adr/0246-every-organization-has-a-default-cluster-instance-of-a-platform-app-of-its-own-that-one-connector-run-by-garam-serves.md),
  #2502). A platform app,
  `garam-default-cluster`, is installed automatically in every
  organization with the fixed policy `iam:bot.host`, and its one
  instance; both are written with the organization, and were written
  for every organization that existed before, and the system `permit`
  `installation-bot-host` lets the installation host bots on itself
  (#2711, built). The organization lists it (`defaultCluster: true` on the
  instance), places and tombstones declarations on it, and gets 403 on
  updating, deleting, re-registering or issuing or revoking keys of it
  and on withdrawing its installation's hosting, as `DELETE` of the
  installation is refused (#2722, built); a `forbid` of `iam:bot.host`
  stays its one way to stop the cluster. The operator the
  deployment registers as the default cluster's (`garam default-cluster
  operator <operator-grn>`, one record, #2712 built) lists those
  instances in pages (`GET /default-cluster/instances`, after a GRN
  cursor) and obtains a registration token for each (`POST
  /default-cluster/instances/{instance}/registration-token`) on the
  machine API, and one connector registers a key per instance. Any
  other caller, an organization's own operator and a person among them,
  gets 403, and an instance that is not a default one 404. garam
  decides this by comparing the caller with that record, not by a
  policy permit, because tenant isolation forbids a decision across
  organizations and an action an Operator may hold is one an
  organization delegates; no organization role holds it. Each token,
  and each refused request for one, is a credential event in the audit
  of the instance's organization; the list hands out GRNs only and is
  not one. The connector, `connector/cmd/default`, is built (#2713):
  it authenticates as that operator with the operator's own key,
  lists the instances in pages after a kept cursor, takes a
  registration token for each it holds no key for and registers one key
  of its own, and long-polls each instance's declarations after that
  instance's kept cursor and reports for it, each instance under its own
  identity and in a loop of its own, so one refused registration or one
  withdrawn key leaves the others served. Its state file holds each
  instance's key, record, cursor and outcomes (0600), a key is rotated
  every 30 days, and an instance whose key
  garam withdrew is dropped. It applies each organization's declarations (#2723, built): the namespace
  `org-<organization id>` is made on the first declaration, with no quota.
  A declaration naming another namespace is `conflict`; one the place will
  not carry (a pool, a workspace class of another provider than the one the
  limits file `connector/README.md` describes names) is `refused` with the
  reason, an outcome interface 4 admits from its release 0.6.0. The
  machine of each Bot is made by the manager's Workspace controller, not by the
  connector, with the garam Machine API credential and none shared
  ([ADR-0283](./adr/0283-the-default-cluster-manager-hosts-each-bot-in-one-mvmd-machine-of-its-own-under-a-cap-of-six-with-a-queue-and-a-refusal-that-creates-nothing.md),
  #2759): the manager admits a Bot
  under its cap (6) and memory and queues the rest in creation order, a
  queued Bot reports interface 1's `Available` reason `Queued` with its
  position in the message, which the desktop and the console word
  (release 0.12.0, [ADR-0310](./adr/0310-a-default-cluster-bot-that-waits-for-a-machine-is-past-its-plans-cap-or-fills-its-disk-says-so-with-a-reason-of-its-own-that-the-platform-keeps-and-the-pages-word.md),
  #2743), a freed machine wakes the queue at once, and a Bot
  the machine cannot host is `Refused` with its reason and no machine; the
  egress rules are #2714's. A naru machine is stopped, its data volume taken into a
  snapshot, and it is deleted only once the snapshot is ready and made
  again from it; its disk grows only in place where the provider can,
  and a smaller disk is shown and never applied
  ([ADR-0318](./adr/0318-a-default-cluster-bot-moved-to-a-new-size-keeps-its-data-in-a-snapshot-of-its-machine-and-its-disk-only-grows-in-place.md),
  #2938). The connector claims each organization's namespace it makes for
  the manager's release, and the manager watches the Bots and claims of
  every namespace, so a namespace made after install is hosted with no
  restart
  ([ADR-0313](./adr/0313-the-default-clusters-connector-claims-each-organizations-namespace-for-the-managers-release-and-the-manager-watches-the-bots-and-claims-of-every-namespace.md),
  #2871). The cap counts the machines the manager made; machines other
  callers of the same orchestrator made are not counted yet (#2869). A
  bot, its engine and its tools run in one mvmd machine, and a
  machine's egress reaches the internet and garam alone.
  - A garam-owned Bot's machine is given its own connector credential:
    the manager makes the Bot's empty marker Secret `<bot>-machine`, a
    600 s token of the Bot's ServiceAccount bound to it, renewed after
    480 s, and writes it and the connector's trust bundle into the
    machine off its data volume, where the runtime reaches the
    connector's bot token server (interface 6) through one
    LoadBalancer open to the machines' hosts alone, and a running Bot's
    `Available` is the runtime's own where the provider reads a file
    bounded (garam-bot-operator ADR 0110, #2868). Built for a release
    with watched namespaces and the chart's connector; the
    organization mode gains it once garam's default connector serves
    interface 6 and the manager holds these rights in each
    organization namespace, and the address, its certificate name and
    the hosts' ranges are the cluster's values, unset in the chart.
- **Decided, not built: the default cluster keeps the home IP and the
  hosts clean, and holds an organization's AI key sealed**
  ([ADR-0247](./adr/0247-the-default-cluster-runs-on-plan-settings-keeps-the-home-ip-and-the-hosts-clean-and-holds-an-organizations-ai-key-sealed-for-its-gateway.md),
  #2502, #2595).
  - ADR-0247's plan table is superseded by ADR-0326: no plan sets
    concurrent bots, a month's run time or a machine's size. The
    cluster holds 6 machines at once with no memory overcommit; a bot
    past that waits in a queue the page shows.
  - Each machine's egress is limited by mvmd's host firewall
    (`garamsh/mvmd#1027`): mail ports 25, 465 and 587 dropped, 20 Mbit/s
    and 256 connections by default, one journal line for each finished
    connection, and a stop that garam reads from the Machine API's
    `status` event, phase `stopped` with `status.stopReason`
    `egress-limit` (mvmd MA-64; `machine.stopped` is orch's operator log
    alone), and tells the administrators (#2727).
    `garamsh/aurora#1104` is the backstop on the hosts' NICs.
  - The `egress-limit` stop is read and kept at the cluster: the
    naru Machine provider reports a Machine its host stopped as a
    workspace `stopped` with reason `egress-limit`, warns the cluster's
    operator once, and interface 7's acquire no longer starts it again
    (garam-bot ADR 0090, #2742). The bot then reports interface 1's
    `Available` reason `EgressLimit`, the platform keeps an
    `egress-limit` notice naming the bot once for each such stop, and the
    desktop tells the organization's owners and administrators of each
    stop after the last it told, also one that came while the app was
    closed, and words it on the usage and bot pages in English and
    Korean (#2902). A start on an administrator's word is
    #2936. The cluster cap's
    queue is built (ADR-0283) and reported as `Queued` (ADR-0310). No
    plan caps an organization's concurrent bots (ADR-0326). A bot that
    fills its disk is stopped by the manager,
    which measures each running Machine's data volume with the runtime's
    `garam-bot disk`, and reports `DiskFull`; the platform keeps a
    `disk-full` notice naming it, and the desktop and console word it
    (ADR-0310, #2747). Its start on an administrator's word waits on
    #2936's carrier.
  - The mvmd hosts are Proxmox VMs that run none of our services.
  - ADR-0247 decision 4 has an organization's other secrets sealed by
    garam with the cluster gateway's public key and used by egress
    substitution to an HTTP secret's allowed addresses, or inside the
    bot for a secret that is not HTTP; neither is built.
  - An organization's model routes and their keys are registered on
    its own cluster, and garam never receives a key
    ([ADR-0341](./adr/0341-an-organizations-model-routes-and-keys-are-registered-on-its-cluster-and-garam-knows-each-route-by-name-and-state-and-seals-no-key.md),
    #2715), which supersedes ADR-0307's sealing and ADR-0312's binding.
    The cluster's administrator registers an mvmd `EgressRoute`, its
    hosts, model API and allowed models, and the `Secret` holding its
    key in the egress gateway's namespace, as mvmd's operator guide
    says (mvmd ADR 0175). With `connector.readRoutes` the connector
    reports each route by name, hosts, model API and `Ready` state,
    never where its key is kept (cluster-connection REP-15,
    garam-bot-operator ADR 0120); garam keeps them in the instance's
    latest report, so a route that report does not carry, or of an
    instance whose registration was deleted, is gone, and
    `listModelRoutes` lists the model routes of every instance of the
    organization. A Bot names its routes in `agent.accounts`; garam
    refuses one the latest report of the instance it is placed on does
    not carry as a model route, one whose provider does not serve its
    harness, or a model the route does not allow, and the connector's
    agent-sandbox place writes the names in the Bot's `EgressPolicy`. A
    route whose key is missing or that the cluster refused is shown
    with that reason. Model use is shown to the organization and never
    counted in a limit garam sets (REP-14). On a PC, the desktop reads
    the gateway's usage events and shows each bot's usage of a model
    key on the Secrets screen
    ([ADR-0304](./adr/0304-the-desktop-reads-the-llm-gateways-usage-and-limit-events-from-mvmds-event-log-and-shows-each-bots-model-usage-of-a-model-key-as-information.md)).
- **A connector dials garam a live channel**
  ([ADR-0338](./adr/0338-a-connector-dials-garam-a-live-channel-that-carries-fixed-workspace-calls-garam-authorizes-the-person-and-the-connector-checks-the-workspace.md)),
  interface 4 v1alpha2 (`bot/api/cluster-connection/v1alpha2/README.md`):
  a WebSocket at `/cluster-connection/v1alpha2/clusters/self/channel`
  under the record's token, carrying HTTP/2 on which garam is the
  client. garam sends on it only the version's fixed calls on a bot's
  workspace (wake, pause, terminal, files, ports and a port's preview),
  after authorizing the person, and only on the channel of the record
  the bot's declaration is placed on; the connector serves only a
  workspace it made. It holds one channel per record, the newest
  replacing the one before. Making, changing and deleting a workspace
  stay declarations. The server's end is `Accept` in that package;
  garam-server serves the route. The browser API's routes for the
  calls are their own work.
- **A guest port is previewed at its own subdomain**
  ([ADR-0343](./adr/0343-a-bot-workspaces-guest-port-is-previewed-at-its-own-subdomain-by-a-member-who-may-read-the-bot-under-a-session-of-that-subdomain-alone.md)),
  `https://{port}-{sandbox}.preview.<host>/`, `<host>` the deployment's
  setting, without which there is no preview. A person opens and closes
  a port on the bot's page (`openBotWorkspacePort`,
  `closeBotWorkspacePort`, `iam:bot.configure`) and lists them with
  their addresses (`listBotWorkspacePorts`, `iam:bot.read`); each is the
  node API's call on the live channel. The preview host answers only in
  a session of that subdomain, started by a one-time code
  `openBotWorkspacePortPreview` answers to a person allowed
  `iam:bot.read`, and asks again at least each minute; nothing opens a
  port publicly. Neither garam's cookie nor an `Authorization` header
  reaches the workspace. A preview's WebSocket is v1alpha2's socket
  call (CH-13), and the connector names the Sandbox on every answer
  (CH-14), from which garam builds the address and checks the answer.
- **An organization's app connections are garam-server's**
  ([ADR-0342](./adr/0342-garam-server-keeps-an-organizations-app-connection-tokens-sealed-and-renews-them-in-one-place-and-a-gateway-gets-only-a-short-access-token-for-an-allowed-bot.md)),
  `api/openapi.yaml` tag `connection`. An app the organization signs in
  to by OAuth, from a provider the deployment names, is kept by
  garam-server with its refresh token sealed and renewed there alone; a
  renewal the provider refuses marks it `reconnect_needed`. A bot never
  sees a token: its gateway, sluice on a cluster or the PC's, asks
  garam-server through `sluice.token.v1.TokenBroker/IssueToken` and gets
  a short access token for an allowed bot only, held in memory until it
  lapses. garam decides which bot asks from the caller's credential and
  its placement records, never from the request's `principal`. No
  model or other API key is kept there (ADR-0307 keeps those on the
  cluster), and no refresh token or organization secret reaches a PC.
- **A cluster's connector is its gateway's token broker**
  ([ADR-0344](./adr/0344-a-clusters-connector-is-its-egress-gateways-token-broker-and-asks-garam-for-each-app-connection-token-by-interface-4-not-the-live-channel.md),
  amending ADR-0342 decision 7). It serves sluice's
  `TokenBroker/IssueToken` to the egress gateways it admits by a
  TokenReview, names the Bot from a Sandbox it made, and asks garam once
  per request by interface 4's connection token call,
  `bot/api/cluster-connection/v1alpha1/README.md` CTOK-1 to CTOK-6
  (release 0.15.0), outbound under its record's token, not over the
  live channel. garam answers only for a Bot placed on the record by a
  live declaration whose principal is that Bot's GRN and whom the
  connection allows, and records each issue and refusal with no token.
  The connector writes the bot's GRN as each of its Sandboxes'
  `mvmd.garam.sh/principal`, so mvmd binds broker secrets for garam's
  bots alone. The connector's side is
  `bot/operator/docs/architecture/connector.md`; garam-server's answer
  is its `clusters.md`.
- **A PC's desktop is its gateway's token broker**
  ([ADR-0346](./adr/0346-a-pcs-desktop-is-its-egress-gateways-token-broker-and-asks-garam-for-each-app-connection-token-with-the-registered-bots-own-credential.md)).
  It serves the same `TokenBroker/IssueToken` on a Unix socket of mode
  0600 in the gateway's folder, which no bot's sandbox binds, names the
  registered bot from the Sandbox it wrote for that bot's workspace in
  sluice's table, and asks garam by
  `issueRegisteredBotConnectionToken` with that bot's own credential.
  garam answers only for the active registration the credential stands
  for, whom the connection's allow list names, and records each issue
  and refusal with no token. The desktop's side is
  [desktop-hub.md](./desktop-hub.md) §Organizations.
- **garam has no connector of a PC.** A PC is not a place garam
  places an organization's bots on: an organization's bots run on its
  cluster, and a personal bot on its owner's PC, declared there by the
  desktop
  ([ADR-0331](./adr/0331-a-pc-is-not-a-place-garam-places-an-organizations-bots-on-and-garam-ships-no-host-connector.md),
  which removed the host connector and its packages, #3017). The
  platform's instances of kind `pc` and the routes the desktop created
  them with are listed on #3017 for the platform to remove.

## Rationale

- Why a cluster is its own machine identity and not an operator, and
  why its key never leaves the cluster: ADR-0184. Why aurora's cluster
  takes the same path: the owner's direction recorded in ADR-0185.
- Why the token is spent before the key is read, and the throttle
  answers before the token is: a token presented is its one attempt,
  and a 429 that spent one would cost the connector its registration
  for a limit it could not see (REG-3, REG-8).
- Why the wire is vendored rather than restated in
  `api/machine.yaml`: a second copy of the interface's contract
  would drift from the one its conformance suite tests (ADR-0186).
  Why it is to stop being vendored: garam-bot must not know garam, so
  the interface whose only server is garam is held where that server
  is (ADR-0196, garam-bot ADR 0051).
- Why `lastContactAt` is written at most once a second: ADR-0188.
- Why the record is an app's instance: ADR-0192 §Context.

## Open questions

- Which record kind a mvmd-host place is, beyond the instance
  interface 4 registers today, waits for the interface's place version
  (garam#2084).
- Not yet built, each its own issue: the server conformance suite in
  CI (#2047), which waits for garam-bot-operator#439 to build it; the
  fixture it will run is garam-server's (its `clusters.md`).
- A rotation from a key already retiring answers that key's earlier
  deadline, which can be under ROT-3's 24 hours; the interface's
  answer for that case is garam-bot-operator#451's.
