# Bots

What garam-server holds for the bots an organization places on an
app's instance, as the units here meet it: the declarations a connector
long-polls and applies, the report it sends back, a bot's availability,
and the tokens a connector exchanges for the bots placed on its
instance, each keyed by the instance's GRN
([ADR-0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md)
decision 10). The instance itself, its registration, its keys and its
last contact are the app system's ([apps.md](./apps.md)); a connected
cluster is one such instance ([clusters.md](./clusters.md)).

Three specifications are authoritative for the wire, and this document
states only what a client here relies on of them:

- `bot/api/cluster-connection/v1alpha1/openapi.yaml`, interface 4, for
  what a connector calls (`watchDeclarations`, `report`) and the
  conformance suite beside it;
- `api/openapi.yaml`, tags `instance` and `bot`, for what a person's
  client calls (the declarations, the kept report, a bot's
  availability, its workspace start and its notices);
- `api/machine.yaml` for the token exchange and a bot's own calls.

How garam-server stores, wakes and judges these is garam-server's
`bots.md`.

## Current decisions

- **A personal bot runs on its owner's PC alone, and a declaration on a
  cluster is an organization's**
  ([ADR-0323](./adr/0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md),
  [ADR-0325](./adr/0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md)).
  No route places a declaration for a person, and every declaration is
  on an organization's instance.
- **Decided, not built: a bot's engine is what its declaration names**
  ([ADR-0445](./adr/0445-a-bots-engine-is-what-its-declaration-names-and-a-new-bots-default-is-the-servers-setting.md)):
  `claude-code` where it names none, for good. A new bot that names none
  is written with the server's default, which `listModelRoutes` answers
  as `defaultEngine`, only where its cluster reports that it runs that
  engine for the bot's account and model, and with `claude-code` where
  not. The form and the bot's page say why, and nothing moves a bot
  later but its own engine field
  ([ADR-0526](./adr/0526-a-new-clusters-bot-takes-the-default-engine-only-where-its-cluster-runs-it-and-garam-says-which-engine-takes-skills.md)).
  Engine names are open.
- **Decided, not built: garam says of each declared bot whether it takes
  skills**, `available`, `unavailable` with the reason, or `unknown`, and
  the window that gives a skill greys the second alone (ADR-0526).
- **Decided, not built: a turn carries the note of a card apart from
  what the person wrote, and a bot reads once what was said before** in
  the conversation of the turn in its hand, as where it was moved to
  another engine (ADR-0526).
- **Decided, not built: a bot manages other bots by switches on its
  profile**
  ([ADR-0393](./adr/0393-what-a-bot-may-do-to-other-bots-is-switches-on-its-profile-off-at-first-done-without-asking-where-on-and-never-past-what-the-bot-and-its-owner-hold.md)):
  make, change, start and stop, give connectors and secrets, change
  permissions, delete, and manage bots with more rights. All are off at
  first, and one that is on is done without asking. A bot never acts on
  itself, gives nothing it does not hold, and changes no bot that holds
  more unless the last is on. Only a person who could do the same chats
  with it or gives it a task, and a task whose page anybody else changes
  is held for it until such a person confirms it. For a bot on a cluster
  garam keeps the switches, asks of the owner and the bot, and records
  each change (garam-server ADR-0392); the tools are its connector's.
- **Decided, not built: a bot manages its organization as a person
  does**
  ([ADR-0480](./adr/0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)).
  What it is permitted it does without asking, reading and changing
  alike, and there is no switch or press. A registered bot is bounded by
  its owner's rights, and one the organization declared on a cluster by
  what it was given and by the rights of who asked it, for a read as for
  a change. A cluster's bot is let in when ADR-0450's rules are built
  there. A new bot manages nothing. A refusal goes on to a request for
  the right in the Inbox, and after 30 changes in an hour the owner, or
  who asked an organization's bot, is asked once whether it goes on.
  Nobody, person or bot, gives a right they do not hold or loosens a
  guardrail that is on them. Only the owner, a person, deletes the
  organization or hands it over, downloads the company's data or lets
  garam's staff read any of it
  ([ADR-0484](./adr/0484-an-owner-downloads-what-the-company-made-together-after-signing-in-again-and-garams-staff-read-only-what-a-company-allowed-for-a-few-days.md)).
  A secret an operation issues is fetched
  by a person. Each change stands in the access records beside people's,
  with whose bot it was, and is undone there by who may do that.
  What it does to other bots stays by the switches above.
