# API Surface

What garam-server serves to a caller outside it, as the units here
meet it: which listeners exist, what admits a caller to each, and what
the file describing each one is authoritative for. How garam-server
builds, generates and tests its listeners is garam-server's
`api-surface.md`.

## Contents
- What it is
- The surfaces
- Authentication and enrollment profiles
- What admits a caller
- What decides the rest
- The registry
- A bot on the browser-facing listener
- The issuer's endpoints
- What a specification is authoritative for
- What nothing checks
- Stability and deprecation
- Where a change to a surface lands
- A trace across the machine API
- Not decided
- Decisions this rests on

## What it is

garam answers on more than one listener, and which one a caller reaches
decides what authenticates it, what authorizes it, and which file says
what it may ask for. The split follows what a caller reaches and
authenticates as rather than what a process contains
([ADR-0019](./adr/0019-machine-openapi-spec.md)). That split is what
this document holds.

It describes no operation. `api/openapi.yaml`, `api/machine.yaml` and
`bot/api/cluster-connection/v1alpha1/openapi.yaml` are the source of
truth for those
([ADR-0004](./adr/0004-openapi-first-api.md), ADR-0019,
[ADR-0186](./adr/0186-the-cluster-connection-routes-are-served-from-the-interfaces-own-specification-vendored-at-a-pinned-commit.md),
[ADR-0196](./adr/0196-garams-connectors-are-the-module-connector-tagged-and-released-on-their-own-and-interface-4-is-garams-lib-cluster-connection.md)),
garam-server's chart is authoritative for the address each process
listens on and for what may stand in front of it
([ADR-0042](./adr/0042-a-chart-is-the-description-of-a-garam-deployment.md)),
and a fact one of them already answers is named here rather than
repeated. A second copy is a second thing to keep true.

## The surfaces

| Surface | Served by | Described by | A caller reaches it as |
|---|---|---|---|
| Browser-facing HTTP | `garam serve api` | `api/openapi.yaml` | a signed-in person, through the web app's same-origin `/api/*` rewrite (ADR-0009) |
| Machine | `garam serve machine` | `api/machine.yaml` | an operator or a bot presenting a token garam issued (ADR-0100, ADR-0118, ADR-0337) |
| Cluster connection | `garam serve machine`, on the machine listener, under `/cluster-connection/v1alpha1/` | `bot/api/cluster-connection/v1alpha1/openapi.yaml`, interface 4, read in place (ADR-0186, ADR-0196) | a connected cluster's connector, an instance of `garam-bot-connector`: registering with no token, then presenting an instance's token (ADR-0184, ADR-0192) |
| Probes | every serve command, and the web app | no specification | anything that can open the port (ADR-0021, ADR-0023) |
| Metrics | `garam serve api`, on the listener it already runs, and `garam serve machine`, on its probe port | no specification | anything that can open the port (§Not decided) |

`receiveWebhook`, `POST /v1/webhooks/{webhook}` on the browser-facing
listener, takes a request from outside with no session, only where its
body is signed with the webhook's secret, and answers every other one
alike. The person's own routes make, list and delete the webhooks and
hand a PC what waits
([ADR-0428](./adr/0428-an-automation-may-be-started-by-a-signed-request-from-outside-that-garam-holds-sealed-for-the-pc-and-a-confined-bot-reads-as-material.md)).
They are specified, and garam-server does not serve them yet.

**Decided, not built:** an organization's skills. `api/openapi.yaml`
describes the routes under the tag `skill`, for a person, for the owner
of a seat's bot and for a bot about itself, and garam-server serves
none of them yet
([ADR-0429](./adr/0429-an-organizations-skill-is-a-cowork-page-whose-text-reaches-its-bots-only-as-an-administrator-applied-it-and-a-seats-bot-only-as-its-owner-accepted-it.md)).
Among them are a person's alone that list garam's public skills, apply
one to an organization and give a member the applied text for a personal
bot
([ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)).

**Decided, not built:** the runs of an organization's bot, which is
started by the work given to it. `api/openapi.yaml` describes the
routes, under the tag `bot`: a run a PC begins, renews and ends for a
registered bot, the runs a person reads, stops and starts again, who may
give a bot work, its automations and its waits. `api/machine.yaml` says
how a cluster's place takes a turn of given work by `pollBotChat`, and
that a bot's delegated token names its run. garam-server serves none of
it yet
([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)).

**Decided, not built:** the cards a bot asks a person with in a chat.
`api/openapi.yaml` describes the routes, under the tag `chat`, for a
cluster bot to ask by and for the person asked to read and answer by,
and garam-server serves none of them yet
([ADR-0432](./adr/0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)).

**Decided, not built:** the download of a company's data and the access
of garam's staff. `api/openapi.yaml` describes an owner's routes to
prepare, list, download, cancel and delete a download, and to allow,
change, list and end what garam's staff read, and garam-server serves
none of them yet
([ADR-0484](./adr/0484-an-owner-downloads-what-the-company-made-together-after-signing-in-again-and-garams-staff-read-only-what-a-company-allowed-for-a-few-days.md)).
Preparing, downloading, allowing and changing take a browser's session
alone, and none of them takes a bot's token. The Inbox row of kind
`company` that tells owners and administrators is in the file too. The
routes garam's staff read by are garam-server's and stand in no file
here.

Decided, not built: the contract has the operations of a bot's email,
those of an organization's email domains, of a bot's settings, addresses,
threads and sends, and of what waits for a press, and garam-server serves
none of them yet
([ADR-0482](./adr/0482-a-bot-may-have-an-address-on-its-organizations-own-email-domain-what-comes-to-it-is-outside-words-and-what-it-sends-goes-at-once-or-by-a-persons-press.md)).
No bot's token takes an operation that changes a domain or a setting, or
that answers a send, and a send takes a bot's credential alone. An
automation on new email is one of a bot's automations, made and changed by
the responsible person's session alone; its picked pages have operations
of their own that no bot's token takes; and what a run of the kind
`email` may call is a closed list on the bot's token.

The contract has the operations of an organization's connections as a
bot's tools, of the value of each, of who a bot's asks go to, and of a
call that waits and its press, and garam-server serves them
([ADR-0483](./adr/0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)).
A call takes a bot's token alone, and no bot's token takes an operation
that sets a value or presses an ask. The desktop lists and calls them
as a bot of its own (desktop-hub.md), and a cluster's bot as itself
(bots.md).

The contract has the operations of garam's own Slack app
([ADR-0485](./adr/0485-garams-own-slack-app-lets-a-linked-member-call-a-bot-from-a-channel-as-given-work-everybody-elses-words-stay-outside-words-and-what-was-read-goes-within-three-days.md)).
Those of a member's own link are served, and the desktop reads and ends
it. Decided, not built: those of the channels a bot is called in, which
garam-server does not serve yet.
None takes a bot's token, and a link is started and completed by one
browser's session alone. A run and an Inbox row have the kind `slack`,
whose words are answered to who called and to the bot in that run. What
Slack itself sends garam is garam-server's and stands in no file here.

The first two are separate processes
([ADR-0017](./adr/0017-machine-process.md)), and neither may call the
other. A watch spans them both — opened on the browser-facing listener,
fed on the machine one — and garam-server carries it across rather
than one listener calling the other
([ADR-0027](./adr/0027-a-watch-crosses-processes-through-postgres.md)).

No garam process dials a caller. A bot is reached through a queue it
polls, never by garam opening a connection to it
([ADR-0012](./adr/0012-agent-operator-model.md),
[ADR-0013](./adr/0013-agent-messaging.md)), which is why every rule
below is about what garam admits rather than about what it reaches.

## Authentication and enrollment profiles

**Built in part.** [ADR-0102](./adr/0102-an-operator-proves-its-identity-by-private-key-jwt-and-agents-share-enrollment.md)
adds a standard client-assertion exchange and a common bot admission
contract. The exchange, the OAuth `Bearer` alias, key issuance and
`agent-enrollment.v1`'s managed placement are served. Direct placement
is admitted by a standalone approval that names it, not by
`agent-enrollment.v1` (ADR-0111).

- `machine-token.v2` is `exchangeClientAssertion`, `POST /oauth/token`
  on the machine listener: RFC 7523's client assertion parameters, the
  client credentials grant and RFC 6749's token and error responses.
  `api/machine.yaml` §exchangeClientAssertion is authoritative
  for its wire. `machine-token.v1`'s exchange and mint are unchanged.
- The `Bearer` alias resolves the same opaque access tokens as
  `Garam-Token`, with the same per-request reads and the same refusal
  of a second `Authorization` header (`machine-identity.md`
  §Asymmetric Operator exchange). It changes no execution or operation
  header.
- `issueOperatorKey`, `listOperatorKeys` and `revokeOperatorKey` on
  the browser-facing listener answer a private PEM once and public
  metadata thereafter; no secret is read back
  ([operators.md](./operators.md) §Issued PEM identity).
- `agent-enrollment.v1` is `prepareBotEnrollment` and
  `admitBotEnrollment`, served to a token alone, whose managed and
  direct cases differ by placement; it allocates no workload and
  activates nothing, and only managed placement admits. Its refusals
  name a `reason`. Direct placement's is `direct_placement_gated`, and
  it is permanent, since `approveBotEnrollment` with
  `placement: direct` is what admits a direct bot. Managed and
  standalone enrollment keep their approval bindings, retry behavior
  and refusal semantics.

[bot-records.md](./bot-records.md) §Common managed and direct enrollment owns
admission; [operators.md](./operators.md) §Issued PEM identity owns
registration/key custody. Message issuer publication stays ADR-0101's.

## What admits a caller

