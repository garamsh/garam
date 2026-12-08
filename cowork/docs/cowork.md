# cowork

What governs cowork: where members, people and bots alike, write
documents together in real time and call each other by mention
([ADR-0127](../../docs/architecture/adr/0127-cowork-is-a-service-where-people-and-agents-co-edit-message-and-work-through-tools-an-ai-can-use.md),
[ADR-0215](../../docs/architecture/adr/0215-cowork-is-members-documents-and-mentions-and-a-mention-is-the-only-call.md)).

**Built: pages and real-time editing (#1663), messaging between
people (#1664), MCP and the client CLI (#1665), tasks (#1666), and
artifacts and the blob store (#1667).** ADR-0215's model is decided
and built in part: §Documents says what is built, and §Members and
teams, §Mentions, §Delivery to bots, §Bots on MCP, §Work record and
§Migration describe what is not; §Messaging and §Tasks describe what
it replaces. The server and the web app each
build as an image, and nothing publishes or deploys either.

## Contents
- What is built
- Ports
- What it asks of the platform
- Real-time editing
- Members and teams
- Documents
- Mentions
- Delivery to bots
- Bots on MCP
- Work record
- Migration
- Messaging
- Bot principals
- Tasks
- Artifacts
- MCP
- The client CLI
- Connecting an AI client
- Running it
- Rationale
- Open questions

## What is built

- **One binary**, `cowork` (`cmd/cowork`). `cowork serve` runs the
  HTTP API, the sync and live endpoints, and the MCP endpoint;
  `cowork migrate` applies `migrations/`; `cowork probe <url>` is the
  healthcheck. It carries no client command: those are garam's
  (§The client CLI).
- **The page tree** (`internal/page`, `api/openapi.yaml`), whose pages
  are documents (§Documents). A page sits
  under at most one parent and is ordered among its siblings; deleting
  one deletes the pages beneath it and every page's content.
- **Real-time editing** (`internal/collab`). Each page is a Yjs
  document, synced over a WebSocket in y-websocket's protocol, kept as
  an update log compacted into a snapshot.
- **Messaging** (`internal/channel`). Public and private channels,
  direct messages, threads, mentions of people and agents, links to
  pages, full-text search, and each channel's messages live over a
  WebSocket.
- **Tasks** (`internal/task`). Tasks with an assignee, a status, a
  due date, comments, and links to pages and messages, as a list and a
  board.
- **Artifacts** (`internal/artifact`, `internal/blob`,
  `internal/usercontent`). HTML pages and documents frozen from
  pages, each a sequence of immutable versions in the blob store, an
  HTML one served only from the user-content origin.
- **MCP** (`internal/mcp`). The tools an AI uses to read and edit
  pages, to read and post messages, to work tasks and to publish
  artifacts, as its caller.
- **The client CLI** is `garam`'s `cowork` commands and
  `garam mcp cowork`, a stdio bridge for local MCP clients, built in
  `garam-cli/` (§The client CLI).
- **The web app** (`cowork-web/`, at the root). Every block type is a
  plugin in its registry.
- **Images.** `deploy/local/Dockerfile.cowork` builds the server's,
  and `deploy/local/Dockerfile.web` the web app's with
  `APP=cowork-web`. `images.yml` builds and checks both on every pull
  request (`make cowork-image-e2e cowork-web-image-e2e`), and
  `deploy/local/docker-compose.yml` runs them behind its `cowork`
  profile, as `deploy/local/README.md` §cowork states.
- **Its browser suite.** `make -C cowork-web stack-up suites` drives
  the app and the site in a real browser against the `cowork` service
  of that stack, the image a deployment runs, asking the policy
  service; the seed returns once the service holds what it wrote
  (`deploy/local/README.md` §cowork).
- **Its host.** The server and the web app share `cowork.garam.sh`,
  split by path at the gateway (ADR-0135,
  [deployment-contract.md](../../docs/architecture/deployment-contract.md)
  §cowork's host).
- **Not yet:** the Postgres hub several instances need, and publishing
  and deploying the images.

## Ports

| Port | Package | Adapters |
|---|---|---|
| `page.Repository` | `internal/page` | `postgres/`, `memory/` |
| `collab.UpdateLog` | `internal/collab` | `postgres/` |
| `channel.Repository` | `internal/channel` | `postgres/`, `memory/` |
| `task.Repository` | `internal/task` | `postgres/`, `memory/` |
| `artifact.Repository` | `internal/artifact` | `postgres/`, `memory/` |
| `blob.Store` | `internal/blob` | `s3/` (RustFS, AWS S3, MinIO), `memory/` |
| `fanout.Hub` | `internal/fanout` | `memory/` (one instance) |
| `collab.DocEngine` | `internal/collab` | `goja/` |
| `platform.Identity` | `internal/platform` | `http/` |
| `platform.Platform` | `internal/platform` | `policy/` over `http/` |

`internal/cli` (`NewHandler`, `NewUserContentHandler`) is the one
place they are wired. The `AgentDelivery` port comes with delivery to
bots.

## What it asks of the platform

- `me`: who presented a credential. cowork passes the platform's
  session cookie or a CLI session's bearer as presented, and reads a
  bearer alone where there is one.
- The organization list, as that same caller.
- cowork answers 503 whenever the platform cannot be reached, and
  decides nothing alone.
- **What a caller may do is the policy service's to say, and cowork
  asks it alone**: one `Evaluations` call per question, as that same
  caller, under cowork's own caller token for the organization
  ([ADR-0141](../../docs/architecture/adr/0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md)
  §12, [ADR-0146](../../docs/architecture/adr/0146-the-platform-decides-through-the-policy-service-which-stores-an-organizations-policies-and-holds-its-role-links.md)
  §8). It asks the platform no `checkPermissions`, and it refuses to
  start without the four settings below. The policy service has no
  membership question for cowork, so cowork reads it off the
  decisions: a caller is no member when a decision's reasons name the
  `tenant-isolation` policy, and a denial for any other reason, a
  guardrail's among them, is that check's own `false`. A batch that
  would otherwise be empty carries one `cowork:page.read` on the
  organization to be judged the same way. The actions asked are
  `cowork:page.read` and `cowork:page.write` (every role grants both,
  #1663), `cowork:channel.read` and `cowork:channel.post` (ADR-0128),
  `cowork:task.read` and `cowork:task.write`, and
  `cowork:artifact.read` and `cowork:artifact.write`, each on the
  organization and on the one resource it names.
- **The session.** A person signs in on the site and cowork-web is
  handed a session of its own on its host, by ADR-0131's one-time code
  ([sign-in.md](../../docs/architecture/sign-in.md)). The cookie is
  host-only, and no parent domain is involved. Signing out on any host
  ends it, which cowork-web learns on its next request, and sends the
  visitor to sign in.
- **An open WebSocket** makes no next request, so its caller is asked
  again every 30 seconds
  ([ADR-0139](../../docs/architecture/adr/0139-an-open-cowork-websocket-is-asked-again-within-a-stated-bound.md)).
  - **The bound.** A sync or live socket closes within 40 seconds of
    the platform or the policy service refusing its caller: the
    interval and one request's timeout. Each re-check is a `me` to the
    platform, which says whether the credential still stands and which
    the policy service cannot, then one `Evaluations` to the policy
    service, the same caller and the same credential.
  - **What it costs.** One `me` and one `Evaluations` per socket per
    interval, so 10,000 open sockets ask each 333 requests a second.
    ADR-0139's count of Postgres reads and engine checks was the
    platform's per-request cost and no longer holds for cowork's
    questions.
  - **The close.** `4401` for a session the platform refuses, `4403`
    for a member removed or a read denied, each the status its upgrade
    would now answer. y-websocket does not reconnect after either.
    cowork-web sends `4401` to sign in, and reloads the page on `4403`.
  - **A platform or policy service that cannot be reached** closes
    nothing: as for a 503,
    cowork decides nothing alone, so the connection stands as last
    decided, the failure is logged and the next re-check asks again.
    The bound runs again once the platform answers.
- Not yet: `postMessage` to a bot's mailbox, under the
  organization's cowork principal (§Delivery to bots), and a bot's own
  token (§Bots on MCP). Until then a message's bot mentions are kept
  and answered as `undeliveredMentions`, and no bot acts in cowork as
  itself.

## Real-time editing

- **The sync endpoint**, `GET /orgs/{org}/pages/{page}/sync`. The
  upgrade is answered as reading the page is: 401, 403 or 404 before
  any WebSocket. A browser may open it only from cowork's own host or
  a host `COWORK_WEB_ORIGINS` names, because the session cookie rides
  along.
- **Writes** are `cowork:page.write` on the page, asked at the upgrade
  and at each re-check (§What it asks of the platform). A connection
  without it reads live and is answered y-websocket's permission-denied
  message for any edit, which is neither kept nor relayed. An answer
  that changes closes the connection with `1013`; the client
  reconnects, and the upgrade decides again.
- **What the server does with the protocol.** It sends its state
  vector on connect, answers a client's state vector with what the
  client lacks, and keeps and relays every update it accepts. An
  update that does not decode is refused before it is kept. Awareness
  (cursors, presence) is relayed and never kept.
- **Storage.** Updates are appended in order (`page_updates`). After
  200 follow a page's snapshot, the next update folds them into a new
  one (`page_snapshots`). A load reads the snapshot and the updates
  after it in one transaction, so a compaction between the two reads
  loses nothing.
- **The engine.** `cowork/engine` bundles Yjs into
  `internal/collab/goja/engine.gen.js`, which `make gen` rebuilds and
  `make check-gen` holds to its source. The relay's path runs only
  Yjs's update functions, which decode no document. Reading a page's
  blocks, and the edits the server makes for MCP, decode one.

## Members and teams

**Unbuilt (#2238).**

- **A member** is a person of the organization or a bot of it, named
  by GRN and read from the platform's directory. cowork keeps no
  member record.
- **A team** is cowork's: a name, members, exactly one lead who is one
  of them, a person or a bot, and at most one parent team. Platform
  groups stay for permissions, and a team grants none.
- A member may be in several teams or none; one in none is listed
  under "No team" and is mentioned by name.
- `cowork:team.write`, held by owners and administrators alone for
  now, changes a team; `cowork:team.read`, held by every member, reads
  it. A parent organises the Members page and nothing else.
- **The Members page** is the organisation chart the parents make. A
  team's page shows its lead and members and one link to the console,
  where permissions, usage limits and A2A are. cowork builds none of
  the three.

## Documents

Built in part (#2238): the page tree below holds them, and what it
does not yet hold is named at the end.

- **A document is a page, extended**, keeping its identifier,
  content, links and GRN. It has a kind (`note`, `meeting`, `task`,
  `conversation`), a scope (`mine`, `team` with its team,
  `organisation`), an owner and attendees. A task has an assignee, a
  status (`todo`, `doing`, `done`) and a due date, and shows "Needs
  you" while a question on it is open.
- **What a page made the old way is.** A create that names none of
  these makes an organisation note owned by the caller, and a page
  that existed before the fields became one owned by its creator
  (`migrations/000008_documents.up.sql`). The kind never changes.
  Fields that do not fit are refused: a team names the team scope and
  no other does, and only a task has an assignee, a status and a due
  date (`todo` where a task names none). An owner, attendee or
  assignee is a person's or a bot's GRN; whether it belongs to the
  organization is the platform's directory's to say, and cowork asks
  it nothing here.
- **Reading** is the policy service's allow under `cowork:page.read`
  or `cowork:page.write`, then, where the document has a reader list,
  a place on it, which only narrows. A `mine` document's list is its
  owner and attendees; a migrated private channel keeps its list.
  `team` restricts nobody: scope places a document and the list
  restricts it. A caller the platform allows who is not on the list
  is refused as permission denied, and the document is left out of the
  tree it lists, with those beneath it. Get, update, delete, creating
  beneath it and the sync socket's upgrade and re-check are all read
  that way.
- **A document beneath another takes its scope, team and list.** It
  is created with its parent's, and naming another is refused. Its
  scope and team are not changed on their own, and changing a top
  document's, or moving a document under a parent, sets them on every
  document beneath. The list that restricts a document is the top of
  its tree's.
- **Where it is read.** `Page` in `api/openapi.yaml` carries the
  fields, and `PageCreate` and `PageUpdate` set them. A page that is
  not a task carries no `assignee`, `status` or `due`, and a task's
  `assignee` and `due` are absent when it names none: the answer
  leaves them out rather than sending them empty. The MCP
  `list_pages`, `read_page`, `create_page` and `update_page` take and
  answer them (§MCP). The task API and its tools are unchanged and
  keep their own tables until §Migration moves them.
- **Not yet built.** The team is a name cowork does not check against
  a team record (that record is #2238's members and teams), the list
  of a migrated private channel has nowhere to be kept before the
  migration, and the channel messages that link a page and the
  artifacts of a page ask the platform and not the list.
- Its posts, mentions, work records, search results, links and
  artifacts are read by the same rule.

## Mentions

**Unbuilt (#2238).**

- **The only call.** A post or a document's text that mentions nobody
  is recorded and sent to nobody. Assigning a task calls nobody.
- **One row per target per call**: target, author, document, post
  where there is one, team where it was a team's, read and done times,
  receipt and refusal reason. A mention in a document's body calls
  once, when it first appears.
- **`@team` calls the team's lead alone.**
- A mention grants nothing: where the target may not read the
  document, the row is refused and nothing is sent.
- **A meeting's action item is a mention.** When the mentioned member
  accepts it, cowork makes a task document linked to the meeting and
  assigned to that member.
- **The inbox** is the received mentions: "To me", "To my teams" (rows
  of a team the caller leads) and "Done". A person's mention goes
  there alone, with no email and no push.

## Delivery to bots

**Unbuilt (#1664, #2238).**
[ADR-0129](../../docs/architecture/adr/0129-cowork-acts-in-each-organization-as-a-principal-the-platform-issues-with-it-proving-one-deployment-key.md)
decides cowork's principal and
[ADR-0194](../../docs/architecture/adr/0194-a-bot-receives-the-messages-addressed-to-its-grn-by-long-polling-the-queue-with-its-own-token.md)
the bot's mailbox. Today cowork keeps the mentions and delivers none.

- **One installation per organization**,
  `grn:<org>/iam/installation/cowork`, written by the platform with the
  organization. cowork derives it and installs nothing.
- **One deployment key.** cowork keeps its private half in an
  owner-only file. The platform answers its exchange with the policy
  service's JWT alone; the machine-listener token that posts is
  unbuilt in `platform/`
  ([machine-identity.md](../../docs/architecture/machine-identity.md)
  §cowork's principal).
- **What that token does.** `postMessage` to a bot or an agent of that
  organization, `getMessageStatus` for what it sent, `getIdentity`,
  and nothing else.
- **`AgentDelivery`** posts each bot's mention once from an outbox,
  the body naming the author, the document's address and the mention.
- **Receipts.** `queued` while the message is unstored, `pending` or
  `claimed`; `delivered` once `completed`; `picked up` at the bot's
  first tool call naming the mention; `refused` with its reason (the
  target may not read, the post refused, the attempts `exhausted`, the
  message swept undelivered). No bot is a special case: one with no
  mailbox reader, a PC bot among them, stays `queued`, and its card
  shows the bot's availability as the platform reports it.
- **A platform token is owed first.** The machine-listener token is
  unbuilt, so cowork cannot post; issuing it is its own task, done
  before delivery.
- **Stopping one organization's cowork** is the deployment revoking
  its installation. The platform then refuses every `cowork:` action
  on that organization, so the workspace stops for everyone in it.

## Bots on MCP

**Unbuilt (#2238).** Today `/mcp` refuses a bot's token, since cowork
identifies every caller by the platform's `me`, which reads a session.

- **`/mcp` alone takes a bot's token**, ADR-0209's JWT for cowork's
  deployment: the platform issues it once `GARAM_APP_DEPLOYMENTS`
  names `cowork` and the bot's declaration asks for it.
- cowork verifies its signature, issuer, audience and expiry, takes
  the bot from `sub`, keeps it to its own organization, and asks the
  policy service about it as about any caller. The JWT is bound to no
  key and is taken until it expires.
- **Tools it adds**: `list_members`, `list_teams`, `list_mentions`,
  `create_document`, `post`, `record_step`, `ask_person` and
  `complete`.

## Work record

**Unbuilt (#2238).**

- **It belongs to the mention** and shows in the inbox and on the
  document. Each step is the mentioned bot's own report, through
  `record_step`, tool names as reported; cowork checks none of it, and
  no other caller writes it.
- **Asking back** is `ask_person`, a mention of a person with the
  answers to choose from. The answer is a post mentioning the bot,
  delivered as any mention.
- `complete` is the bot saying it has finished the mention.

## Migration

**Unbuilt (#2238).** Channels and tasks are migrated into documents
once (ADR-0215 decision 10).

- A channel becomes a conversation document; a private channel keeps
  its list; a direct message becomes a `mine` conversation of its
  participants. Messages keep their identifiers.
- A task becomes a task document, its comments posts and its links
  document references. A page becomes an `organisation` note owned by
  its creator.
- No stored mention calls anybody.
- **Every forbid is carried over.** Each existing forbid on
  `cowork:channel.*` or `cowork:task.*` gets the matching forbid on
  `cowork:page.*` for the migrated content, so none stops covering
  anything. The migration's pull request is a change to a security
  boundary and is verified on its own, with its own review.
- A private channel's list is kept, so the migration never widens it.
- The old tables are written no more and kept one release; then the
  old routes and tools go.

## Messaging

Built; §Migration replaces it.

- **Who reads what** (ADR-0128). The policy service's allow first, then,
  for a private channel or a direct message, the participant list,
  which only narrows. A private channel's participants add others; a
  direct message's are fixed when it starts; leaving takes the caller
  off.
- **Threads.** A reply names the message that starts its thread, and
  a reply to a reply joins the same thread. A channel lists the
  messages that start threads, each with its reply count.
- **Links.** A message links pages its author may read, and a page
  lists the messages that link it, in channels the reader may read. A
  page links a message by its address, as it links anything.
- **Search** is Postgres full-text search over message bodies, in its
  language-neutral configuration, within the channels the caller may
  read.
- **Live.** `GET /orgs/{org}/channels/{channel}/live` carries each
  message posted there as one text frame, the API's `Message`. Reading
  is decided at the upgrade and at each re-check, as for a page's
  sync, the participant list with it.

## Bot principals

A bot is `grn:<org>/iam/bot/<id>`
([ADR-0203](../../docs/architecture/adr/0203-the-agent-to-bot-rename-rewrites-stored-grns-and-keeps-old-names-only-where-another-repository-reads-them.md)):
a caller, an assignee and a mention. The `agent` type is accepted as the
same thing until the platform has rewritten its records (#2158), and
cowork's own stored `iam/agent` GRNs are rewritten by its migrations.

## Tasks

Built; §Migration replaces it.

- **A task** has a title, a description, a status (`todo`, `doing`,
  `done`), an assignee, a person's or a bot's GRN, and a due date.
  Each change is the caller's `cowork:task.write` on the task, and a
  comment is the same act.
- **Links.** A task links pages and messages its writer may read: a
  page as `getPage` reads it, a message as reading its thread does.
  The task lists what it links, and `listTasks` with `page` or
  `message` lists the tasks that link one. A link is kept by ID and
  read when followed, so a reader who may not read its target sees
  that it is there and nothing of it.
- **Views.** `/{org}/tasks` lists them, and `?view=board` shows a
  column per status; a page and a message link to the tasks that link
  them, and a task made from either links it.
- **Agents.** An agent works a task through `list_tasks` (`assignee:
  me`) and `update_task`, which takes a comment with the change.
  An assignment notifies nobody.

## Artifacts

- **Kinds.** An `html` artifact is a page of HTML, of at most 5 MiB. A
  `document` is a page's blocks, frozen as they stood when saved;
  saving again freezes the page again.
- **Versions.** Every save is a version of its own, numbered from 1,
  and none replaces another. A version's bytes are a blob under a key
  of its own, written once; the blob store refuses a second write to a
  key, so nothing kept is replaced even by a bug.
- **A version that is never recorded.** The blob is written first, so
  no version names bytes that are not there. Where recording then
  fails, the save removes the blob, even if its request was cancelled.
  - **Left behind, with nothing to collect it:** the process stopping
    between the write and the record, a delete that fails (logged with
    the key), and a write that fails after reaching the store.
  - **Kept on purpose:** a commit whose answer never came (logged with
    the key). The version may stand, and a version without its bytes
    is lost, where a stray blob only costs storage.
- **Where HTML is served** (ADR-0127 §8). Never from cowork's own
  origin. `viewArtifact` asks `cowork:artifact.read` as the viewer and
  answers an address on the user-content origin, signed for that
  version and good for ten minutes. The second listener `serve` starts
  there serves that version and nothing else, and only under its own
  artifact's host: in production each result is its own origin,
  `c-<artifact id>.garam.run` (#2114), so no two results share a cookie
  or storage. The web app loads it in
  an iframe sandboxed with `allow-scripts` alone, so the page runs in
  an opaque origin: no cookie, no storage, no reach into its parent.
  Its policy is `default-src 'none'`, with inline script and style,
  `data:` images and fonts, `connect-src 'none'` and `form-action
  'none'`, framed only by `COWORK_WEB_ORIGINS`. A script in it can
  call nothing, cowork's API included. It is given no credential: the
  listener sets no cookie, and a browser sends none of garam's, which
  are host-only on `garam.sh` and never reach `garam.run`.
- **The user-content domain.** `garam.run` is registered apart from
  `garam.sh` for what users and bots make. It is on the Public Suffix
  List (private section) as itself, so every label under it is a site
  of its own. One label only, because Cloudflare's Universal SSL
  certificate covers `garam.run` and `*.garam.run` and no second level.
  Labels starting `c-` (cowork results) and `m-` are garam's; later
  user sites take other labels. Aurora's part is in
  [deployment-needs.md](../../docs/architecture/deployment-needs.md)
  §The user-content origin.
- **Embeds.** A page embeds an artifact as a block (`core/artifact`),
  and a message as one of its `artifacts`, each only one its author
  may read; each reader sees it as they may read it.
- **Agents** publish and revise through `create_artifact`,
  `update_artifact` and `read_artifact`, which reads an HTML version's
  source as data, never as a page.

## MCP

- **The endpoint**, `POST /mcp`, in MCP's streamable HTTP transport,
  stateless: every request is identified on its own, and answers as
  JSON.
- **It takes a bearer**, a person's CLI session (ADR-0120), and not
  the session cookie, so a page on another site cannot call the tools
  as the browser's visitor. A request without one is answered 401
  before any tool runs.
- **The tools.**

  | Tool | What it does | Asks |
  |---|---|---|
  | `list_workspaces` | the organizations the caller belongs to | `listOrgs` |
  | `list_pages` | the page tree the caller may read | `cowork:page.read` |
  | `search` | page titles and messages | `cowork:page.read`, `cowork:channel.read` |
  | `read_page` | a page as Markdown and as numbered blocks | `cowork:page.read` |
  | `create_page` | a page of a kind and scope, with its owner, attendees and blocks | `cowork:page.write` |
  | `update_page` | a page's title and place, its owner, attendees and blocks, and a task's fields | `cowork:page.write` |
  | `list_channels` | the channels and direct messages the caller may read | `cowork:channel.read` |
  | `read_messages` | a channel's messages | `cowork:channel.read` |
  | `post_message` | a message or a reply | `cowork:channel.post` |
  | `list_tasks` | tasks by status, assignee (`me` for the caller) or link | `cowork:task.read` |
  | `read_task` | a task and its comments | `cowork:task.read` |
  | `create_task` | a task, assigned and linked | `cowork:task.write` |
  | `update_task` | changes to a task, with a comment | `cowork:task.write` |
  | `comment_task` | a comment | `cowork:task.write` |

  | `list_artifacts` | the artifacts the caller may read | `cowork:artifact.read` |
  | `read_artifact` | a version: an html one's source, a document's Markdown | `cowork:artifact.read` |
  | `create_artifact` | an html page, or a page frozen as a document | `cowork:artifact.write` |
  | `update_artifact` | the next version | `cowork:artifact.write` |

  Every tool but `list_workspaces` takes the workspace as `org`.
- **Each asks what the HTTP API asks**, through the same services, so
  the platform decides a tool call exactly as the call it mirrors.
- **An edit is a client's.** `update_page` opens the page in the
  server's engine, makes each edit, and keeps and relays its update as
  it would a browser's, so everyone with the page open sees it as it
  is made.
- **A refusal is the tool's error**, holding none of the resource.
  Its `_meta` names the error's kind under `garam.sh/kind`, which the
  CLI exits by. A failure of cowork's own names no cause; the cause is
  logged.

## The client CLI

cowork's client is `garam`, the one client CLI
([ADR-0133](../../docs/architecture/adr/0133-garam-is-the-one-client-cli-and-carries-every-services-commands-from-garam-cli.md)).
[cli.md](../../docs/architecture/cli.md) is authoritative for how it
signs in, what it keeps and the contract its commands keep.

- **The session is garam's.** `garam login` signs it in, and every
  cowork command presents its bearer.
- **Where it talks.** `--cowork-endpoint` or `COWORK_ENDPOINT` names
  cowork's origin (default `https://cowork.garam.sh`), where the API
  is under `/api` and MCP at `/mcp`, and `--endpoint` or
  `GARAM_ENDPOINT` the platform.
- **The workspace** is `--org`, or the one `garam orgs use` saved.
- **The commands.** `garam cowork ...` derives one per operation of
  `api/openapi.yaml`, through `lib/cowork-sdk-go`. `garam cowork pages
  read`, `pages create` and `search` call the tools of their names,
  since the API carries no page content.

## Connecting an AI client

Sign in first, with `garam login`, and name the workspace with `garam
orgs use <org>` or tell the AI which one `list_workspaces` answers.

- **Claude Code.** `claude mcp add cowork -- garam mcp cowork`.
- **Claude Desktop**, in `claude_desktop_config.json`:

  ```json
  {"mcpServers": {"cowork": {"command": "garam", "args": ["mcp", "cowork"]}}}
  ```

- **A client that takes a remote server and a header.** The endpoint
  is `https://cowork.garam.sh/mcp` with `Authorization: Bearer
  <token>`. A session's access token lives an hour, so the stdio
  bridge, which refreshes it, is the one to use where the client can
  run a command.
- **Claude's and ChatGPT's remote connectors.** Both sign in to a
  remote server by OAuth, which needs the platform as an authorization
  server. Neither connects until that is built (Open questions).

## Running it

| Variable | Meaning |
|---|---|
| `COWORK_DATABASE_URL` | cowork's own Postgres database (required) |
| `COWORK_PLATFORM_URL` | the root of the platform's browser API (required) |
| `COWORK_LISTEN_ADDR` | default `:8090` |
| `COWORK_WEB_ORIGINS` | comma-separated host patterns allowed to open the sync WebSocket |
| `COWORK_MIGRATIONS_DIR` | default `migrations` |
| `COWORK_BLOB_STORE` | `s3`, or `memory` for a development server whose artifacts go when it stops; unset keeps no artifacts |
| `COWORK_S3_ENDPOINT` | the store's URL; empty for AWS S3 itself |
| `COWORK_S3_REGION` | default `us-east-1` |
| `COWORK_S3_BUCKET` | the bucket (required for `s3`) |
| `COWORK_S3_ACCESS_KEY`, `COWORK_S3_SECRET_KEY` | the store's keys (required for `s3`) |
| `COWORK_S3_PATH_STYLE` | `true` to name the bucket in the path, as RustFS and MinIO expect |
| `COWORK_S3_CREATE_BUCKET` | `true` to create the bucket where it is missing |
| `COWORK_USERCONTENT_ORIGIN` | the user-content origin as browsers reach it; unset views no HTML artifact. One `*` in the host, as `https://c-*.garam.run`, makes each artifact's identifier its own host; without one, every artifact shares the origin, as on a development stack |
| `COWORK_USERCONTENT_ADDR` | where that origin listens, default `:8092` |
| `COWORK_USERCONTENT_SECRET` | the key its addresses are signed with, at least 32 bytes; the same on every instance |
| `COWORK_POLICY_ADDR` | the policy service's gRPC address (required: cowork refuses to start unless all five policy settings are set, and names the missing ones) |
| `COWORK_POLICY_CA_FILE` | the PEM file of the CA that signs the service's certificate and the token endpoint's, beside the system roots (required) |
| `COWORK_MACHINE_TOKEN_URL` | the platform's machine token endpoint, where cowork's caller token is fetched for each organization (required) |
| `COWORK_IDENTITY_ISSUER` | the identifier of the issuer behind that endpoint, the platform's `GARAM_IDENTITY_ISSUER`; the only `aud` of cowork's assertion, signed with `typ` `client-authentication+jwt` (RFC 10070 §4) (required) |
| `COWORK_DEPLOYMENT_KEY_FILE` | cowork's deployment key, an owner-only PEM file read at each token exchange (required) |

The policy service also holds cowork's channels, pages, tasks and
artifacts as entities, fed from an outbox in cowork's database
([ADR-0140](../../docs/architecture/adr/0140-owners-feed-the-policy-service-from-a-dirty-set-of-entities-read-at-delivery-and-a-caller-is-a-closed-list-of-services.md)).
The feed is off until `cowork policy-feed start` marks every entity
and `cowork policy-feed stop` ends it. `serve` delivers it, one
organization at a time under that organization's token, once the four
settings are set. Each organization's run is sent and its marks
dropped on their own, so an organization whose send fails keeps its
marks and the others' are delivered in the same pass; the failing
organization is logged once as it starts failing and once as it
recovers.

Where the feed is delivered, a create of a channel, a page, a task or
an artifact answers after the policy service holds the entity it
created, and the delete of a page after it drops the page ([ADR-0166](../../docs/architecture/adr/0166-a-cowork-create-or-delete-answers-after-the-policy-service-holds-the-change.md)),
so the read that follows is allowed. The request wakes the delivery
loop and waits up to 5 seconds. At the bound it answers `503` with kind
`unavailable`, reason `change_not_applied` and `resource` the stored
entity's GRN: after a create the entity exists, read it and do not
create it again; after a delete the page is gone, and a `resource` may
name a page beneath it, which goes with it and is waited on in turn. An MCP tool answers the
same in words. Updates, reads and writes through a page's sync
connection do not wait. Where the four
settings are unset, nothing waits.

Swapping the store is configuration alone. RustFS, as the deployment
runs it:

```sh
COWORK_BLOB_STORE=s3
COWORK_S3_ENDPOINT=http://rustfs:9000
COWORK_S3_BUCKET=cowork
COWORK_S3_PATH_STYLE=true
COWORK_S3_ACCESS_KEY=… COWORK_S3_SECRET_KEY=…
```

AWS S3 drops the endpoint and the path style and names its region
(`COWORK_S3_REGION=ap-northeast-2`); MinIO is RustFS's settings with
its own endpoint and keys.

`/healthz` answers while the process runs, and `/readyz` while its
database answers.

`make integration` runs `cowork/tests/integration` against its own
database, `cowork_test`, which `make db-up` creates, and the blob
store's contract against both adapters, the `s3` one over the RustFS
`make db-up` starts. It drives the
server `NewHandler` wires against a substitute platform, with Yjs
editors in their own engines over real WebSockets, and the `garam` it
builds from `garam-cli/` for the client commands.

## Rationale

- Yjs because concurrent and offline edits must converge without
  loss, and its reference implementation runs both in the browser and,
  through goja, in a pure-Go binary (ADR-0127 §Context).
- The platform decides permissions so that people, agents and AI
  services share one model (ADR-0127, ADR-0002).
- Open sockets are asked again on a fixed interval, because the
  platform tells cowork nothing when a session ends (ADR-0139).
- Ports and adapters because that is the repository's shape already,
  and the storage swap the owner asked for is one adapter
  (`stack-go.md` §Service layout, ADR-0069).

## Open questions

- **OAuth for remote AI services.** Claude's and ChatGPT's remote
  connectors sign in by OAuth, which needs the platform as an
  authorization server. Not scheduled.
- **Loading plugins at runtime.** Plugins are bundled at build time
  until a later decision.
- **The directory.** The platform's member list is not paged or
  searched, and no one listing of people and bots was found. A bot's
  token is no session, so how cowork lists members for a bot is not
  decided.
- **What a bot may do.** cowork's actions admit a bot as principal;
  whether any bot is permitted them without a policy of its
  organization is not verified.