- **Decided, not built: a bot of an organization is called from Slack**
  ([ADR-0485](./adr/0485-garams-own-slack-app-lets-a-linked-member-call-a-bot-from-a-channel-as-given-work-everybody-elses-words-stay-outside-words-and-what-was-read-goes-within-three-days.md)),
  by garam's own Slack app, in the channels it was given. The call of a
  member who linked their Slack account is given work of that member.
  Anybody else's starts nothing until who may configure the bot lets it
  answer them, and then a restricted task. Its answer and its posts
  follow the connector's value, and what it read goes within 3 days. A
  private channel is given to a bot by somebody who is in it, and its
  name is shown to nobody else. The link, the channels and the kind
  `slack` of a run and of an Inbox row are in the contract
  ([api-surface.md](./api-surface.md) §The surfaces).
- **Decided, not built: every member sees what the organization's bots
  finished and what waits**
  ([ADR-0490](./adr/0490-every-member-sees-how-much-the-organizations-bots-finished-and-that-one-waits-for-a-person-and-what-a-task-is-stays-with-who-is-in-it.md)):
  each bot with its state and how many tasks it finished in 30 days, and
  that a task of one waits for a person or was finished, and when. What
  the task is stays with who is in it, an administrator among everybody
  else. The reads are in the contract and garam-server serves none of
  them yet.
- **Decided, not built: every bot shows which AI runs it and where**
  ([ADR-0394](./adr/0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md) decision 19):
  the model, and this PC or an organization's cluster. A cluster's is
  read from the declaration; a PC's is what the PC reports, which no
  screen says
  ([ADR-0412](./adr/0412-a-screen-says-the-model-a-bot-runs-on-alone-and-not-that-its-pc-reported-it.md)).
- **An organization keeps a seat for a member's bot**, in the contract
  and not served yet
  ([ADR-0394](./adr/0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)):
  the seat has a name, a job, teams and instructions, and either side
  starts. `askForBotSeat` asks a member and `applyForBotSeat` offers a
  bot, both sides agree to one version of the terms, and only the
  member's `acceptBotSeat` on one PC puts a bot in it. A bot leaves and
  the seat stays, with its address and tasks. The next one is given the
  mail that waited while the seat was empty, and none that the last bot
  received, and it has the rights an administrator confirms. The memory
  of a bot is its owner's alone. Members write to the bot and do not
  chat with it. The registration operations are deprecated for it and
  answer until the apps with the seats' screens are out.
- **Decided, not built: a bot has contacts and finds the rest**
  ([ADR-0396](./adr/0396-each-bot-has-contacts-that-are-its-teams-members-and-the-other-teams-addresses-the-rest-is-searched-and-a-team-is-written-to-at-an-address-that-outlives-who-answers.md)):
  by itself it sees the members of its teams and the addresses of the
  teams above, beneath and beside them, and it searches for anyone else
  by name or by work. A team is written to at its GRN, which a move does
  not change, and its named contact receives, or the nearest team's
  above it, or the organization's administrators. A member's bot is
  written to at its seat's address, which outlives the bot. garam-server
  ADR-0394 decides what is shown and keeps the mail.
- **Decided, not built: a person has a personal bot of theirs do a task
  of an organization**
  ([ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)).
  The person stays the assignee and picks the bot, which starts at once
  or when its PC is on. It acts within what the person may do, on that
  task alone, until it is done or let go of. The organization sees its
  name and its owner on what it wrote. It keeps its role, instructions
  and skills and uses no memory. An organization can refuse this in its
  settings or by a policy.
  An errand goes with the task and not with a page: it reaches the pages
  the task links and those under them, and the task's own words count as
  read
  ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
  decision 18). The PC reads and moves the task by the task routes with
  the run's token, and garam holds the run to that reach.
- **An organization gives its bots skills**
  ([ADR-0429](./adr/0429-an-organizations-skill-is-a-cowork-page-whose-text-reaches-its-bots-only-as-an-administrator-applied-it-and-a-seats-bot-only-as-its-owner-accepted-it.md)).
  A skill is a Cowork page. An administrator applies a version of its
  text to every bot or to teams, and bots are given that version and
  never the page. A bot reads its skills through `hub`, at garam, each
  time, so nothing is installed and no Pod is replaced. A seat's bot is
  given a version after its owner accepted it, and a personal bot none.
  `hub` serves `list_skills` and `read_skill`, from `bot/api/hubtool`,
  and the instructions of a bot served them say to look. The desktop
  draws the organization's skills, a skill's page and the owner's
  accepting. **Decided, not built:** garam-server answers none of the
  routes, which the tools tell apart from having no skill, and the web
  draws none of it.