**Browser-facing.** The `garam_session` cookie, which is a server-side
row keyed by the token's hash
([ADR-0005](./adr/0005-server-side-sessions.md)). Signing in mints it,
either through a redirect provider — Google, and Apple, whose answer
arrives by a form post that `POST /v1/auth/callback/{provider}` turns
into the `GET` callback
([ADR-0044](./adr/0044-the-development-only-sign-in-provider-is-removed.md),
[ADR-0235](./adr/0235-apple-is-a-provider-whose-form-post-callback-continues-as-the-get-callback-and-whose-subjects-are-its-own.md))
— or against a password garam verifies itself, which is an endpoint
rather than a provider
([ADR-0041](./adr/0041-a-password-is-garams-own-credential-verified-by-argon2id.md)).
Starting a login, by `GET` or by the `POST` that names where it lands,
its callback, the provider list, reading an invitation, registering
an account, signing in with a password, and the device
grant's code and token requests carry no credential, as do the probes
and metrics this process serves from the same router. Which operations
those are is read from `api/openapi.yaml` rather than
remembered: an operation carrying `security: []` opts out of the session
requirement, cookie or bearer, the file applies to every other one. The
login write rate is bounded at the store
([ADR-0030](./adr/0030-the-login-write-rate-is-bounded-at-the-store.md)).
Anyone may register a password account, and joining an organization
stays by invitation: a registration presenting one also creates the
membership it names and answers it beside the user, and one presenting
none joins nothing and takes a slot in the bound password sign-ins
share, so it answers 429 under load (garam-server's ADR-0353, which
supersedes [ADR-0041](./adr/0041-a-password-is-garams-own-credential-verified-by-argon2id.md)'s
invitation-only registration).

What this paragraph says is specified and not built: garam-server
serves each part from the release that pins it.
`POST /v1/auth/email/code` and `POST /v1/auth/email/verify` are to carry
no credential either, to make an email account or replace its password
by a mailed code, the first answering alike whether or not the address
has an account; both are to take JSON alone, refuse another site's
`Origin` and have bounds of their own; the password sign-in is to take
an address where it takes a username
([ADR-0421](./adr/0421-a-mailed-code-proves-an-address-and-then-sets-a-password-which-makes-and-recovers-an-email-account-and-an-accounts-identifier-is-drawn-and-never-derived.md)).
The sign-up page that calls them is to ask the address, password and name
together, with a box for the age and one for the terms
([ADR-0463](./adr/0463-sign-up-asks-the-address-password-and-name-together-with-a-box-for-the-age-and-one-for-the-terms.md)).
`/v1/me/deletion` is to take a browser session, or the phone app's own,
signed in within ten minutes to ask for the account's deletion
(garam-server ADR-0461), to refuse who is the one active owner of an
organization, and to be the one route beside signing out that a session
of an account so asked for reaches
([ADR-0420](./adr/0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)).
`/v1/me/sign-ins` is to list an account's ways to sign in and to add one
and take one off, for a session signed in within ten minutes. A
provider's sign-in that makes no account at once is to be held for its
browser, and `/v1/auth/held` reads it and makes the account with no
credential but the cookie that names it. `/v1/auth/apple/notifications`
is to take Apple's notices of a person's Apple Account with no
credential but Apple's signature on them
([ADR-0462](./adr/0462-a-person-adds-and-takes-off-ways-to-sign-in-by-proving-both-sides-and-an-address-in-common-only-tells-them-of-the-account-they-have.md)).
An account is to be made only for a person who confirmed they are of the
age it takes: a password registration, a code with a name and a
provider's first sign-in each carry `ageConfirmed`, and the server
refuses to make one without it, whatever a page asked. It is not kept.

The same session is accepted as `Authorization: Bearer <token>` wherever
the cookie is, which is how the CLI presents its own, and a request
carrying an `Authorization` header is read by that header alone. The CLI
obtains its session by the device grant: requesting a device code and
polling the token endpoint carry no credential, and approving a code is
done on a session. Issuing is bounded at the store as a login state is,
and a poll earlier than its code's interval answers `slow_down`
([ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md);
garam-server's `sign-in.md` §The CLI's session). A callback that finds
no live record of the login it claims to complete is refused as
unauthenticated
([ADR-0028](./adr/0028-oauth-state-is-a-server-side-record.md)). Reading
an invitation (`GET /v1/invitations/{token}`) admits on the token alone,
because possession of it is the whole claim
([ADR-0006](./adr/0006-invitation-tokens.md)). It answers the
organization's identifier and name, the role and whether the invitation
is pending, accepted or expired, which is what accepting it would
reveal, and nothing about who invited or who belongs. An unknown token,
one revoked
([ADR-0136](./adr/0136-a-pending-invitation-is-listed-by-an-id-that-admits-no-one-and-revoking-deletes-it.md)),
and one whose organization is gone, answer the not-found body the accept
operation answers. The request line, and the `url.path` of the request's
trace span, name the route pattern rather than the path, so the token
reaches neither the log nor an exported span.

