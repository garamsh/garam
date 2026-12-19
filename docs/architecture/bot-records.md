# Bot records

What garam-server holds for a bot an operator runs, as the units here
meet it: its record, its assignment, its execution and its enrollment.
The other half, what garam declares for an instance to apply and what
the instance reports, is [bots.md](./bots.md). Both name one resource,
the bot
([ADR-0179](./adr/0179-garam-renames-agent-to-bot-and-agent-means-the-harness.md),
[ADR-0203](./adr/0203-the-agent-to-bot-rename-rewrites-stored-grns-and-keeps-old-names-only-where-another-repository-reads-them.md),
[ADR-0330](./adr/0330-the-machine-api-and-the-chart-setting-say-bot-with-no-alias.md));
"agent" means only the harness a bot uses. A bot is an autonomous
identity, provisioned outside garam (ADR-0012).

Two specifications are authoritative for the wire, and this document
states only what a client here relies on of them:

- `api/machine.yaml`, tags `bot`, `execution`, `bot-enrollment` and
  `enrollment`, for what an operator, a lifecycle authority, a host and
  a bot call;
- `api/openapi.yaml`, tag `bot`, for what a person's client reads and
  approves.

How garam-server stores, fences and audits these is garam-server's
`bot-records.md`.

## Current decisions

- **No certificate and no legacy path.** garam issues no bot a
  certificate, and every bot's writes wait for an activation
  ([ADR-0118](./adr/0118-every-legacy-path-goes-now-with-nothing-migrated-and-the-certificate-path-goes-with-them.md)).
  garam keeps no template of its own and no browser `operatorGrn`
  ([ADR-0117](./adr/0117-garam-keeps-no-legacy-path-no-live-deployment-uses.md)),
  and holds no definition of a bot: what a bot runs is its control
  service's or its host's.
- **garam mints a bot's GRN and never changes it**, so which operator
  runs the bot is a relation a reassignment moves rather than part of
  the identity. The GRN names a bot of the organization that owns it,
  since ADR-0014 rests tenancy on its organization segment. An
  assignment stays inside that organization and names an operator
  (ADR-0015). A bot a standalone host's supervisor held before ADR-0337
  was deleted with its assignment
  ([ADR-0345](./adr/0345-the-bots-a-supervisor-held-and-a-supervisors-credential-events-are-deleted-and-the-credential-kinds-name-no-supervisor.md)), and the
  schema refuses any assignee but an operator. A bot is never an
  organization member (ADR-0014).
- **Every assignment raises the epoch, and a state report is accepted
  only at the current one** (ADR-0053): the operator a reassignment
  replaced reports nothing about the bot it lost, and a report from
  another is refused. A bot's token is minted only for the operator
  holding it at the current epoch, and only inside a lineage its
  lifecycle authority opened (ADR-0100). A caller that is not an
  operator is refused, except where a bot reports its own runtime
  state: that is bounded by the identity the request proved rather
  than by an assignment, and carries its activation's token
  ([machine-identity.md](./machine-identity.md) §Generation and
  lineage). A lost credential is replaced by the control service's
  recovery (§Separated execution).
- **What the operator reports about the pod and what the bot reports
  about itself are separate**, each on a machine route of its own,
  neither reaching the other's fact (ADR-0053). A client reads when
  each state began and the bot's newest 100 changes of state, each
  stamped by garam-server's clock; a report that repeats a state moves
  neither
  ([ADR-0243](./adr/0243-an-agent-records-when-each-reported-state-began-and-its-changes-of-state-in-the-database.md),
  [ADR-0244](./adr/0244-an-agents-event-history-is-kept-to-its-newest-hundred-and-stamped-by-the-database-clock.md)).
- **The browser-facing listener reads bots and writes none**, except
  its name and an approval: a bot is created through an operator's
  control service or by a host's enrollment. An organization's bots
  are answered with the assignments holding them; a bot no operator
  holds has no assignment, so the two lists are not one length. The
  queue a message reaches a bot through is the messaging domain's.