- **A personal bot has the skills its owner gives it, through the same
  two tools**
  ([ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)).
  They are kept on the owner's PC, are text alone, and each is answered
  with who it is from. garam checks none of them. **Decided, not
  built:** the screens that write and give them and say so, taking one
  from a file, from garam's list of public texts or from GitHub.
- **A bot asks in a chat with a card**
  ([ADR-0432](./adr/0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)).
  One tool, `ask_in_chat`, asks, and a held send is drawn as a card too.
  garam looks up what a press does, and never reads it from the card's
  words. The person's press is the answer, and the bot goes on in that
  chat at once, whichever engine and place it runs on. The rules of a
  card are `lib/card/` and the words of the tool `bot/api/hubtool/`. A
  bot of the owner's asks on its PC for a choice, a contact, a skill or
  a connector, and a registered one for a choice or a contact. A bot on
  a cluster asks for a choice or a contact by `askInBotChat`, which
  finds the chat and the person from the turn the bot is working on;
  outside a chat turn nobody is asked, and it is told to say it in the
  task or the mail instead. **Decided, not built:** a card that offers a
  cluster bot a skill, or offers an organization's skill.
- **garam has one skill of its own**
  ([ADR-0433](./adr/0433-garams-own-skill-is-one-text-hub-serves-and-says-only-when-to-use-what.md)),
  served by `hub` with its version: `bot/api/hubtool/garam.md`, at most
  4 KiB. It says when to use a chat, a mail, a task, a page or a card,
  and holds no rule that must not be broken. Every bot `hub` lists
  skills to reads one line of it in the server's instructions, lists it
  last under the ID `garam` and reads it with `read_skill`, which asks
  no store or server. **Decided, not built: the measurement that says
  whether it is kept** (decision 6).
- **Decided, built in part: a bot of an organization may have an email
  address on a domain the organization connected**
  ([ADR-0482](./adr/0482-a-bot-may-have-an-address-on-its-organizations-own-email-domain-what-comes-to-it-is-outside-words-and-what-it-sends-goes-at-once-or-by-a-persons-press.md)),
  off until a person who may configure the bot turns it on.
  - The organization connects a name such as `agents.company.com` in the
    console, by a value in its DNS that garam looks at every hour. A
    domain that is lost stops, and another organization that proves it
    begins with nothing. garam lends no domain. An address in use
    already is given to a bot by forwarding, and answered as. It is the
    organization's, and can go to another bot. One garam made for a bot
    goes to no other.
  - One person is responsible for a bot's email, a registered bot's
    owner or a member named for a cluster's bot. They press what waits.
    They read it, with those added by name, and nobody by their role. A
    bot reads its email only for them.
  - An email is outside words. It is a row of the bot's Inbox and of
    that person's, and starts work only by an automation on new email,
    which is theirs alone, as a restricted task for each thread. Beside
    its own thread that task reads the pages they picked by hand.
  - The sender is known only by a signature of their own domain that
    garam checked. A send goes at once ("always allow", the first value)
    or by the press ("always ask"). In work that began in outside words,
    one to anybody but a known sender, one whose reply address differs
    and one with an attachment always wait. In a person's own work that
    read an email, one to an address they did not write waits.
    `iam:email.send` and `iam:email.read` say who may, and a guardrail
    wins over either value. `iam:email-domain.manage` connects a domain.
  - Email is the organization's. It stays, read by nobody, where its
    bot's registration ends or a member leaves, until somebody is named
    or it is deleted.
  - What a bot, an organization and the deployment send in 24 hours is
    limited, and what comes by the hour. garam stops one organization
    whose email comes back or is reported. How it is received, kept and
    sent is garam-server's `agent-email.md`.
  - **Built: the settings of a registered bot's email in the desktop
    app**, a line below its connectors. Who may configure the bot turns
    it on with a name on a connected domain, chooses between the two
    values and names who else reads it, by their own session. Anybody
    else sees what is set. The line is not there for a bot with no
    active registration or on a server that has no email.
  - **Built: the bot's tools**, the same on a PC and on a cluster: it
    lists its threads, reads one, reads an attachment that is text,
    sends and answers. A bot whose email is off has none of them. Work
    that began by itself reads no email: on a PC each of the tools is
    refused there, and on a cluster garam-server gives it none of the
    email and has what it sends wait for a person. A bot of a PC with no
    sandbox is refused the reads alone. It names the address it sends
    from by an ID garam gave it, and an answer goes to the address the
    email came from. Where a send waits, the bot is told who is asked
    and why, and ends its turn. garam-server does not yet answer
    a bot's token an attachment that came, nor take a send that answers
    an email: both are needed before the first bot's email is turned on.
  - **Built: a thread of a bot's email in the desktop app's Inbox**, one
    row and one pane, read by the person's own session. Emails stand in
    the order of time as text alone: no HTML, nothing fetched, and a mark
    for each character that is not seen. A sender from outside says
    "Outside" and their whole address, with its ASCII form. What the bot
    asks to send is shown whole, as it goes, with why it waits. Who
    answers for the email allows or denies it, and picks the address
    where the sender's reply address differs; anybody else who reads it
    is told who that is and presses nothing. An attachment is saved
    where the person chooses, and is never opened.
  - **Decided, not built: work that begins on new email.**