**Machine.** A token, presented as `Authorization: Garam-Token
<token>` or `Bearer <token>`, and nothing else: the listener asks for
no client certificate
([ADR-0100](./adr/0100-every-machine-caller-authenticates-with-a-garam-issued-credential-and-short-lived-tokens-over-server-tls.md),
[ADR-0102](./adr/0102-an-operator-proves-its-identity-by-private-key-jwt-and-agents-share-enrollment.md),
[ADR-0118](./adr/0118-every-legacy-path-goes-now-with-nothing-migrated-and-the-certificate-path-goes-with-them.md)).
An operator exchanges a client assertion its key signed for a one-hour
token at `exchangeClientAssertion`. A bot's token is minted by its
operator at `mintBotAccessToken` and read
against the bot's current assignment and lineage; no other machine
caller obtains a token (ADR-0337). The token is read on
every request, beside the registration, key or assignment it rests on,
so a deleted operator, a withdrawn key, a reassignment or a recovery is
refused from the next request on a connection already open
([machine-identity.md](./machine-identity.md) §Tokens). One route is
outside that: a bot's process presents its token as `Authorization:
DPoP` with a proof of its key at `pollBotMailbox`,
`ackBotMailbox`, `pollBotChat`, `replyBotChat`, `listBotChatForgets`,
`ackBotChatForget` and `reportBotPresence` alone, which read the token
themselves
([ADR-0194](./adr/0194-a-bots-process-long-polls-the-messages-addressed-to-its-grn-with-its-own-token-and-acknowledges-each-by-its-next-polls-cursor.md),
[ADR-0205](./adr/0205-a-bot-acknowledges-its-last-message-by-a-call-of-its-own-that-claims-nothing.md),
garam-server ADR-0360,
[ADR-0413](./adr/0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md),
[machine-identity.md](./machine-identity.md) §A declared bot's token),
and no other route accepts it. The read is
bounded by a ten-second deadline, past which the request is answered
unavailable rather than held. A request
presenting a token in more than one `Authorization` header is refused,
and a token minted for another audience reaches none of garam's
operations. No session and no user row exist on this listener. What an
admitted caller may do is decided after that (§What decides the rest);
the lifecycle routes and the controller proof read the caller's token
dates and record again for their decision. An operator reaches the
listener on the same terms a bot does
([ADR-0015](./adr/0015-operator-identity.md)).

A chat turn of `pollBotChat` may ask with `suggest` for what the
person might say next, and `replyBotChat` then takes it as
`suggestion`, which garam stores nowhere and shows to that person alone
([ADR-0424](./adr/0424-a-chats-next-message-suggestion-is-the-engines-own-shown-to-the-person-of-the-conversation-and-stored-nowhere.md)).
It also takes what the turn's task failed for as `failure`, which garam
keeps with the message and a screen says in the reader's language
([ADR-0491](./adr/0491-an-organizations-bot-names-what-its-task-failed-for-with-its-answer-and-a-screen-says-it-in-the-readers-language.md)).

Beside the token, a fenced bot's execution token travels in a
`Garam-Execution` header of its own, and an operation authority or
reference in a `Garam-Operation` header, since the token takes
`Authorization`. Every versioned contract on this listener is served
under one value, and a request naming none or another is refused naming
that value.

**The listener asks for no client certificate**, so a handshake
completes for every caller, and what authenticates a request is the
token it presents. A request presenting none carries no identity, and a
token that proves nothing leaves its request with none and the reason
beside it; every operation but ten refuses a request that carries none.
Which operations opt out is read from `api/machine.yaml` rather than
remembered. `pollBotMailbox`, `ackBotMailbox`, `pollBotChat`,
`replyBotChat`, `listBotChatForgets`, `ackBotChatForget`,
`reportBotPresence`, `reportBotChatWork` and `watchBotChatTurn` take a
bot's token bound to its process's key, under `botDPoP`
([ADR-0191](./adr/0191-every-token-garam-issues-to-a-bots-process-is-bound-to-that-processs-key-by-dpop.md)).
`getMessageSigningKeys` carries `security: []` and is authenticated by
nothing, because what it answers is
public: the keys a verifier anywhere checks garam's signature on a
message with
([ADR-0101](./adr/0101-garam-signs-every-message-it-delivers-and-the-agent-verifies-it-alone.md)),
read at the issuer followed by `/message-signing-keys`.
`exchangeClientAssertion` carries it as well, and is authenticated by
the client assertion in its body, refusing an `Authorization` header
beside it
([ADR-0102](./adr/0102-an-operator-proves-its-identity-by-private-key-jwt-and-agents-share-enrollment.md)).

Why a token did not authenticate is written to the listener's own log
and nowhere else: what crosses the wire says only that the token was
not accepted, and nothing about which organizations exist. A token
that resolves nothing is recorded as ordinary traffic; a read that
could not be made is recorded as an anomaly.

**Every operation refuses a caller carrying no identity** but
`GET /message-signing-keys` and `POST /oauth/token`, answering `401`
naming the missing identity. An operation added to `api/machine.yaml`
without that guard is a defect of garam-server's, whose test of it
is its `api-surface.md`'s.

**`registerOperator` writes the record and issues nothing.** An
operator enters by a key that `issueOperatorKey` issues on the
registration
([ADR-0117](./adr/0117-garam-keeps-no-legacy-path-no-live-deployment-uses.md)).

**`getOperator` and `updateOperator` read one operator and change
its name and description**, on `iam:operator.read` and
`iam:operator.update`
([ADR-0074](./adr/0074-an-operator-carries-a-name-and-description-and-the-console-gives-it-a-page-of-its-own.md)).
The identifier is the path's and not a field, so the update moves no key
or token.

**`getBot` and `listBots` answer the generation garam last
activated for each bot**, on `iam:bot.read`, beside the assignment
that holds it; [bot-records.md](./bot-records.md) §Separated execution states what
the field does and does not say.

**No operation serves a bot definition or names a bot**: garam
holds neither ([ADR-0118](./adr/0118-every-legacy-path-goes-now-with-nothing-migrated-and-the-certificate-path-goes-with-them.md)).
**No operation serves a template of garam's own**: they are gone
([ADR-0117](./adr/0117-garam-keeps-no-legacy-path-no-live-deployment-uses.md)).
`iam:bot-template.read` authorizes reading the templates the
control service publishes, on the organization.

**`deleteOperator` is on the same listener and is the one operation
here that stops a machine identity.** It removes the organization's
record, which the machine listener reads on every request, so the
operator's token is refused from its next request
([ADR-0070](./adr/0070-an-organization-deletes-an-operator-and-the-record-it-withdraws-is-what-that-operator-authenticated-on.md)).
It is authorized on `iam:operator.delete` rather than on the action the
other two take, because registering grants nothing and this withdraws
what an operator runs on. It answers 204. No operation on
`api/machine.yaml` deletes an operator: an operator does not
delete itself.

**Delegation and operation authority are versioned routes on both
listeners** (ADR-0078). The browser-facing listener grants, reads and
withdraws a hosted operator's delegation, sets and clears its control
endpoint, and mints a member's request-bound authority — for a read
or a template publication, bound to the exact request target as well
as the body (#1170), including `iam:operator.read` for what the Operator
reports about the organization's operators (#1374); the machine
listener answers that authority
and its durable reference to the operator it names and no other, and
proves a controller's current authority to that operator before each
lifecycle decision. The browser-facing routes require and answer
`Garam-Contract-Version: operation-authority.v1` and the machine
listener's `operation-authority.v2`, and a request naming none or
another is refused naming the one its listener serves (ADR-0079,
ADR-0100, ADR-0118). The specifications are
authoritative for their forms, and
[operators.md](./operators.md) §Delegated operation authority for what
they decide.

**A bot's execution is a versioned contract of its own on the
machine listener** (ADR-0078). Activation, deactivation, introspection
and recovery each require and answer `Garam-Contract-Version:
execution-fence.v2`, and a request naming none or another is refused
naming it, not the operation authority's. A recovery replaces the
bot's credential lineage, so every token minted in the one before is
refused from the next request. A bot's own protected calls carry its
activation's token, under the `executionHeader` scheme each declares.
`api/machine.yaml` is authoritative for both, and
[machine-identity.md](./machine-identity.md) §Generation and lineage
for what they decide. No route adds a 5xx of its own (ADR-0050): an
answer that cannot be decided from current state is the listener's
503.

**`checkBotPermissions`** answers, on `iam:bot.read` on the organization,
what the organization's policy decides for a bot of it taking up to fifty
actions on its PC (`tool-call`, `site-reach`, `secret-use`, each on a
named target): the bot is the principal, each pair is a probe, and the
answer is `allow` or `deny` and never why
([ADR-0248](./adr/0248-the-policy-service-decides-what-a-bot-does-on-its-pc-with-the-bot-as-principal-and-the-thing-it-does-it-on-as-context.md)).

**Managed enrollment is a third versioned contract on the machine
listener** (ADR-0077, ADR-0078). Creating a managed bot requires and
answers `Garam-Contract-Version: managed-enrollment.v2`, and a request
naming none or another is refused naming it. It carries no private
key, and no other route creates a bot. `api/machine.yaml` is
authoritative for the wire, and
[bot-records.md](./bot-records.md) §Separated execution for what they decide.

**Durable submission is a fourth versioned contract on the machine
listener**
([ADR-0083](./adr/0083-a-durable-reply-is-admitted-under-a-fixed-budget-from-its-creation-and-its-key-is-answered-after-it.md)).
`POST /outbox-messages` requires and answers `Garam-Contract-Version:
durable-delivery.v2` and is the message write `POST /messages` makes,
which is unchanged, with the entry's `createdAt` added: a new message
is stored only inside seven days of it on the database's clock, and a
key that already stores one is answered at any time. An adapter
branches on these answers, each carrying the header:

| Status | Kind | When |
|---|---|---|
| 201 | — | the message the key stores, stored now or earlier, or the cross-organization refusal |
| 400 | `invalid_argument` | no or another contract version, naming `durable-delivery.v2`; a malformed body, including a missing `createdAt` or one that is not RFC 3339 |
| 400 | `out_of_range` | `createdAt` later than the decision instant; the entry is kept and a later attempt may be admitted |
| 410 | `deadline_exceeded` | the key stores nothing and the budget has run out; no later attempt changes it |
| 409 | `already_exists` | the key stores a different message |
| 401, 403, 409 `failed_precondition` | as `POST /messages` | the execution fence's refusals (ADR-0080) |
| 404 | — | a garam without the route |

`api/machine.yaml` is authoritative for the wire, and
garam-server's `messaging.md` for what the budget decides.

**Policy engine.** Removed. The platform no longer serves a decision
surface; the policy service is a service of its own with its own
contract ([ADR-0177](./adr/0177-the-earlier-policy-engine-its-serve-command-its-protobuf-module-and-its-tables-are-removed.md)).

**Probes and metrics.** Nothing, by decision: a probe holds no
credential, so the answer is served where none is needed
([ADR-0021](./adr/0021-liveness-and-readiness.md)). A readiness failure
names the dependency and nothing more, because an error's own text
would otherwise reach a caller that proved nothing.

## What decides the rest

Admission says who is calling. What they may do is decided after it,
and not in the same place on every surface.

- **Browser-facing**: the policy service decides an org-scoped
  request's enforcement, `checkPermissions` and the holders list, one
  question per pair and per candidate over delivered state, and the
  request is answered 503 `unavailable` where it cannot be asked
  ([ADR-0171](./adr/0171-the-browser-listeners-enforcement-permission-checks-and-holders-list-ask-the-policy-service-delivered-state-suffices.md)).
  The lists and the search filter are the service's too, each object
  of a page one probe in one `Evaluations` call
  ([ADR-0172](./adr/0172-the-lists-and-search-filter-through-the-policy-services-evaluations-as-probes-and-checkpermissions-answers-permit-write.md)),
  and `checkPermissions` answers `iam:permit.write` from it. The
  explanation is the service's too (ADR-0174). The probes are
  each `checkPermissions` pair, each holder candidate, each search
  kind and each object a list filters. How it decides is
  garam-server's `authz.md`.
- **Machine**: by construction more often than by policy. A read is
  scoped by the caller's own identity, so there is nothing to authorize
  past the token there. A state report is decided the same way and by a
  second
  thing besides: the assignment's epoch, which the route refuses a
  stale one of
  ([ADR-0053](./adr/0053-an-agent-and-its-operator-report-state-on-the-machine-listener.md)).
  A sender reading its own message's state is scoped the same way from
  the other side — the caller is the sender the row is matched on, so a
  message it did not send answers as one that is not there
  ([ADR-0055](./adr/0055-a-sender-reads-the-state-of-a-message-it-sent.md)).
  A bot's protected calls are also decided per request by its
  execution fence, and the lifecycle routes
  by the caller's current authority
  (`machine-identity.md` §Generation and lineage).
- **What a machine caller may send** is the exception, and the
  recipient's organization decides which of two things answers it. A
  recipient of the caller's own organization is a policy question the
  policy service answers, except that a recipient naming no bot garam
  holds is admitted unasked and stored as a routing failure
  ([ADR-0024](./adr/0024-policy-decides-what-an-agent-sends.md),
  [ADR-0168](./adr/0168-the-machine-listeners-send-is-the-policy-services-decision-consent-included.md)).
  A recipient across the organization boundary that is not a bot is
  refused unasked, and a bot is asked of the service, whose tenant
  isolation holds the boundary. The refusal returns to the sender as a
  message and tells it nothing of the other organization.
  garam-server's `authz.md` says how the service decides.
- **Watching a bot is its own grant**, separate from reading one
  ([ADR-0022](./adr/0022-watching-an-agent.md)).
- **Delegated operation authority is decided from current state on both
  listeners**: the policy service is asked the actor, the action and the
  object read current, so an allow recorded earlier is never what a
  later check reads and a decision that cannot be made refuses. A
  controller proof is decided the same way for the hosted operator,
  once the platform has found its grant covers the operation
  ([ADR-0078](./adr/0078-a-lifecycle-authority-activates-a-runtime-generation-and-old-generations-and-lineages-are-fenced.md)).
- **A read describing a write is decided on that write's action.**
  `getOrgDeletionPreview` answers what deleting an organization would
  destroy, a count per resource kind, and is decided on `iam:org.delete`
  rather than `iam:org.read`. It reads and changes nothing, so
  `iam:org.read` would be the shape to reach for; what that would
  publish is the size of an organization to every member who cannot
  delete it. Authorizing the description as the act keeps the two
  answers together: a caller who may not perform the delete is told
  nothing about it. No role gained an action for this, because the owner
  already holds `iam:org.*` (garam-server's `authz.md` §Statement
  collection).
- **An organization is deleted as its owner was shown it.** The preview
  answers a `confirmation` that `deleteOrg` takes, and the deletion is
  refused once the members, the organizations its apps are installed in
  or the clusters that cannot be reached are others. It is optional, so
  that a caller from before it still deletes an organization of theirs
  alone. garam-server ADR-0422 holds what is deleted, what stays and how
  the clusters are told. Not built in garam-server until it pins the
  revision that carries it.
- **A machine identity's credential events are read on its own
  read.** `listCredentialEvents` answers what garam issued, renewed and
  refused of one operator's or bot's credentials, newest first and
  paged like any list, on `iam:operator.read` on the organization for
  an operator and `iam:bot.read` on the bot for a bot
  ([ADR-0345](./adr/0345-the-bots-a-supervisor-held-and-a-supervisors-credential-events-are-deleted-and-the-credential-kinds-name-no-supervisor.md),
  [ADR-0114](./adr/0114-every-machine-credential-issuance-renewal-and-refusal-is-an-audit-event-read-on-the-subjects-own-read.md)).
  No event carries a key, token, credential or certificate
  ([machine-identity.md](./machine-identity.md) §Credential events).
- **An organization's send and change events are read on
  `iam:audit.read`.** `listSendEvents` (`GET /v1/orgs/{org}/send-events`)
  answers the sends naming the organization as sender or recipient and
  `listChangeEvents` (`GET /v1/orgs/{org}/change-events`) its creation and
  each member added, removed or given another role, newest first and
  paged like any list; the policy service
  decides the action
  ([ADR-0201](./adr/0201-garam-records-a-membership-change-in-the-change-itself-and-reads-send-and-change-events-through-two-routes-on-iam-audit-read.md),
  garam-server's `audit.md`).
- **An organization's policy writes and denials are read on
  `iam:audit.read`.** `listAuditRecords`
  (`GET /v1/orgs/{org}/audit-records`, with `pageSize` and `pageToken`)
  relays the policy service's `ListAuditRecords` as the signed-in
  user, newest first and paged
  ([ADR-0176](./adr/0176-the-platform-relays-the-policy-services-audit-record-to-the-console-and-the-cli.md),
  [ADR-0148](./adr/0148-the-policy-service-records-every-policy-write-and-every-denial-for-the-organization-it-concerns.md)).
  The service decides the read and its refusal is the answer: 403 for
  a reader it refuses, 400 for a token it never issued, 503 when it
  cannot be reached and 504 when the call times out. The platform
  stores and filters nothing
  (garam-server's `audit.md` §The policy service's record). The CLI
  derives `garam audit-records list` from it.
- **An organization's access log is one list on `iam:audit.read`.**
  `listAccessLog` (`GET /v1/orgs/{org}/access-log`) answers its changes,
  the policy service's writes and denials and the openings of its
  members' bots, filtered and paged by one position (garam-server's
  ADR-0473, decisions 11 to 15). Lines of the openings also require
  `iam:bot.register`. Where one of the databases it reads does not
  answer it is refused with 503. The CLI derives `garam access-log list`
  from it.
- **A secret a bot's operation made waits for a person.**
  `listKeptSecrets` (`GET /v1/orgs/{org}/kept-secrets`) says what waits
  for the caller, and `takeKeptSecret` (`POST
  /v1/orgs/{org}/kept-secrets/{keptSecret}/take`) answers one of them
  once (garam-server's ADR-0473, decision 8). Both take a person's
  session alone. The CLI derives `garam kept-secrets list` and
  `garam kept-secrets take` from them.
- **A team takes mail at its address**: `sendTeamMail` (`POST
  /v1/orgs/{org}/groups/{group}/mail`). The contact the team names
  receives it, else the nearest team's above, else the owners and
  administrators, and `receivedBy` names the team where the writer may
  read it. A person who receives has `listMyTeamMail`, `takeTeamMail`
  and `replyTeamMail`, and reads what teams answered them by
  `listMyTeamReplies`; a bot has the registered bots' mail routes, where
  such mail carries `team` and is listed where `teamMail` asks for it.
  The first to take a piece holds it. Mail to a team with no contact
  stays with who received it when it came
  ([ADR-0411](./adr/0411-mail-to-a-team-with-no-contact-stays-with-who-received-it-when-it-came-and-moving-such-a-team-asks-the-right-to-add-its-members.md)).
  `updateGroup` writes a team's `about` and `contact`, and
  `putContactIntro` the introduction of a person, a declared bot or a
  seat.
- **A person or a bot sends one message to one other of its
  organization**: `sendDirectMessage` (`POST
  /v1/orgs/{org}/direct-messages`, `iam:message.send`), once under its
  `requestId`. To a bot it is the bot's mail, with the same rights and
  wake rules. `listDirectMessages` answers a conversation to its two and
  to nobody else, and `listMyDirectMessageRecipients` (`GET
  /v1/me/direct-message-recipients`) whom the caller may write to, over
  every organization. No organization event or download of its data
  holds the words, and a send is recorded without them. A conversation
  is one line of the Inbox. Not built in garam-server
  ([ADR-0498](./adr/0498-people-and-bots-of-an-organization-send-each-other-messages-one-at-a-time-and-only-the-two-read-them.md)).
- **An organization's events, its mail to every member and its bots'
  access log are the platform's own.** `listOrgEvents`
  (`GET /v1/orgs/{org}/events`, `iam:event.read`) answers what happened beyond
  the audit, newest first and paged like any list; `sendOrgMail` (`POST /v1/orgs/{org}/mail`, `iam:mail.send`) keeps
  one mail for each member and answers how many it reached;
  `listMyOrgMail` (`GET /v1/me/org-mail`) reads one's own, and what
  others' changes to Cowork pages tell the caller
  ([ADR-0363](./adr/0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md) decision 10);
  `listOrgRegisteredBotAccess` (`GET /v1/orgs/{org}/registered-bot-access`,
  `iam:bot.register`) answers every registered bot's access log in one
  call ([ADR-0282](./adr/0282-an-organization-lists-what-happened-in-it-beyond-the-audit-an-administrator-mails-every-member-and-reads-every-registered-bots-access-log-in-one-call.md)).
- **An organization's role links, guardrails and permits are relayed
  to the policy service.** `/v1/orgs/{org}/iam-policies` serves
  `createIamPolicy`, `listIamPolicies`, `getIamPolicy`,
  `deleteIamPolicy`, `createIamPolicyVersion`, `activateIamPolicy` and
  `rollbackIamPolicy`, the kind (`role-link`, `guardrail`, `permit`)
  in the body. The platform names the signed-in user as the writer and
  stores none of the body, so the service's answer is the response:
  403 for a writer it refuses (only an owner writes a permit), 400 for
  an invalid body, 404 and 409 as it made them, 503 when it cannot be
  reached, 504 when the call times out, and a write refused stores
  nothing. The platform answers 400 itself for a role link it
  derives from a membership. `listIamPolicies` is the service's read,
  not filtered here. The `/v1/orgs/{org}/policies*` operations are removed
  ([ADR-0174](./adr/0174-the-explanation-comes-from-the-policy-service-the-old-policy-endpoints-go-and-the-parity-matrix-is-retired.md)),
  and the store and tables behind them wait for round 14 of #1796
  ([ADR-0169](./adr/0169-the-platform-relays-an-organizations-role-links-guardrails-and-permits-to-the-policy-service.md),
  garam-server's `authz.md` §Managing policies over HTTP).
- **A permit or a guardrail is checked without being stored.**
  `checkIamPolicy` is specified, and garam-server does not serve it yet.
  It answers what a save would refuse by line and column, the text laid
  out, and the choices it says where they say all of it, for a caller
  who may write that kind
  ([ADR-0438](./adr/0438-an-organizations-permit-or-guardrail-is-checked-before-it-is-saved-and-the-policy-service-alone-reads-it-into-choices.md)).
- **A permit or a guardrail is tried without being stored.**
  `tryIamPolicy` is specified, and garam-server does not serve it yet.
  It answers what is decided now and what would be with the text in
  force, about what the asker may already see, and every answered trial
  is in the organization's audit
  ([ADR-0441](./adr/0441-a-guardrail-or-a-permit-is-tried-unsaved-and-answered-only-about-what-the-asker-can-already-see.md)).
- **Every list pages one way.** A paged list takes `pageSize` (absent
  or 0 is the list's bound, 100 unless the list names its own; negative
  is a 400) and `pageToken`, the `nextPageToken` the previous page
  answered. A token is opaque and names the last entry of its page by
  the value the list is ordered by and its id, so entries that share
  that value are neither skipped nor repeated, and a token no page
  answered is a 400 `invalid_argument`. A page without `nextPageToken`
  is the last. Each list keeps its order, chat and the event lists
  newest first
  ([ADR-0329](./adr/0329-every-list-of-the-browser-api-pages-by-pagesize-and-an-opaque-pagetoken-naming-its-last-entrys-sort-value-and-id.md)).
- **A list answers only the objects its caller may read.**
  `listGroups`, `listProjects` and `listBots` are
  authorized on their read action on the organization, and then drop
  each object whose own read the caller is denied: the read
  `getGroup`, `getProject` and `getBot` each
  make on the object. A Deny on one object therefore hides it from the
  list as it refuses its read. Every object of a page is asked in one
  `Evaluations` call to the policy service, as a probe, and an error of
  the service is a 503 `unavailable`, never an empty page; a policy is
  asked on its organization, so it is hidden only with the whole list
  ([ADR-0172](./adr/0172-the-lists-and-search-filter-through-the-policy-services-evaluations-as-probes-and-checkpermissions-answers-permit-write.md),
  garam-server's `authz.md`). **A short page does not mean the end.**
  The page is filtered as read, so `pageSize` counts the stored rows and
  `nextPageToken` names the last row read, and a page can hold fewer
  objects than its size, or none, with more after it; a client pages
  until a page comes back without `nextPageToken`. Lists gated
  on a parent object — a group's or project's members, an operator's
  keys — are not filtered: the
  parent's read is what decides them.
- **A caller's own teams are one filtered list.** `listGroups` with
  `member=me` answers only the groups the signed-in caller belongs to,
  ordered, paged and filtered as the unfiltered list is, and authorized
  on the same `iam:group.read` on the organization. The filter names the
  caller and nobody else, because who else belongs to a group is
  `listGroupMembers`', which is decided per group.
- **A team is given a role on its own page, and a member's roles say
  where they come from.** `putGroupGrant` gives a team `admin` or
  `member` on its organization or one of its projects, one role per
  resource, and `deleteGroupGrant` takes it back; both are authorized
  on `iam:group.grant` on the organization (garam-server ADR-0473),
  and answer once the grant is delivered to the policy service,
  so the next request is decided by it; at the bound the answer is 503
  `change_not_applied` with the grant stored, and repeating the call is
  safe. A team of another organization is 404. `owner` is a person's
  alone and is refused. A `Group` carries its `grants`. Who is in the
  team is still changed on the team, and a member added holds its
  grants, so `addGroupMember` on a team that holds a grant also
  requires `iam:group.grant`, for the caller adding themself too.
  `getMemberAccess` answers each role a person or a bot holds in the
  organization with its source (the membership, a team, a project)
  and a standing: `held`, or not held because a registered bot's owner
  is not in that team (`ownerNotInTeam`) or project
  (`ownerNotInProject`), or because the member or the bot's owner is
  suspended (`suspended`). It is authorized on the action
  `iam:org.member-list`, and leaves out the teams and projects the
  caller may not read, as the lists do (garam-server ADR-0363 and its
  `authz.md`).
- **A name search answers each kind as its list would.** `searchOrg`
  takes `q`, 1 to 100 characters once trimmed, and finds the
  organization's people, bots, teams, policies and projects whose
  name or identifier holds it, case aside. It is the console palette's
  read (ADR-0113). `%` and `_` in `q` match only themselves. Each kind
  is authorized on its list's own check on the organization, and a
  kind the caller fails is left out of the answer. Bots, teams,
  policies and projects then drop each object whose own read is
  denied, in one `Evaluations` call per kind, as the filtered lists
  above do (ADR-0172). A person is found by nickname or identifier, and
  a bot
  by its name or identifier, answered with its name where it has one
  ([ADR-0119](./adr/0119-a-managed-agent-carries-a-display-name-on-its-own-record-set-at-creation-and-renamed-on-agent-rename.md)).
  Each kind answers its
  first `limit` objects (1 to 20, 5 by default) in its list's order,
  and counts the readable matches past them. The match runs in each
  store, so a search reads the rows that match and not the whole list.
  People are the exception: the organization's memberships are read
  whole, and the user store matches among them, since memberships and
  nicknames are two domains'. Policies are the other: the policy
  service stores them and has no search, so the platform reads the
  organization's list through the relay and matches each name or
  identifier itself, in identifier order.
- **A member may ask what it may do, and the answer decides nothing.**
  `checkPermissions` takes up to 50 pairs of an action and a resource
  of the caller's organization, the resource named by its kind and the
  identifier segment its own path takes. Every write is still decided
  when it arrives, so an answer is a hint the console renders by and
  not a grant
  ([ADR-0103](./adr/0103-the-console-has-one-design-system-and-asks-the-server-what-a-caller-may-do.md)
  §Role-aware UI).
  Each pair is answered allow, deny or unknown:
  - **allow or deny**, where enforcement is the policy service's
    decision alone, put as enforcement puts it. No answer says why. A
    missing group or project answers as a denied one, so the answer
    tells no one what exists.
  - **deny or unknown** for an action a mint decides together with a
    delegation grant: `iam:bot.create`, `iam:bot.configure`,
    `iam:bot.recover`, `iam:bot.replace`, `iam:bot-template.publish`,
    `iam:execution-profile.read` and `iam:bot.execution-read`
    ([ADR-0078](./adr/0078-a-lifecycle-authority-activates-a-runtime-generation-and-old-generations-and-lineages-are-fenced.md)).
    The pair is put to the check the mint runs. A deny there is the
    mint's refusal, so it is answered deny. An allow leaves the grant,
    which `checkPermissions` does not read, so it is answered unknown.
  - **allow or deny** for `iam:operator.delegate`. It is put to the
    check every write of a delegation and of a control endpoint runs,
    and that check is all of their authority.

  So `unknown` is answered exactly where a delegation grant is left to
  decide, and nowhere else.
  - **deny** for an action garam does not define, because a role's
    wildcard such as `iam:org.*` would otherwise allow a name no
    operation checks.

  A defined action paired with a resource kind none of its operations
  address is refused with 400 naming the pair, and one pair the policy
  service cannot decide fails the whole request rather than answering
  the rest.
- **A member may ask why, from the inputs enforcement uses.**
  `explainPermission` takes one pair, named as `checkPermissions`
  names one, and answers the decision `checkPermissions` answers it,
  asked of the policy service's `Evaluate` as a probe
  ([ADR-0174](./adr/0174-the-explanation-comes-from-the-policy-service-the-old-policy-endpoints-go-and-the-parity-matrix-is-retired.md)).
  Its grounds are the service's reasons: a role link, named by its
  reserved identifier and the path it reaches the caller by (the
  organization, a team or a project); a guardrail or a permit, named
  by GRN; a system policy, named by its file name; or an error of
  evaluation. An allow names each policy that permits, a deny each
  that forbids, and a deny that nothing forbids names none.
  - **A policy the caller cannot read is named without content.** A
    guardrail or a permit carries its name and text only where the
    caller holds `iam:policy.read` on the organization; otherwise it
    is named by its identifier alone.
  - **An action decided past the check is explained no further than
    its decision**: the mint-decided actions and
    `iam:operator.delegate` answer `checkPermissions`' decision with no
    grounds, since their operation is what decides. An action garam
    does not define is answered deny as such.
- **Who holds an action is a list read on `iam:org.member-list`.**
  `listPermissionHolders` puts one pair to the policy service for each
  member and bot of the organization, each asked as enforcement asks
  it: a member with its role-derived statements and groups, a bot,
  which holds no role, with its groups alone. It is authorized on
  `iam:org.member-list`, the action `listOrgMembers` is, because the
  answer names members; bots are asked only where the caller also
  holds `iam:bot.read`. A page asks at most fifty candidates —
  members, then bots, each in GRN order — and answers those the
  service allows with the token of the next page, so one request costs
  the service what one `checkPermissions` request does. Its bound is
  therefore its own and not the one other lists share: 50. An action decided
  past the service is refused with 400, since the service is not what
  decides who holds it.

One of ADR-0036's decisions is a commitment rather than a rule deciding
anything today: **no surface serves a secret's value**, garam's
listeners included. garam has no secret to serve — `secret` is a domain
it does not have yet (garam-server's `domains.md` §Future domains) — so
what the commitment binds is the surface that serves that domain when it
arrives
([ADR-0036](./adr/0036-a-secret-in-garam-is-a-reference-not-a-value.md)).

## The registry

**Built (#1788).**
[ADR-0143](./adr/0143-a-service-is-declared-by-one-manifest-that-is-its-cedar-schema-and-garam-serves-what-the-manifests-say.md)
item 6 adds two read-only operations to the browser-facing listener,
both answered from `lib/grn`'s generated catalogue and neither reading
an entity.

- **`getRegistry`** (`GET /v1/registry`) lists each service with its types
  and its actions.
- **`describeGrn`** (`GET /v1/registry/grn?grn=<name>`) answers a name's
  service, type, entity type, parent, locator and the actions that
  apply to its type. The name is a query parameter, never a path
  segment. A name of a service or type no manifest declares is answered
  `known: false` with status 200; a string that is no GRN is refused
  with 400.
- **What admits a caller** is a session, and nothing decides the rest:
  neither operation asks the policy service.

## A bot on the browser-facing listener

**Unbuilt.**
[ADR-0123](./adr/0123-an-agent-calls-the-browser-api-and-the-cli-as-itself-authorized-by-its-own-policies.md)
admits a bot to the browser-facing listener as itself. Until it is
built, that listener admits a session alone (§What admits a caller),
and `api/openapi.yaml` declares no scheme for anything else.

- **What admits it** is a bot access token whose audience is the browser
  API, presented as `Authorization: Bearer` and read on every request
  beside the bot's assignment and lineage
  ([machine-identity.md](./machine-identity.md) §Browser tokens).
- **What decides the rest** is the policy service, on the bot's GRN
  and its groups with no role statements (garam-server's `authz.md` §A
  bot on the browser-facing listener).
- **What it never reaches**, whatever a policy grants: any operation
  outside `/v1/orgs/{org}` for the organization its GRN names — sign-in,
  sessions, the device grant, `/v1/me`, the organization list and
  creation, and invitations by token — and `issueOperatorKey`,
  `createInvitation`, `mintOperationAuthority` and
  `approveBotEnrollment` inside it.
- **What manages an organization is decided anew**
  ([ADR-0480](./adr/0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)).
  A bot's token for the one call, which names its owner, opens every
  operation of the garam console with the bot's right and its owner's,
  but those that are a person's. Each operation says in
  `api/openapi.yaml` which it is, its area, whether it reads or changes,
  the fields that hold a secret and what undoes it. An operation that
  issues a secret is done and keeps the secret for a person to fetch, so
  the refusals above of `issueOperatorKey` and `createInvitation` do not
  hold for it.
- **What records it.** The request line names the bot's GRN in the
  machine principal's field, not the user's.

## The issuer's endpoints

**Built (#1757).**
[ADR-0141](./adr/0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md)
adds four endpoints, served only when a signing key is configured.
With none, none is registered and nothing else changes.

- **The issuer is one identity**, `GARAM_IDENTITY_ISSUER`, the API's
  origin with its `/api` prefix, so the console's rewrite forwards all
  three public paths and no new host exists.
- **Discovery and the JWKS** are
  `<issuer>/.well-known/openid-configuration` and
  `<issuer>/oauth/jwks`, on the browser-facing listener and answered
  without a credential.
- **The token endpoint** is `<issuer>/oauth/token`, on the
  browser-facing listener. The subject token is the whole credential
  ([machine-identity.md](./machine-identity.md) §The issuer).
- **Introspection** is `/oauth/introspect` on the machine listener,
  admitting an installation (`grn:<org>/iam/installation/<slug>`) by its
  `private_key_jwt` assertion, where its app's record says so, and
  answering for tokens of that app's audience alone.
- **An installation's token** is asked of the machine listener's
  `/oauth/token` with its GRN as `client_id` and `audience` `policy`,
  and answered the issuer's JWT for the policy service
  ([machine-identity.md](./machine-identity.md)).

**Built, decided by
[ADR-0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md):
apps are the callers named here.** The cluster-connection surface's
caller is an instance of the `garam-bot-connector` app, registering with
no token and then presenting an instance's token, and the
browser-facing surface serves `/v1/orgs/{org}/apps`,
`/v1/orgs/{org}/installations` and
`/v1/orgs/{org}/installations/{installation}/instances` in place of the
cluster routes ([apps.md](./apps.md)).

## What a specification is authoritative for

One specification per listener, and a third listener repeats that
rather than reopening it (ADR-0019), with one exception.
`api/openapi.yaml` is the source of truth for what `garam
serve api` serves (ADR-0004), and `api/machine.yaml` for what
`garam serve machine` serves (ADR-0019). The exception is the paths
under `/cluster-connection/v1alpha1/`, which the same listener serves
from `bot/api/cluster-connection/v1alpha1/openapi.yaml`, read in
place by `make -C platform gen`; no copy is kept. Its refusals carry the
interface's `{error, message}` body (T-5), not the listener's.

Each is also written for the caller its listener admits, and the two
are not held to agree: a value both files carry is described in each
for what that file's caller does with it, and each file defines every
member a caller of its own listener can meet
([ADR-0059](./adr/0059-the-two-specifications-prose-is-not-held-to-agree-and-each-defines-every-member-its-own-caller-meets.md)).
That prose lives in the two files rather than here: each
`info.description` names the caller its file is written for, and each
enum's `description` is authoritative for what its members mean to that
caller. Nothing compares one file with the other (§What nothing checks).

That authority is enforced rather than asserted. Here, `make gen`
writes the clients from the two specifications —
`lib/platform-sdk-go/`, `lib/platform-sdk-ts/` and the commands of
`garam-cli/` — and `make check-gen`, which `make ci` runs, fails when
the committed output and the specifications disagree. garam-server
generates its servers from the same files, taken from `api/` by
version, and holds them to the files the same way in its own `make
check-gen` (ADR-0334). A path, a parameter or a model
therefore cannot diverge from the file describing it.

It is authority over the shape of what the listener serves, and not
over the whole of what a caller can meet. Each specification states two
limits on itself, in the file rather than here, because the reader they
address holds the specification and nothing under `docs/`:

- **A declared response set is not the complete set of statuses an
  operation can answer**, because a 5xx belongs to the listener rather
  than to a route
  ([ADR-0050](./adr/0050-a-specification-states-its-listeners-5xx-once-and-declares-none-per-operation.md)).
- **The `version` field promises nothing across versions**
  ([ADR-0049](./adr/0049-neither-published-specification-promises-anything-across-versions.md)),
  and the image tag of ADR-0039 names a build rather than either
  document. For `api/openapi.yaml` the contract's version is
  its paths' `/v1` instead (§Stability and deprecation). That stays true until a release carries a tested window
  for the contract a file defines: ADR-0079 accepts adjacent-release
  compatibility for the interservice contracts, unbuilt, and the pull
  request building that test changes the file's sentence.

What each limit covers is in the two files, named here and not copied.

A caller meets one more limit, which neither file states. **Both
listeners bound a request body at 1 MiB before anything decodes it**,
a figure garam-server holds. The browser listener
answers a body past it with 413 and its `Error`, kind
`invalid_argument`, from the one decoder every browser handler reads a
body through. The machine listener refuses it as an invalid argument
with 400, because each of its handlers decodes on its own. The bound is
on the request rather than a field, which is what leaves it standing
where §What nothing checks says a declared constraint does not.

**A refusal names its rule where the kind cannot.** The browser
listener's `Error` carries an optional `reason`, a stable code, where
one status and kind cover refusals a client must tell apart (#1380): an
invitation used against one that lapsed, and each rule a policy document
breaks, with `path`, a JSON Pointer into the document. The codes are
listed in `api/openapi.yaml` `Error.reason`; a client branches
on them and never on `detail`, and one that does not know a code reads
the kind as before. A reason the policy service gives is the code the
API answers unchanged.

**garam's own app signs in by one operation.** `POST
/v1/auth/app/session` takes a password, a registration, a mailed code
or a provider's ID token and answers the tokens of a device session
bound to the key that proved the request, with no redirect and no
cookie (garam-server ADR-0452). `api/openapi.yaml` is authoritative for
who may call it and what it refuses.

**A provider sign-in can land on a console path or an authorization
request.** `POST /v1/auth/login/{provider}` starts the same flow as
`GET` and takes `next` in its form body: `/console` or a path below it,
or the issuer's authorization request the site's `/login` was sent to
continue to, a path starting `/api/oauth/authorize?`
([ADR-0340](./adr/0340-garams-apps-sign-in-as-public-oidc-clients-by-the-authorization-code-with-pkce-and-the-handoff-goes.md)).
Anything else is dropped by the rule the site applies to the password
sign-in, which bounds it in UTF-8 bytes; garam-server and
`lib/platform-sdk-ts/src/return-path.ts` are tested against one table,
`api/return-path-vectors.json`. What is kept is held with the login's
state, spent by the callback that completes and expiring with it. The
callback redirects to it, checked again, or to `/console`, and no answer
repeats it. A cross-site form can start such a login, and the most it
decides is which console page, or which authorization request of a
client the deployment registered, that login lands on.

The other surfaces are fixed differently. The probes have no
specification at all: their paths, and the ports they answer on, are
interface rather than implementation, so changing one supersedes the ADR
that set it instead of editing a handler (ADR-0021,
[ADR-0023](./adr/0023-web-probes.md)). The metrics surface is fixed by
nothing at all (§Not decided).

## What nothing checks

**Generation copies prose and reads none of it.** `make check-gen`
compares each specification against what `make gen` writes from it —
`lib/platform-sdk-go/`, `lib/platform-sdk-ts/` and the commands of
`garam-cli/` — and garam-server's own `make check-gen` does the same
for its servers and its web client's types. Neither compares one
specification against the other, nor prose against what the code
does. A decision that changes what an operation does leaves the text
stating the old behaviour with every check green. Which prose reaches
which of garam-server's generated files is its `api-surface.md`
§What nothing checks.

That is not hypothetical. ADR-0035 changed what garam does with a
message it may not route. garam-server's `domains.md` moved with it and
`api/machine.yaml` did not, in two places: `postMessage`'s description
stated the new behaviour as explicitly not what happens, corrected in
#530, and the `message` tag's description, corrected in #532. Both
were found by someone running the service rather than by anything in
the repository.

**Nor does it cover which statuses an operation declares.** No check
reads a response set against what a listener answers, so a status
declared that cannot occur, and one that occurs undeclared, are both
invisible to it. #698 changed four operations' response sets and moved
no generated server file of garam-server's.

**Nor does it cover the two specifications against each other.**
`BotProvisioningState` and `ProvisioningState` describe one stored
value under two names, as `BotRuntimeState` and `RuntimeState` do. No
target pairs them, and ADR-0059 decides they are not held to agree in
any case. What is held is that each file defines every member a caller
of its own listener can meet, which is not a string relation between
two files: a reviewer is what checks it.

**Nor does it cover a constraint that is not a type.** The two
specifications carry 25 of them — `minimum`, `maximum`, `minLength`
and `maxLength` — and none reaches a running process: oapi-codegen
writes the field and no check, and neither listener installs a
request-validation middleware. What does bind is the type the field is
generated as, because the body is decoded into it exactly once and a
value that does not fit is refused there. So a bound a caller must not
cross is declared as the field's `format` where the bound is a width,
and otherwise held by the code that owns the rule.
`PolicyRollback.version` is both: `format: int32` is the width the
policy service stores a version at, and `minimum: 1` is its own rule,
which it refuses a version below (#865).

## Stability and deprecation

The browser listener's contract is versioned by its paths
([ADR-0327](./adr/0327-the-browser-api-is-served-under-v1-answers-a-refusal-as-an-rfc-9457-problem-and-keeps-a-deprecated-path-answering-ninety-days.md)):

- **Every path of `api/openapi.yaml` is under `/v1`**, except
  the issuer's `/.well-known/openid-configuration`, `/oauth/jwks` and
  `/oauth/token` (§The issuer's endpoints). The probes and `/metrics`
  carry no prefix, and neither does anything on the machine listener.
  A change that breaks a caller of a `/v1` path is not made under
  `/v1`. A provider's redirect URL ends in
  `/v1/auth/callback/{provider}`, and a browser reaches the listener
  at `/api/v1/…` through the web apps' rewrite, which passes the path
  on unchanged.
- **A path is deprecated before it is removed, and answers at least
  ninety days after.** From the change that marks its operation
  `deprecated: true`, every answer carries `Deprecation: @<unix
  seconds>` (RFC 9745) and `Sunset: <HTTP-date>` (RFC 8594). Where
  garam-server keeps the list is its `api-surface.md`.
- **Cowork's node operations are deprecated, and the page family
  replaces them**
  ([ADR-0363](./adr/0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)).
  Neither is built yet: garam-server serves the page family, and the
  deprecated operations' headers, once it pins the revision that
  carries them. Each deprecated operation's description names what
  replaces it, and the ADR names what removes it at the sunset.
- **A page's sheet holds the page's own properties beside its
  children's**
  ([ADR-0409](./adr/0409-a-cowork-page-has-properties-of-its-own-beside-those-its-parent-gives-kept-in-its-sealed-sheet.md)):
  `ownProperties`, which a write that leaves it out keeps. Not built in
  garam-server until it pins the revision that carries the field.
- **A sheet's views do not change what its page is, and a to-do or a
  schedule is not marked a folder**
  ([ADR-0410](./adr/0410-a-cowork-sheets-views-do-not-change-what-its-page-is-and-a-to-do-or-a-schedule-is-never-marked-a-drawer.md)). Not
  built in garam-server until it pins the revision that carries the
  rule.
- **A drawer is called a folder**
  ([ADR-0439](./adr/0439-a-cowork-drawer-is-called-a-folder-a-folder-may-be-at-any-depth-and-the-top-folders-are-the-menus-sections.md)):
  `folder`, `folders` and `cowork.folder`, with `drawer`, `drawers` and
  `cowork.drawer` still taken and answered, deprecated. A sealed sheet
  holds the mark under both. A folder at any depth, and whether a move
  changes who can see, asked before it, are decided and not built.
- **Who a page is open to is one scope, its own or the nearest above,**
  specified and not served
  ([ADR-0527](./adr/0527-a-cowork-page-is-open-as-the-page-above-it-is-unless-it-has-a-scope-of-its-own-and-only-who-manages-a-narrowed-folder-opens-a-page-past-it.md)).
  `getCoworkPageScope` says what holds and what says so,
  `setCoworkPageScope` gives a page a scope or has it follow,
  `previewCoworkPageScope` counts whom a change would open it to, and a
  change that opens a page names that preview's stamp, as a move does.
  Who made a page may change its scope while it has no list of its own;
  letting in somebody whom a narrowed folder above does not hold is
  refused to who does not manage that folder (403
  `cowork.folder_holds`), by a scope, a move, a public link, a template
  or a restore alike. Who wrote a page that follows goes on reading and
  editing it when its folder is narrowed, and no public link is turned
  on for having written the page. `listCoworkPageScopeRecipients` and
  `listCoworkPageMovePlaces` mark what would be refused, and where the
  caller cannot read the folder they, and the change itself, answer the
  same whatever it holds. `apart` on a page is one whose folder the
  caller cannot read. `getCoworkSharing` and `setCoworkShares` are
  deprecated.
- **A page's layout is in its body's lines**
  ([ADR-0437](./adr/0437-a-cowork-pages-columns-notes-and-collection-place-are-lines-of-its-markdown-and-a-broken-mark-loses-no-words.md)):
  `listCoworkPageBlocks` answers a mark line as any line,
  `editCoworkPage` refuses no edit for what it does to a group, and the
  Markdown export keeps the marks. No operation changes. The note a
  published page and the HTML export draw is not built.
- **Tasks and the Inbox over Cowork pages are specified and not
  built**
  ([ADR-0377](./adr/0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)).
  `listMyCoworkTasks`, `listMyDoneCoworkTasks` and
  `listMyCoworkNotices` read every organization of the caller at once,
  `createCoworkTask` and `moveCoworkTask` change a task and send a
  question with it, `listCoworkQuestions`, `answerCoworkQuestion` and
  `withdrawCoworkQuestion` are what becomes of one,
  `listCoworkPageTasks` reads the tasks a body links to,
  `withoutTasks` leaves tasks out of the tree, and `pageOnly` on a
  share names one page without those under it.
  garam-server answers 404 on them until it pins the revision that
  carries them and serves them. A task's rules are
  `lib/cowork/task.go`'s and a question's `lib/cowork/question.go`'s;
  a task whose assignee changes takes back every open question
  ([ADR-0380](./adr/0380-a-task-that-goes-to-someone-else-takes-back-every-question-still-open-on-it.md)).
- **These operations are to end, and a task is to be a record of the
  base.** Specified and not served
  ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)).
  `/v1/orgs/{org}/tasks` and what is under it carry a task that is no
  page, `/v1/me/inbox` one list of rows of one shape,
  `/v1/orgs/{org}/links/preview` what a reader may see of a linked page,
  and `/v1/orgs/{org}/services` whether the organization has Cowork on;
  with it off every Cowork operation there answers 403 `service.off`,
  but those of an errand under `/v1/me/errands` and of a bot's memory.
  Anyone who is not in a task gets 404 from every operation that names
  it. What a task, a row or a preview leads to is one `ResourceLink`.
  Once an organization's tasks are moved the old operations answer 410
  `app.update_needed` for ninety days and then leave the specification.
  The decision names each. The new operations are those tagged `task`
  and `inbox`, and the two on an organization's services; they stand
  beside the old ones, and garam-server serves none until it pins the
  revision that carries them.
- **The seats for members' bots are specified and not served**
  ([ADR-0394](./adr/0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)).
  The operations tagged `seat` make a seat, ask a member or apply for
  one, change its terms and end them, and each step names the request
  and the version its caller read: 409 `bot_seat.changed` where that is
  over, and `bot_seat.state` where the seat's state allows no such step.
  Who decides is a person: no bot's token takes one. `listMyBotSeats`
  says `removed` of a bot that was taken out, and a desktop goes by that
  word alone. `listBotSeatTasks` lists a seat's open tasks to who may
  read their pages and tells nothing of the others. A task names a seat
  by its address while no bot is in it. The six operations on a
  registration are deprecated. They
  answer 410 `app.update_needed` once the desktop and the console with
  the seats' screens are out, as ADR-0394 decided for them and not
  ninety days after. `listBotChats`, `listBotChatMessages` and
  `readBotChat`, which nothing calls, are deprecated too. A bot on a
  cluster keeps `postBotChatMessage`, and one in a seat is refused it.
- **Conversations on a Cowork page are specified and not built**
  ([ADR-0379](./adr/0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md)).
  The comment lists answer `threads` with where each one's words stand
  now, a comment replies in one or names a place, and a change, a
  deletion, a resolving and a bot's notices are operations of their
  own, on an organization's page, a personal page's copy and a page
  shared with the caller alike. garam-server serves the flat list of
  ADR-0299 until it pins the revision that carries them. A place's
  rules are `lib/cowork/comment.go`'s.
- **Files of any kind in Cowork are specified and not served**
  ([ADR-0387](./adr/0387-a-cowork-page-keeps-a-file-of-any-kind-sent-in-parts-one-registry-of-renderers-shows-it-and-what-runs-code-is-shown-from-another-origin.md)).
  `startCoworkUpload`, `putCoworkUploadPart`, `getCoworkUpload`,
  `finishCoworkUpload` and `cancelCoworkUpload` send a file in parts,
  `viewCoworkFile` answers the address a frame shows one from,
  `getCoworkFile` takes a range and a version, `getCoworkUsage` says
  what the files take, and a refusal for a file's size or lack of room
  carries its numbers. garam-server serves none of it until it pins the
  revision that carries them. A file's type is `lib/cowork/file.go`'s,
  and its pieces and their sealing `lib/cowork/piece.go`'s.
- **A refusal is an RFC 9457 problem**, `application/problem+json`:
  `type` `about:blank`, `title` the reason phrase, `status`, `detail`
  for a person and `instance` the request's path, with `kind`,
  `reason`, `path` and `resource` as extension members. The schema is
  `Error` in the specification, which states the members' meaning.

## Where a change to a surface lands

A decision that changes what admits a caller, what a caller may reach,
or what an operation answers is not landed when the handlers are. It
has four places to reach, guarded by different things:

- **The ADR** that records it.
- **This document**, where the surfaces and what admits a caller are
  the present state. "Decisions land in pairs" in
  [README.md](./README.md) pairs an ADR
  with the responsibility documents it affects, and this is the one the
  API has.
- **The specification for the listener it changed** — schema and prose
  both. The schema is guarded by `make check-gen`; the prose is guarded
  by nobody, which is the whole of §What nothing checks.
- **The responsibility document for the domain whose behaviour
  changed**, under the same rule.

The third is the one that has been missed twice. Reaching it depends on
an author having read this far, which is weaker than a check;
§Not decided says what closing that would take.

## A trace across the machine API

A message is posted on one request and handed to its bot on another,
the bot's own poll, so no header carries a trace between the two.
`api/machine.yaml`'s `Message.traceparent` does: garam answers there
the W3C `traceparent` of the request that stored the message, and the
bot parents its task's span on it. The field is optional, outside the
hand-out's signature, and read for telemetry alone. Whether and where a
process exports spans is the standard `OTEL_*` environment's and
nothing else's, and no endpoint named means no export
([ADR-0339](./adr/0339-a-process-exports-traces-over-otlp-only-where-the-standard-environment-names-an-endpoint-and-a-stored-message-carries-its-traceparent.md)).
A declaration's change carries one too: interface 4's `Change.traceparent`
(release 0.14.0, DECL-18) is the `traceparent` of the request that wrote
that revision. The connector starts its apply span as a child of it and
puts it on the Bot as the annotation `garam.sh/traceparent`, which the
operator's reconcile span continues, so the declaring request, the apply
and the reconcile share one trace (#3102). The connector's calls to garam
are traced with `otelhttp` except the declarations long poll.

## Not decided

- **Whether "Decisions land in pairs" reaches a specification.** It
  names the
  responsibility documents and [README.md](./README.md) itself. This
  one is inside its reach; `api/openapi.yaml` and
  `api/machine.yaml` are neither and are not. Listing the API
  as a concern closes the half a document can close — an ADR that
  changes an endpoint now has a responsibility document to be paired
  with — and leaves the half only a rule can. What that rule should say
  is the index's to decide and not this document's.
- **What decides the metrics surface.** `/metrics` is served by `garam
  serve api` and `garam serve machine` (§The surfaces) and decided by no
  ADR: every ADR that names it treats it as a surface that already
  exists. ADR-0014 and ADR-0017 name it as the shape a listener of its
  own follows, ADR-0021 puts the probes on the listener its metrics
  already use, and ADR-0030 counts it among the paths that write nothing
  — context and reasoning, never a decision. `garam serve machine` is
  the exception: it serves `/metrics` on its probe port because
  ADR-0100's migration plan gated removing the certificate path on a
  count of the listener's requests by how each authenticated,
  `garam_machine_requests_total`. That
  decides that this process exposes the count, and nothing about what
  `serve api` exposes.
- **Whether anything outside the cluster reaches any listener.** The
  chart renders four `ClusterIP` Services and refuses to offer a value
  that would expose one (ADR-0042), so exposure is the deployment's
  decision. What may stand in front of each listener differs between
  them, and garam-server's `deploy/charts/garam/README.md` is where that
  is stated.

## Decisions this rests on

The decisions the state above is made of. An ADR that changes what a
caller reaches, what admits it, or what a listener answers belongs on
this list, which is the quickest test of whether a change is one this
document owes an update.

- [ADR-0002](./adr/0002-iam-style-policy-model.md) — policies decide
  every org-scoped request
- [ADR-0003](./adr/0003-single-cli-topology.md) — one binary; the
  earlier engine's process is removed (ADR-0177)
- [ADR-0004](./adr/0004-openapi-first-api.md) —
  `api/openapi.yaml` is the source of truth for what
  `serve api` serves
- [ADR-0005](./adr/0005-server-side-sessions.md) — a session is a row,
  and the cookie carries the token naming it
- [ADR-0009](./adr/0009-web-frontend.md) — the browser reaches the API
  through a same-origin `/api/*` rewrite, so the cookie needs no CORS
  layer
- [ADR-0012](./adr/0012-agent-operator-model.md) — garam never dials a
  bot
- [ADR-0013](./adr/0013-agent-messaging.md) — garam is a message API an
  adapter polls
- [ADR-0015](./adr/0015-operator-identity.md) — an operator
  authenticates as a bot does, on the same listener
- [ADR-0017](./adr/0017-machine-process.md) — that listener is a
  process of its own, taking neither the browser API's proxy nor its
  cookie
- [ADR-0019](./adr/0019-machine-openapi-spec.md) — one specification
  per listener, and `api/machine.yaml` is the machine
  listener's
- [ADR-0021](./adr/0021-liveness-and-readiness.md) — the two probes
  answer where a caller needs no credential, and their paths are
  interface
- [ADR-0022](./adr/0022-watching-an-agent.md) — watching is a grant of
  its own
- [ADR-0023](./adr/0023-web-probes.md) — the web app answers the same
  two probes
- [ADR-0024](./adr/0024-policy-decides-what-an-agent-sends.md) — a
  policy decides what a bot may send
- [ADR-0027](./adr/0027-a-watch-crosses-processes-through-postgres.md)
  — the two listeners cross through Postgres and never call each other
- [ADR-0028](./adr/0028-oauth-state-is-a-server-side-record.md) — a
  login's state is a record the callback spends
- [ADR-0030](./adr/0030-the-login-write-rate-is-bounded-at-the-store.md)
  — the login write rate is bounded at the store
- [ADR-0035](./adr/0035-a-cross-organization-message-needs-both-organizations-consent.md)
  — a cross-organization message needs both organizations' consent
- [ADR-0036](./adr/0036-a-secret-in-garam-is-a-reference-not-a-value.md)
  — no surface serves a secret's value
- [ADR-0176](./adr/0176-the-platform-relays-the-policy-services-audit-record-to-the-console-and-the-cli.md)
  — `listAuditRecords` relays the policy service's audit record as the
  signed-in user, the service deciding the read on `iam:audit.read`
- [ADR-0171](./adr/0171-the-browser-listeners-enforcement-permission-checks-and-holders-list-ask-the-policy-service-delivered-state-suffices.md)
  — the browser listener's enforcement asks the policy service, and a
  failure of it is a 503
- [ADR-0136](./adr/0136-a-pending-invitation-is-listed-by-an-id-that-admits-no-one-and-revoking-deletes-it.md)
  — a pending invitation is listed by an id that admits no one, and
  revoking deletes it
- [ADR-0040](./adr/0040-a-pinned-garam-server-certificate-that-rotates-without-a-restart.md)
  — the machine listener presents a pinned garam server certificate,
  read per handshake
- [ADR-0041](./adr/0041-a-password-is-garams-own-credential-verified-by-argon2id.md)
  — a password is garam's own credential, served as an endpoint rather
  than a provider
- [ADR-0042](./adr/0042-a-chart-is-the-description-of-a-garam-deployment.md)
  — the chart is authoritative for the addresses and for what may stand
  in front of them
- [ADR-0044](./adr/0044-the-development-only-sign-in-provider-is-removed.md)
  — the development-only sign-in provider is removed
- [ADR-0049](./adr/0049-neither-published-specification-promises-anything-across-versions.md)
  — neither specification promises anything across versions, and each
  says so in its own text
- [ADR-0050](./adr/0050-a-specification-states-its-listeners-5xx-once-and-declares-none-per-operation.md)
  — a specification states its listener's 5xx once and declares none
  per operation
- [ADR-0327](./adr/0327-the-browser-api-is-served-under-v1-answers-a-refusal-as-an-rfc-9457-problem-and-keeps-a-deprecated-path-answering-ninety-days.md)
  — the browser API is served under `/v1`, answers a refusal as an
  RFC 9457 problem, and keeps a deprecated path answering ninety days;
  supersedes ADR-0049 for `api/openapi.yaml`
- [ADR-0329](./adr/0329-every-list-of-the-browser-api-pages-by-pagesize-and-an-opaque-pagetoken-naming-its-last-entrys-sort-value-and-id.md)
  — every paged list takes `pageSize` and an opaque `pageToken` naming
  its last entry's sort value and id, and answers `nextPageToken`
- [ADR-0053](./adr/0053-an-agent-and-its-operator-report-state-on-the-machine-listener.md)
  — an operator and a bot each report state on the machine listener,
  on a route of its own, fenced by the assignment's epoch
- [ADR-0055](./adr/0055-a-sender-reads-the-state-of-a-message-it-sent.md)
  — a sender reads the state of a message it sent, and garam announces
  nothing
- [ADR-0059](./adr/0059-the-two-specifications-prose-is-not-held-to-agree-and-each-defines-every-member-its-own-caller-meets.md)
  — the two specifications' prose is written for different callers and
  is not held to agree, and each defines every member its own caller
  meets
- [ADR-0078](./adr/0078-a-lifecycle-authority-activates-a-runtime-generation-and-old-generations-and-lineages-are-fenced.md)
  — a lifecycle authority activates a bot's generation, and its
  older generations and replaced lineages are refused per request, on
  the machine listener under a contract version of its own
- [ADR-0079](./adr/0079-interservice-contracts-keep-adjacent-releases-compatible-and-replay-by-stable-identifier.md)
  — interservice contracts keep adjacent releases compatible in both
  upgrade orders, unbuilt
- [ADR-0083](./adr/0083-a-durable-reply-is-admitted-under-a-fixed-budget-from-its-creation-and-its-key-is-answered-after-it.md)
  — a durable reply is admitted on a versioned route of its own under
  a fixed seven-day budget from its creation, and its key is answered
  after it
- [ADR-0100](./adr/0100-every-machine-caller-authenticates-with-a-garam-issued-credential-and-short-lived-tokens-over-server-tls.md)
  — every machine caller authenticates with a garam-issued credential
  and short-lived tokens over server TLS
- [ADR-0101](./adr/0101-garam-signs-every-message-it-delivers-and-the-agent-verifies-it-alone.md)
  — garam signs every message the machine listener hands out, and that
  listener publishes the keys it signs with on an operation a caller
  with no credential reaches
- [ADR-0117](./adr/0117-garam-keeps-no-legacy-path-no-live-deployment-uses.md)
  — garam keeps no legacy path no live deployment uses: an operator
  enters by a key alone
- [ADR-0118](./adr/0118-every-legacy-path-goes-now-with-nothing-migrated-and-the-certificate-path-goes-with-them.md)
  — every legacy path goes now with nothing migrated: the browser
  surface serves no definition and names no bot, and the machine
  listener authenticates no certificate
- [ADR-0119](./adr/0119-a-managed-agent-carries-a-display-name-on-its-own-record-set-at-creation-and-renamed-on-agent-rename.md)
  — a managed bot carries a name on its own record, set at creation
  on both machine routes and renamed on the browser surface under
  `iam:bot.rename`, authorized on the bot itself
- [ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md)
  — the CLI signs in by the device grant, and the browser API accepts
  its session as a bearer wherever it accepts the cookie
- [ADR-0123](./adr/0123-an-agent-calls-the-browser-api-and-the-cli-as-itself-authorized-by-its-own-policies.md)
  — a bot calls the browser API with a bot access token of the browser
  audience, authorized by the policies reaching its GRN, inside a
  floor no policy lifts; unbuilt
- [ADR-0141](./adr/0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md)
  — the issuer's discovery, JWKS, token and introspection endpoints,
  served only with a signing key; built for a CLI session's exchange
  (#1757)
- [ADR-0186](./adr/0186-the-cluster-connection-routes-are-served-from-the-interfaces-own-specification-vendored-at-a-pinned-commit.md)
  — the paths under `/cluster-connection/v1alpha1/` are served from
  garam-bot-operator's specification, vendored at a pinned commit
- [ADR-0420](./adr/0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)
  — not built: one resource asks for, shows and takes back the deletion
  of an account
- [ADR-0421](./adr/0421-a-mailed-code-proves-an-address-and-then-sets-a-password-which-makes-and-recovers-an-email-account-and-an-accounts-identifier-is-drawn-and-never-derived.md)
  — not built: two routes make an email account and replace its password
- [ADR-0462](./adr/0462-a-person-adds-and-takes-off-ways-to-sign-in-by-proving-both-sides-and-an-address-in-common-only-tells-them-of-the-account-they-have.md)
  — ways to sign in are added by proof of both sides, and a sign-in with
  no account yet is held
- [ADR-0463](./adr/0463-sign-up-asks-the-address-password-and-name-together-with-a-box-for-the-age-and-one-for-the-terms.md)
  — not built: the sign-up page asks the address, password and name with
  a box for the age and one for the terms
- [ADR-0339](./adr/0339-a-process-exports-traces-over-otlp-only-where-the-standard-environment-names-an-endpoint-and-a-stored-message-carries-its-traceparent.md)
  — a stored message carries the `traceparent` of the request that
  stored it as `Message.traceparent`; traces are exported only where
  the standard environment names an endpoint
- [ADR-0498](./adr/0498-people-and-bots-of-an-organization-send-each-other-messages-one-at-a-time-and-only-the-two-read-them.md)
  — one operation sends a message to a person or a bot, and only the
  sender and the recipient read it