- **A bot may carry a name**, the organization's word for it and
  nothing an operator reads
  ([ADR-0119](./adr/0119-a-managed-agent-carries-a-display-name-on-its-own-record-set-at-creation-and-renamed-on-agent-rename.md)):
  - it is optional, trimmed and 1 to 100 characters;
  - the hosted control service may give one on
    `managed-enrollment.v2`'s creation or `agent-enrollment.v1`'s
    managed binding; each keeps the name it was asked for beside the
    request, so a retry asking for another name, or for none where the
    first asked for one, is a conflict, and a replacement binding
    carries no name, since the bot it moves keeps its own;
  - renaming sets or clears it under `iam:bot.rename`, checked on the
    bot's own GRN, and moves nothing else, the bot's `updatedAt`
    included;
  - where a bot has no name, a client shows its identifier in its
    place.

What a bot is built from is the operator's, and garam holds no
value of it. The images a bot's Pod is built from and the size of
the volume it keeps state on are named by flags that Garam Agent
Operator's `cmd/main.go` declares
([`garamsh/garam-agent-operator`](https://github.com/garamsh/garam-agent-operator)),
which is authoritative for what every bot that operator constructs
is built from. Read at
[`2d795f5f562c8d3509a443288c6531c01a92458f`](https://github.com/garamsh/garam-agent-operator/blob/2d795f5f562c8d3509a443288c6531c01a92458f/cmd/main.go),
when the repository was named `gagent-operator`, they were
`--agent-image`, `--agent-copy-image`, `--agent-tools-image` and
`--agent-storage-size`; that list is the reading at that commit and not
the operator's current set.

The boundary is drawn by what each side can check rather than by what
either owns. An image reference is a fact about a registry some cluster
can reach — a mirror, an air-gapped copy, the pull secret that admits
it, the network policy in front of it — and garam observes none of
that: ADR-0012 keeps it from dialing into a cluster, so a digest
entered here would be a claim garam has no way to test and whose
failure, at deploy time, it would never see. The operator does not test
one either; it takes the reference as given and leaves it to the API
server to refuse on the object, which is the first party in the chain
that can. garam is on no part of that chain. Sherlock
([`garamsh/sherlock`](https://github.com/garamsh/sherlock)) stated the
same boundary from the bot's own side, for the tool set it loads, at
`internal/config/config.go:79-82` in
[`eeea6a9cafef6742593a37d3a6baac1dd66cc98b`](https://github.com/garamsh/sherlock/blob/eeea6a9cafef6742593a37d3a6baac1dd66cc98b/internal/config/config.go#L79-L82),
read when the repository was named `gagent`.

Nothing in garam requires a version or a capability of a bot today.
Such a requirement is the one thing on this boundary garam could
properly make, because what its own machine contract needs is a fact
garam holds rather than one about somebody's registry. ADR-0079 accepts
one: each interservice contract works with the adjacent supported
release of its peer in both upgrade orders, and unsupported semantics
are refused by name. None of it is built, so garam still publishes no
release of that contract and no compatibility window (ADR-0049).

## A bot garam declares

**Its GRN, its token exchange and its identifier space are built
(#2049), its mailbox (#2075) and its principal in the policy service
(#2191); its policy from `spec.permissions` is not.** A bot placed
on an instance by a declaration
([bots.md](./bots.md)) is an IAM principal of its own
([ADR-0189](./adr/0189-a-bot-garam-declares-is-an-iam-principal-whose-connector-exchanges-for-its-token-and-one-cedar-policy-decides-what-it-may-do.md)):

- **Its GRN is `grn:<org>/iam/bot/<declaration id>`.** It shares the
  `iam/bot` identifier space with the bot records, so a declaration
  whose identifier names an existing record's id is refused 409, and
  neither a record nor a declaration is admitted under an identifier
  the other already holds (ADR-0203).
- **Its connector obtains its token** by an RFC 8693 exchange at the
  machine listener's token endpoint, with the connector's own token as
  the actor. The token lives at most an hour, is opaque, is held as a
  hash, and is bound by DPoP to the key of the bot's process, which
  signs a proof the connector carries (ADR-0191, #2078). A tombstoned
  declaration stops the next exchange
  ([machine-identity.md](./machine-identity.md) §A declared bot's
  token).
- **One Cedar policy decides what it may do**, from its
  `spec.permissions` (garam-server's `authz.md` §A bot's policy). Until
  that is built, the organization grants it by role link or permit
  (garam-server's `authz.md` §Declared bots).
- **Its messages reach its process by a long poll the process opens
  with its token** (ADR-0194, #2075), from the queue every bot's
  messages are in (garam-server's `messaging.md` §A bot's mailbox).
- **A bot declared at its place** has no garam identity and no garam
  token. Whether it gets one is open, as garam-bot left it.
- **Its place becomes an instance** of an app whose installation the
  organization's owner granted `iam:bot.host`, and placing it is
  `iam:bot.place` on that instance
  ([ADR-0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md)
  decision 10, [apps.md](./apps.md), [bots.md](./bots.md)). Both are
  built.

## Acting on the browser-facing listener

**Unbuilt.** Today a bot reaches the machine listener alone, and
the browser-facing one serves people.
[ADR-0123](./adr/0123-an-agent-calls-the-browser-api-and-the-cli-as-itself-authorized-by-its-own-policies.md)
lets a bot call it, and the garam CLI, as itself:

- **`mintBotAccessToken` mints the token.** The bot's assignee asks
  for one whose audience is the browser API, beside
  the bot's garam and control-service tokens, under the same
  assignment, epoch and lineage rules. The live-token bound per bot
  grows to three audiences' worth.
- **It stays a non-member.** The bot is decided on the policies that
  reach its GRN and its groups, holds no role, and is never an
  organization member (garam-server's `authz.md` §A bot on the
  browser-facing listener). Decided, not built:
  [ADR-0146](./adr/0146-the-platform-decides-through-the-policy-service-which-stores-an-organizations-policies-and-holds-its-role-links.md)
  replaces the attached policies with the system tier and the
  organization's `permit`s and guardrails, which the bot's GRN and
  groups reach.
- **It cannot extend itself through that listener.** It reaches no
  operation that issues an operator key, an invitation or an
  operation authority, or approves an enrollment, so it creates no
  bot and mints no credential there
  ([api-surface.md](./api-surface.md) §A bot on the browser-facing
  listener).
- **How the token reaches the bot** is its assignee's: the Operator
  hands it over as it hands over the bot's other tokens, which is
  the Operator's to build.

## Common managed and direct enrollment

**Built for both placements, over two wires.**
[ADR-0102](./adr/0102-an-operator-proves-its-identity-by-private-key-jwt-and-agents-share-enrollment.md)
sets one admission contract, `agent-enrollment.v1`, in place of
separate managed/standalone identity models. That wire admits managed
placement. Direct placement is admitted by an administrator's
standalone approval that names it, spent under
`standalone-enrollment.v2`
([ADR-0111](./adr/0111-a-directly-attached-runtime-is-activated-by-a-one-agent-host-authority-on-the-generation-it-reports-and-its-store-lock.md),
whose Errata record that the wire is this one), and garam admits no
direct bot now (§No supervisor). §Separated execution describes the
older cohorts, which stay served.

- **What is built.** The hosted control service prepares an approval
  under a member's `iam:bot.create` reference, then admits the bot
  it binds; `api/machine.yaml` §prepareBotEnrollment and
  §admitBotEnrollment are authoritative for the wire and the
  refusal reasons. Credential delivery is `mintBotAccessToken` and
  activation `activateBot`, unchanged. garam admits managed placement
  alone, and refuses direct
  placement with the reason `direct_placement_gated`, permanently:
  garam keeps no one-bot supervisor a direct bot's authority would be ([ADR-0337](./adr/0337-garam-keeps-no-standalone-hosts-supervisor-and-its-approvals-and-routes-go-with-no-alias.md)).
- **A managed replacement rests on `iam:bot.replace`.** An owner's or
  administrator's reference names the bot, the assignment it is on
  and the controller it moves to, and the hosted service's grant
  covers both controllers
  ([ADR-0107](./adr/0107-a-managed-replacement-is-authorized-by-an-agent-replace-reference-naming-the-agent-its-assignment-and-the-controller-it-moves-to.md)).
  The approval records the expected assignment and, spent, the epoch
  and lineage the move wrote; the bot keeps the managed creation
  that made it, if any. The reference stays current at the
  assignment the replacement writes, so a retry is answered and a
  bot replaced before it ever ran starts on it.
- **One admission.** `agent-enrollment.v1`, `managed-enrollment.v2`
  creation and a managed replacement each admit the same way: a new
  bot fenced from birth with its first assignment, or a move from
  exactly the expected assignment into a new lineage. One reference
  creates one bot under either managed contract, and its first
  activation carries that reference as a `managed-enrollment`
  creation's does.

- Provisioning and enrollment are separate. A managed runtime is
  provisioned by the Operator; a direct runtime may already be running
  independently. Connecting it requires neither an Operator record
  nor a Kubernetes workload.
- Both use the same approval, identity admission, token delivery and
  activation stages defined in ADR-0102 §Common agent enrollment. The
  differences are the approval's authority and placement: the hosted
  service's delegation/controller proof/member reference; direct
  placement, whose authority was a one-bot supervisor, is refused.
- New admission mints one stable GRN, starts fenced with an assignment
  epoch and lineage and activates no writer. Replacement preserves
  that GRN and compares the expected assignment before raising the
  epoch and replacing the lineage. Retry returns the same public
  binding; changed intent conflicts, superseded placement refuses.
- The assignee delivers/refreshes short-lived bot API access; the
  lifecycle authority establishes writer ownership and activates the
  reported generation. A directly connected runtime's authority must
  establish that ownership too; unverifiable ownership stops protected
  Garam work without asserting a second writer is safe. Existing
  execution locks and recovery permissions remain.
- The runtime owns memory, replay state, identity/generation reports
  and trusted message issuers. Its connector owns narrow Garam API
  access and delivery; no Operator PEM or Garam message-signing key
  enters the runtime or workspace. Admission grants no Sherlock
  command/channel permission.

**No direct host is admitted.** A direct approval was spent under
`standalone-enrollment.v2`, which registered a supervisor for the one
bot; that enrollment went with ADR-0335 and the supervisors with
[ADR-0337](./adr/0337-garam-keeps-no-standalone-hosts-supervisor-and-its-approvals-and-routes-go-with-no-alias.md), so direct placement has no path in.

## Tokens in place of certificates

**Built for a bot's operator, the control service's contracts and the
adapter.**
[ADR-0100](./adr/0100-every-machine-caller-authenticates-with-a-garam-issued-credential-and-short-lived-tokens-over-server-tls.md)
replaces a bot's certificate with a short-lived token, and the
token is the one credential a bot presents: garam issues no bot a
certificate
([ADR-0118](./adr/0118-every-legacy-path-goes-now-with-nothing-migrated-and-the-certificate-path-goes-with-them.md)).
The adapter reads its tokens from files
([adapter.md](./adapter.md) §Token mode).

- **The assignee mints, at the current epoch.** `mintBotAccessToken`
  answers an operator, for a bot assigned to it now and no other, which
  is ADR-0015's rule. The token names that assignee and epoch and the
  lineage the bot's execution holds; it is admitted only for a bot whose
  lifecycle authority opened a lineage, inside it.
- **Every request reads it against both as they stand**, so a
  reassignment or a recovery refuses it from the next request, on a
  connection already open too, and the execution fence admits a
  protected write on the token only in the same terms. A
  fenced bot's calls carry their activation's token in a
  `Garam-Execution` header of its own, since the bot access token takes
  `Authorization`.
- **It lives an hour by default**, configurable from twenty minutes to
  a day, and its start is backdated by a minute, so it is current at
  once on every replica. A mint
  voids nothing; a bot keeps its newest five tokens per audience and
  its newest ten in all, and an audience is an operator the
  organization registered, so naming more audiences widens nothing. A
  bot holding a token is minted the next by its assignee.
- **A token shown to a hosted operator is forwarded, not presented.**
  The assignee may mint one naming the control service as its
  audience; garam accepts it on no route, and the control service
  forwards it on activation and execution introspection under
  `execution-fence.v2`. garam requires it to name the bot and the
  caller as its audience, and hands it to the execution fence: a token
  of an earlier epoch or lineage, or an expired one, is answered
  fenced while garam keeps it, and not proven once a later mint has
  dropped it; either way it may not act. Deleting the hosted operator
  takes the tokens shown to it.

## Separated execution

**Built here is garam's half of four parts: managed creation (below),
the controller proof
([operators.md](./operators.md) §Controller proof), the generation fence
([machine-identity.md](./machine-identity.md) §Generation and lineage),
and garam's holding no bot definition (below), which is garam's
alone and built.** The
adapter this repository ships reaches the fence through the lifecycle
authority, never directly: it asks that authority to activate the
generation beside it and carries the token it is answered with
([adapter.md](./adapter.md) §Activation and runtime status); it
introspects nothing. The Operator control service's use of managed
creation is garamsh/garam-agent-operator#211 and #218's, per #1167.
Acceptance with the Operator control service and the adapter is
unverified and tracked in #1157. The rest is the accepted
target of ADR-0077 and ADR-0078. Product implementation is tracked
in #1157.

- **Desired runtime values and templates leave garam.** The Operator
  control service is their one writable managed source and the cluster
  controller pulls from it; a standalone host keeps its own. The GRN
  and the assignment stay here (ADR-0077).
- **garam holds no bot definition** ([ADR-0118](./adr/0118-every-legacy-path-goes-now-with-nothing-migrated-and-the-certificate-path-goes-with-them.md)).
  No legacy-mode bot remains: they were deleted with the definitions,
  while their messages stay.
- **garam keeps no template of its own** ([ADR-0117](./adr/0117-garam-keeps-no-legacy-path-no-live-deployment-uses.md)). The templates
  ADR-0088 retired read-only and did not import are gone; a new bot
  starts from a template the control service published.
- **A managed bot is created by request, not by claim.** The control
  service presents a member's `iam:bot.create` reference and the
  request identifier it binds; garam rechecks the reference from current
  state before it creates or answers an earlier creation, and reads no
  lifecycle authority to create. The identity, its first assignment to
  the bound controller, its execution and the creation record are
  written together, so a failure leaves no bot, and the same
  reference answers the same GRN and epoch while the bot stays
  where its creation put it. The control service presents its token
  under `managed-enrollment.v2`; creation opens the bot's lineage,
  and its controller then mints the bot's access tokens in it (§Tokens in
  place of certificates).
- **A managed bot is fenced from birth.** Its execution starts
  fenced, with no activation, in the lineage its creation opened, so
  none of its writes is admitted until a lifecycle authority activates
  a generation, and the one credential predicate (ADR-0080) admits only
  a token minted in that lineage at the current assignment. Recovery
  replaces a
  lost credential.
- **A generation is what an assignment does not fence.** Beside the GRN
  and the epoch, every bot has one execution recording its active
  generation and its credential lineage. A lifecycle
  authority activates a generation after proving it owns the writer;
  the execution credential cannot activate one, and a report activates
  nothing. The machine listener checks the generation per request
  ([machine-identity.md](./machine-identity.md) §Generation and
  lineage), and a replacement is ordered against writes already
  admitted (ADR-0078, ADR-0080). A restart is a
  new activation, not a new credential; a revision still pending
  carries a durable `iam:bot.configure` reference, rechecked fresh,
  and one the runtime already applied needs none. A managed bot's
  first activation carries its own creation's reference or such a
  configure reference, and an activation carrying no reference is
  refused until one has succeeded; the creation reference starts that
  first generation and no later one.
- **The browser API answers the generation last activated.**
  `getBot` and `listBots` answer `generation`: the most recent
  activation's, whether
  it still admits the bot's writes or has since ended. It is absent
  for a bot never activated. It says what garam last activated, not
  what is running: whether that generation is current is the machine
  listener's introspection to answer.
- **Applied configuration is the runtime's report**, at its GRN, epoch,
  generation and desired revision, kept apart from what the Operator
  rendered or provisioned. The Operator control service holds it; garam
  only answers whether that epoch and generation are current, and a
  report activates nothing. A missing or stale report is unknown, never
  success (ADR-0078).
- **Execution authority is a scoped, expiring delegation plus a
  high-trust permission**, both checked fresh before a pending revision
  activates (ADR-0078).
- **A lost credential is recovered for the same GRN**, replacing its
  lineage and fencing the old one, rather than by recreating the bot
  (ADR-0078). It is built: the control service presents an
  administrator's `iam:bot.recover` handoff for the exact request
  body, in a `Garam-Operation` header under `execution-fence.v2`. It
  answers what may have been taken rather than what was lost: it signs
  nothing, ends the lineage and opens the next, so every token minted
  before it is refused from the next request, on a connection already
  open too, and the assignee mints in the new one. It answers the GRN
  and the new lineage, records the request against its body's digest,
  and a retry answers that lineage again.

## No supervisor

garam keeps no standalone host's supervisor
([ADR-0337](./adr/0337-garam-keeps-no-standalone-hosts-supervisor-and-its-approvals-and-routes-go-with-no-alias.md)).
The approvals, registrations, credentials and `garam_st_` tokens, and
the routes that listed, withdrew and revoked them, are removed. The
bots a supervisor held and the credential events recorded for one were
deleted by a garam-server migration, and `listCredentialEvents` names
no supervisor's credential
([ADR-0345](./adr/0345-the-bots-a-supervisor-held-and-a-supervisors-credential-events-are-deleted-and-the-credential-kinds-name-no-supervisor.md)).