- **A bot of an organization uses the organization's connections as
  tools, on a PC and on a cluster alike**
  ([ADR-0483](./adr/0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)).
  The organization's list says which bots
  may have one, and the bot's settings whether it does and whether it
  asks first. An ask goes to the bot's owner, or to the member named
  under "Asks go to". garam-server makes each call and keeps the token.
  A connection with no MCP server is used from the shell, and cannot ask.
  What a service answers is outside words: the bot keeps its tools, and a
  task it writes after starts another bot once a person confirmed it.
- **Decided, not built: a bot is online, working or offline**, by what
  runs it: a PC for its bots, a process for a cluster's. That tells a
  change and a sign of life, and without the sign the bot is offline
  after 90 seconds (ADR-0398 decisions 4 to 6, garam-server ADR-0395).
- **No plan and no limit counted in bot run time**
  ([ADR-0326](./adr/0326-garam-has-no-plan-or-limit-counted-in-bot-run-time.md)).
  No bot-hour is counted and no run-time limit, plan's cap or machine
  size of a plan is kept (#2997). The notices of an egress stop and of
  a full disk stay.
- **Placing a declaration is `iam:bot.place` on the target instance**,
  held by the owner and the administrator (ADR-0192 decision 10,
  superseding ADR-0187 decision 1), and reading the declarations and
  the report is `iam:instance.read` on the installation.
  `iam:cluster.declare` is withdrawn without a mapping: a grant of it
  lapses, and the organization writes it again as `iam:bot.place`.
- **Only an instance whose installation hosts bots is a target or an
  actor** (ADR-0192 decision 10). A declaration write on another
  instance is answered 403, and a bot-token exchange whose actor's
  installation does not host bots 400 `invalid_request`, whatever a
  permit grants. Reads, the long poll and the report are not gated.
  The owner grants bot hosting ([apps.md](./apps.md) §Current
  decisions, bot hosting).
- **A withdrawal of bot hosting stops what comes next, not what is
  placed.** The tokens minted for the installation's instances stop
  working; the declarations already placed stay until the organization
  tombstones them, so the connector goes on reading and applying them
  and its reports are kept, while a write placing or changing one is
  answered 403 and an exchange for a bot's token 400
  `invalid_request`.
- **An organization places declarations on an instance, and its
  connector long-polls them**
  ([ADR-0187](./adr/0187-a-declaration-placed-on-a-cluster-is-written-under-iam-cluster-declare-into-a-log-per-record-the-connector-long-polls.md)).
  The browser routes are `listInstanceDeclarations`,
  `createInstanceDeclaration` (garam-server draws the identifier),
  `getInstanceDeclaration`, `putInstanceDeclaration` (a new identifier,
  or the next generation of a live one) and
  `deleteInstanceDeclaration`, which tombstones, each under the
  instance's path. Each write is the next generation, and a tombstone
  is a delete at the next generation carrying the identifier alone.
  Deleting the instance, or the installation it is an instance of,
  takes its declarations with it.
- **A declared object is refused at the write unless the connector
  would admit it.** Interface 1's own parser, `manifest.Parse` in
  `bot/api/declaration/v1alpha1/manifest`, is the check, so an unknown
  field, an image (DECL-9) and a secret named other than as
  `<secret-name>/<key>` (DECL-8) are refused, as are an object with no
  namespace and one over 64 KiB; the refusal is 422 naming the field.
  Only DECL-7's members are kept.
  - Two live declarations of an instance never name one object, and a
    declaration of a kind, namespace and name the instance's kept
    report shows held by a cluster-owned object is refused 409. That
    refusal is a courtesy: the connector's `conflict` is what holds
    ([ADR-0188](./adr/0188-garam-keeps-a-connected-clusters-latest-report-as-untrusted-display-data-and-its-last-contact-from-its-token.md)
    decision 6).
- **An identifier names one declaration, once, across every
  instance.** It is 1 to 128 letters, digits, `.`, `_` or `-`, and one
  garam-server draws is `decl-` and sixteen hex digits. A tombstoned
  declaration's identifier is refused 409, as is one placed on another
  instance, even after that instance and its organization are gone.
- **The connector reads the declarations by a long poll in write
  order** (`watchDeclarations`):
  - with no cursor it answers the full set of live declarations as
    applies, paged, then the log cursor at the position the set began
    at;
  - after a cursor it answers the changes in write order, a hundred to
    a page with `more` where more remain;
  - an empty page is held up to `wait` seconds, fifty unless asked,
    and answered as soon as a write lands; a full set is answered at
    once.

  Cursors are `c.<n>` and `f.<base>.<sent>` and are opaque to a
  connector. Each instance's polls are bounded, 300 a minute, and past
  it answered 429 `throttled`. An instance deleted while a poll is held
  is answered 401.
- **A change is kept 30 days** (DECL-6). A cursor older than what is
  kept is answered 410 `cursor_expired`, and the connector starts again
  from the full set, which is never purged.
- **An instance's latest report is kept as untrusted display data**
  (ADR-0188). `report` answers 204 and replaces the kept report only
  with one observed later. Outcomes and objects naming an identifier no
  declaration of the instance holds, and garam-owned objects whose
  marker names another instance, are dropped. A Secret, a ConfigMap or
  any kind not declared is refused 400 `invalid_request`, and a body
  over 4 MiB 413 `report_too_large`; each instance's reports are
  bounded, 120 a minute. `getInstanceReport` answers the kept report
  under `iam:instance.read` with the instance's last contact, as two
  reads that may come from different moments; both are display data.
- **A bot's availability is judged from its place's report by
  garam-server's clock** (ADR-0197). It reads one Bot condition,
  `Available`, and `connector.contactInterval`, and answers `Unknown`
  with the reason `PlaceUnreachable`, `ReportStale` or `NotReported`
  before the reported condition, in REP-11's order.
  `getBotAvailability` is a long poll over the judgement's version,
  read by a person with `iam:bot.read` on the organization in
  `api/openapi.yaml` and by a bot of the organization in
  `api/machine.yaml`; a bot as caller is not built (#2137).
- **A workspace the place stopped on its own runs again on a word in
  the Bot's spec.** `startBotWorkspace` (`POST
  /orgs/{org}/bots/{bot}/start`) writes the time into the Bot
  declaration's `spec.workspaceStart` as its next generation, for a
  person who reads the bot with `iam:bot.read` and may place it with
  `iam:bot.place` on its instance, and only while the bot is judged
  for a stop its place made (`EgressLimit`), or for a Machine its
  manager stopped because it filled its disk (`DiskFull`, #2941); any other judgement is answered 409. A write of the same Bot
  that names no `workspaceStart` keeps the one it held, so a client
  that writes the Bot whole does not undo the word. The place starts
  the workspace once, where the word is later than the stop (bot ADR
  0093, interface 1 START-1, interface 7 WS-1).
- **A bot is stopped and started again by two times in its spec.**
  `stopBotWorkspace` (`POST /orgs/{org}/bots/{bot}/stop`) writes the
  time into `spec.workspaceStop` under the rights of
  `startBotWorkspace`, which writes a later `spec.workspaceStart` and
  so runs the bot again. The bot is stopped while its stop is not
  before its start (bot ADR 0154, interface 1 PAUSE-1), and its
  availability is then `False` with the reason `Paused`, which is no
  fault. Its workspace's files are kept, and messages wait for it. A
  place whose definitions are of a release before 0.20.0 is answered
  409 `cluster_update_needed`, and the bot runs on.
- **A placed bot's token is minted by an RFC 8693 exchange** at the
  machine listener's token endpoint (`exchangeClientAssertion`), with
  the connector's token as the actor, for a bot a live `Bot`
  declaration places on the actor's instance (#2049). Each instance's
  exchanges are bounded, and a withdrawn instance key takes the bot
  tokens minted under it
  ([ADR-0189](./adr/0189-a-bot-garam-declares-is-an-iam-principal-whose-connector-exchanges-for-its-token-and-one-cedar-policy-decides-what-it-may-do.md)
  decision 2, [machine-identity.md](./machine-identity.md) §A declared
  bot's token, [bot-records.md](./bot-records.md) §A bot garam declares).
- **A bot's token is bound to its process's key.** The exchange
  verifies the DPoP proof the bot's process signed and keeps its key's
  thumbprint as the token's `cnf.jkt`
  ([ADR-0191](./adr/0191-every-token-garam-issues-to-a-bots-process-is-bound-to-that-processs-key-by-dpop.md)).
- **A bot's token is exchanged for an app's service token**, the one
  unbound token of a bot, for a deployment the live declaration's
  `permissions.services` names by app slug and audience, with no branch
  for any app
  ([ADR-0209](./adr/0209-a-bots-token-for-an-apps-deployment-is-an-unbound-jwt-of-garams-issuer.md),
  [machine-identity.md](./machine-identity.md) §A declared bot's
  token).
- **A declared bot and a bot record are one resource**, under one
  identifier space and one `iam:bot.read`
  ([ADR-0203](./adr/0203-the-agent-to-bot-rename-rewrites-stored-grns-and-keeps-old-names-only-where-another-repository-reads-them.md)).
- **A screen reads, and declares nothing.** An instance's page lists
  the bots declared on it, each with one state from
  `getBotAvailability` and the report's outcome for it
  ([ui-words.md](./ui-words.md) §Bot state); declaring stays the
  CLI's.
- **Each stop of a bot's workspace is kept as a notice to its
  organization.** A bot whose `Available` condition turns `EgressLimit`
  (interface 1 STA-2, release 0.11.0) or `DiskFull` (release 0.12.0)
  is noted once for each change into it (#2902, #2747), and
  `getBotUsage` answers the month's notices. No default cluster
  exists to stop one ([ADR-0350](./adr/0350-garam-ships-no-default-bot-cluster-and-no-connector-module.md)).
- **A bot declared on a cluster works tasks** by the ten task tools
  below, served as the controller-mode tool `hub` to every bot a
  connected cluster's connector applied, declared or not
  ([ADR-0386](./adr/0386-every-bot-of-a-connected-cluster-is-served-hub-declared-or-not-and-garam-tells-every-bot-who-it-is.md)).
  The same entry serves it `send_mail`, `send_chat`, `list_inbox` and
  `read_mail`, `list_contacts`, `find_contacts`, `list_skills`,
  `read_skill` and `ask_in_chat`, which garam answers
  ([ADR-0396](./adr/0396-each-bot-has-contacts-that-are-its-teams-members-and-the-other-teams-addresses-the-rest-is-searched-and-a-team-is-written-to-at-an-address-that-outlives-who-answers.md)),
  the twelve tools of the Cowork and its memory, and those
  for comments and notices, with the names, schemas and words a
  registered bot of a PC has, all from `bot/api/hubtool`
  ([ADR-0389](./adr/0389-a-bot-on-a-cluster-sends-reads-and-writes-by-the-hub-tools-a-registered-bot-of-a-pc-has-from-one-package-of-bot-api.md)).
  Mail to a bot goes by the registered bots' mail, or its seat's, and
  starts nothing. It is delivered at least once: the connector takes what
  a bot read at the bot's next call (bot ADR 0148). Mail to a team goes to its address, and the bot is
  told where somebody outside that team may read it. `list_inbox` shows
  beside the bot's own mail what waits for a team it receives for, and
  who holds it; reading it takes nothing, and `send_mail` with `replyTo`
  takes it and answers in the team's name. A team's answer is the bot's
  own mail.
  A declared tool of that name with its own server is not reached there,
  and no Pod is replaced for it: a running bot takes it up when its
  Pod is next made. Its connector serves them with a delegated token
  bound to the connector's key, and the workspace holds a ten-minute
  tool token the place's tool proxy relays; it is bound by IAM and by
  thirty an hour of all that reaches someone, with no hold
  ([ADR-0383](./adr/0383-a-bot-declared-on-a-cluster-works-tasks-through-its-places-connector-which-holds-its-garam-token-and-gives-the-workspace-a-tool-token.md)).
  garam's rule that admits such a bot is not built (garam-server#166).
- **Every bot is told who it is** as the instructions of its `hub` MCP
  server: name, role, organization, owner, where it runs, its garam
  tools, and that it makes no bot. `bot/api/tasktool` words it, a
  cluster's connector and a PC's desktop give it, and it is apart from
  the bot's own instructions
  ([ADR-0386](./adr/0386-every-bot-of-a-connected-cluster-is-served-hub-declared-or-not-and-garam-tells-every-bot-who-it-is.md)).
- **A bot works in Cowork through twenty-two hub tools**, a bot of the
  owner's in the personal Cowork on its PC as a participant, a bot
  registered with an organization in that organization's Cowork as
  itself, with a delegated token of its own
  ([ADR-0295](./adr/0295-a-bot-finds-acts-wakes-and-remembers-in-cowork-through-typed-tools.md)):

  | Kind | Tool | What it does |
  |------|------|--------------|
  | Find | `find_in_cowork` | searches under a drawer, or lists what it holds, as markdown links |
  | Find | `read_node` | reads a node as markdown with its body quoted, its properties, links, backlinks and a drawer's nodes; `follow` adds the first linked and linking bodies |
  | Act | `create_page` | makes a page |
  | Act | `edit_node` | changes any node's body, merged over the version read, and properties |
  | Act | `schedule_meeting` | makes a schedule node with its start, end and attendees; without a start, a date field with a time of day is its start |
  | Act | `write_meeting_notes` | adds to a meeting's `## Notes` |
  | Act | `post_in_room` | adds a line mentioning the bot to a chat room |
  | Memory | `recall` | searches or lists the bot's own memory drawer |
  | Memory | `read_memory` | reads one of its nodes |
  | Memory | `remember` | keeps a page or a drawer there |
  | Memory | `revise_memory` | rewrites one |
  | Memory | `forget` | deletes one for good |
  | Task | `list_tasks` | lists the open tasks that name the bot, or the done ones |
  | Task | `read_task` | reads one with its text, questions, comments, links, what happened to it and the moves the bot may make |
  | Task | `give_task` | gives a new task or one that is there to someone, `me` for the bot, with a body and links, and a question where one is asked |
  | Task | `take_task` | takes one up |
  | Task | `update_task` | says how it goes, or that it waits on something outside |
  | Task | `ask_about_task` | asks a question the task waits on, of who asked for it or of someone named |
  | Task | `answer_task` | answers a question that is the bot's to answer, by a button or in words |
  | Task | `return_task` | gives one back with the reason |
  | Task | `finish_task` | marks one done |
  | Task | `comment_on_task` | comments on one, mentioning someone in it |

  The task tools are the base's
  ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
  decision 24): a task is no page, on the PC a sealed record and in an
  organization a row the task routes hold, taking `iam:task.read` and
  `iam:task.write`. `list_inbox` answers the rows of the bot's Inbox
  under `notices` beside its mail, and `mark_notices_read` marks them,
  whether the bot's Cowork is on or off.

  The task tools are `bot/api/tasktool`'s, the same at every place that
  serves them. Each write names the task's last move as the bot read
  it, and what others wrote is quoted under `material`
  ([ADR-0377](./adr/0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
  decisions 5 and 13). A question to whom a task already names, a note,
  a return and an answer are replies and reach nobody new; how a place
  holds what does is its own, and it says so in the tools' descriptions.

  In an organization's Cowork the tools call the `cowork` routes of
  `api/openapi.yaml` with the registered bot's delegated token: the list,
  read, create, change, search and tree routes, `listCoworkBacklinks`
  for the nodes that link a node, and the memory routes
  (`listCoworkMemory`, `rememberCowork`, `getCoworkMemory`,
  `changeCoworkMemory`, `forgetCoworkMemory`) over `.memory/<bot
  slug>`, written by the bot alone and read by it and its owner. A body
  links `[name](node:<id>)` and mentions `[@name](person:<GRN>)`; no
  mention and no task wakes a bot, and a meeting wakes whom it names
  when it starts. What starts one by itself is
  built on a person's PC alone (§What starts a bot of an organization).
  The PC's side is [desktop-hub.md](./desktop-hub.md)
  §Connectors, automations and documents.

## What starts a bot of an organization

**Decided, built in part**
([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)).

A bot on a person's PC starts on the work of its Inbox, a message of a
bot aside, as [desktop-hub.md](./desktop-hub.md) §A bot's token says.
A cluster's bot does not yet, and no bot of an organization starts by a
message, an automation or a wait.

- **Given work** is what an active person or bot of the bot's own
  organization did, in a row of its Inbox: a task given or returned, the
  end of one it gave, an answer, a comment that calls it, a message of a
  bot. It starts the bot with one line, in a conversation of its own for
  each piece of work, with the tools the organization gave the bot.
  Another person's word on the same thing begins a new conversation.
- At garam such a run may do what the bot's owner, the bot and who asked
  may all do, for a document as for a member's role. garam reads who
  asked from the work, the people behind a bot among them.
- What bears the mark of outside content, and what garam cannot tell, is
  no given work. It waits, or starts a restricted task (ADR-0450), and
  work that starts by itself is not given it by any tool.
- The routes are described and not served yet
  ([api-surface.md](./api-surface.md) §The surfaces).
- A registered bot is started where its owner turned it on at their PC,
  for the senders they chose. A cluster's bot is from the start, for
  whoever may chat with it, until a person who may configure it turns it
  off. A bot on a subscription is off until the person who signed in
  with it turns it on.
- Who may give a cluster's bot work is chosen on a screen of the bot,
  which writes a rule on `iam:bot.chat` and keeps no list of its own.
- A cluster's bot has automations that garam-server keeps, each a chat
  turn of who made it at its time, and waits for a time. Its maker alone
  reads and changes an automation's words.
- An organization has one switch that stops what starts by itself on its
  clusters. A bot starts 60 times an hour, 20 for one person by whatever
  way, an organization's bots 600, and a chain of bots ends at depth 10.
  One piece of given work runs an hour at most, and one cut off is
  started again by a person alone.

## Workers and several chats of a bot

**Decided, not built, for a bot on a PC**
([ADR-0505](./adr/0505-each-piece-of-a-bots-work-has-processes-and-rights-of-its-own-so-a-bot-has-several-chats-and-workers-at-once.md)).
Nothing is decided for a cluster's bot.

- Each chat and each worker of a registered bot has runs of its own at
  garam, several at once, by the operations there are.
- It starts workers in its owner's own turns, and in given work that its
  owner alone asked for. Work that others asked for has to wait for a
  run that names the one it was split from, which `beginBotRun` does not
  take.
- A worker acts as the registered bot, manages nothing of the
  organization, and has of its connectors those its lead picked.
- The hub's side is in [desktop-hub.md](./desktop-hub.md) §Several chats
  and workers.

## Rationale

- Why placing a bot is the bot domain's act, decided on the instance,
  and only on an instance whose installation hosts bots: ADR-0192
  decision 10 and §Context. Why `iam:bot.host` lists the installation
  as its principal though no app may request it: ADR-0193.
- Why placing a declaration is an action of its own rather than
  `iam:instance.update`, why an identifier is never placed twice, and
  why a write wakes the poll: ADR-0187.
- Why one report per instance, and why a tombstoned declaration's
  identifier still counts as placed: ADR-0188.
- Why availability is read from the report and aged by the server's
  clock, and why only a person and a bot read it so far: ADR-0197.
- Why a start of a workspace the place stopped is a word in the Bot's
  spec, rather than a counter or a call of its own to the connector:
  bot ADR 0093.
- Why a bot is a principal of its own and its token is exchanged by
  the connector: ADR-0189.
- Why a bot reaches Cowork through typed tools over the one node API,
  why a body refers by markdown links, and why a meeting's wake is
  planned at its write: ADR-0295.

## Open questions

- A bot as the caller of `getBotAvailability`, which needs the bot fed
  to the policy service as a caller (#2137).
- A screen shows no declared object but a bot, and nothing of a report
  beyond each bot's setup outcome and the last contact.
