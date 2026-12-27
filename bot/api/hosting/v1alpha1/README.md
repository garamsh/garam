# Hosting v1alpha1

The normative specification of garam-bot's interface 9, hosting, at version `v1alpha1`: the protocol by which a host of Bots, one garam-bot run, takes the Bots its execution place assigns it reports each one's availability and tasks, and learns which Bot is to finish its task and take no more. The key words MUST, MUST NOT, SHOULD and MAY are used as RFC 2119 defines them. The schemas are `openapi.yaml` beside this file. The conformance tests are `conformance.md` beside this file.

## Contents
- Scope and implementations
- Transport
- Answers and refusals
- Authentication
- Assignment
- Reports
- Tasks
- Items
- Usage
- Steps
- A message's environment
- Drain
- Limits
- Secrets
- Versioning and compatibility
- Open questions

## Scope and implementations

- **The client is the host process, and the server is its place's connector** (ADR 0047 decision 5).
  - **At a cluster,** the server is the cluster connector, and the host is the garam-bot run of a Bot's Pod.
  - **At a PC,** the server is the daemon, and the host is the child it runs (ADR 0047 decision 8).
  - **The host's parts.** A host runs one part for each Bot assigned to it. A part speaks interfaces 6 and 7 for its bot, under the host's credential, naming its bot in the `Garam-Bot` header (ADR 0047 decision 6).
- **What the protocol carries:**
  - the Bots the place assigned to the calling host instance, each in interface 1's file form, with what the place gives for each;
  - each bot's availability, as its part sees it;
  - each bot's tasks, as its part begins and ends them, and what each task does;
  - whether the place is a PC, and whether a Bot is to drain.

  It carries no credential of a bot, no token, and nothing of a workspace. A part obtains those through interfaces 6 and 7.
- **What it does not carry.** It names no garam GRN (ADR 0051 decision 1). A Bot garam declared reaches its place through the place's controller binding, and the assignment carries that binding, not garam's name for the Bot.
- **The package is the schema:** its constants name `SpecRelease`, the paths, the query parameters, the codes and the bounds, its types are the bodies, and `CheckReport` and `CheckTask` are REP-1's rule for a report and TASK-1's for a task (`doc.go`).

| Implementation | Place | State |
|---|---|---|
| `reference` | none: it issues its own place credentials, models host instances and their restarts, holds each one's assigned Bots, their reports, activity and pending stops in memory, and writes each bot's availability as REP-3 states | the reference implementation, built, passing the server suite |
| the daemon | a PC (ADR 0047 decision 8) | first production implementation: its server, in `internal/daemon/`, passes the server suite; `garam-bot daemon` serves it to its one host child |
| `operator/cmd/connector` | a user's cluster (garam-bot-operator ADR 0099) | second production implementation: HOST-2's server, which takes REP-1's reports alone; the rest to build |

## Transport

- **T-1.** The server MUST serve HTTPS, TLS 1.3 at least. The client MUST verify the server's certificate against the trust the place gives it, and nothing else, and MUST read that trust again when it changes. At a cluster, the listener and the trust are interface 6's.
- **T-2.** Every call is under `PathPrefix`, `/hosting/v1alpha1/`.
  - **Bodies** are JSON with the members named below.
  - **Unknown members.** Both sides MUST ignore a member they do not know in an answer. The server MUST refuse a request body naming a member it does not know, and a query parameter it does not know, with 400 `invalid`, so a newer client learns its member was not taken.
- **T-3.** Every refusal is `ErrorBody`, `{"error": <code>, "error_description": <text>}`, with one of `Code`'s codes. A client acts on the HTTP status when it does not know the code. A failure of the server's own, a panic among them, is answered 503 `temporarily_unavailable`, never with a code outside `Code`'s.

| Call | Meaning |
|---|---|
| `GET .../assignment?after=<cursor>&wait=<seconds>` | The Bots assigned to the host instance, held while nothing changed (ASSIGN-1, ASSIGN-2) |
| `PUT .../bots/{name}/availability` | One bot's availability (REP-1) |
| `PUT .../bots/{name}/tasks/{task}` | One bot's task, begun or ended (TASK-1) |
| `GET .../bots/{name}/messages/{message}/environment` | The variables the place holds for one message of a bot (ENV-1). Since 0.4.0 |
| `PUT .../bots/{name}/messages/{message}/files` | Puts the files the place holds for one message of a bot in the bot's workspace and answers where each is (FILES-1). Since 0.5.0 |

## Answers and refusals

| Status | Code | Meaning |
|---|---|---|
| 200 | — | `Assignment` (ASSIGN-1), `MessageEnvironment` (ENV-1), `MessageFiles` (FILES-1) |
| 204 | — | The report or the task is taken (REP-1, TASK-1) |
| 400 | `invalid` | A body, member, query parameter or `wait` the specification refuses, a report or task `CheckReport` or `CheckTask` refuses, or a message identifier not of MSG-1's form (T-2, ASSIGN-2, REP-1, TASK-1, ENV-1, FILES-1) |
| 401 | `invalid_credential` | The place's credential is missing, does not verify, has expired, names another audience or more than one, lives longer than an hour, was issued before the server started, or is not bound to a running workload instance (CRED-2) |
| 401 | `invalid_dpop_proof` | The proof is missing, does not verify, names another method, URL or credential, is outside the clock window, or replays a `jti` (PROOF-1) |
| 401 | `invalid_key` | The proof's key is not the key pinned to the instance (PIN-1) |
| 403 | `unknown_host` | The credential's instance is no host of Bots at the place (HOST-1) |
| 403 | `unknown_bot` | A report, a task or a message's environment names a bot the place did not assign to the instance (REP-1, TASK-1, ENV-1, FILES-1) |
| 404 | `not_found` | No such call |
| 409 | `no_home` | The message has files and the bot has no workspace to put them in (FILES-3) |
| 409 | `message_done` | The message whose environment is asked has ended (ENV-4) |
| 429 | `temporarily_unavailable` | The instance's limit is reached: try again after `Retry-After` (LIMIT-1) |
| 503 | `temporarily_unavailable` | The server cannot answer now: try again after `Retry-After` where it is given |

## Authentication

- **CRED-1.** Every request MUST carry `Authorization: Bearer <credential>`, a place credential naming the host instance, of this interface's own audience. The client MUST read it again for each request. At a cluster it is a projected ServiceAccount token of the audience `garam-hosting`. The reference's audience is `hosting-reference`.
- **CRED-2.** The server MUST answer 401 `invalid_credential` to a credential that:
  - is missing or does not verify;
  - has expired, names another audience, or names the server's own with any other: its `aud` is exactly the server's one audience;
  - lives longer than an hour, or carries no `iat`;
  - was issued before the server started;
  - is not bound to a running workload instance, where the place's credential names one. At a cluster the instance is bound as interface 7's CRED-2 binds it.

  The credential is not spent by use, and serves every request while it lives.
- **KEY-1.** The client MUST sign every request with an ES256 key the host process made at start, and MUST NOT write, send or hand over its private key. The host's key is its own: a part's key for interfaces 6 and 7 is another.
- **PROOF-1.** Every request MUST carry in `DPoP` one proof (RFC 9449), as interface 7's PROOF-1 states it: `typ` `dpop+jwt`, `alg` `ES256`, `jwk` the public key, and the claims `htm`, `htu` the request's URL without its query, `iat`, a fresh `jti` and `ath`.
  - **What the server refuses.** It MUST answer 401 `invalid_dpop_proof` to a proof that does not verify, names another method or credential, names a `htu` that is not the request's URL at one of the server's configured origins, carries an `iat` more than 60 seconds from the server's clock, or carries a `jti` the server has seen in the last 120 seconds.
  - **The challenge.** Every 401 carries `WWW-Authenticate: DPoP error="<code>", algs="ES256"`.
- **PIN-1.** The server MUST pin the first key whose proof verifies for a host instance, and MUST answer every later request of that instance under another key with 401 `invalid_key`. A restarted container is a new instance, and its new process pins its own key, as interface 7's PIN-1 states with its rules for one server, a restart of the server, and dropping pins.
- **HOST-1.** The server MUST resolve the host, its namespace and its Bots from the credential and what the place runs, never from the request. A workload instance that is no host of Bots is answered 403 `unknown_host`.
- **HOST-2.** Release 0.13.0 (bot ADR 0143). A place's manager may give a host its one Bot as a file, as a cluster gives each Bot's Pod.
  - **The client** then runs that Bot, reports its availability (REP-1, REP-2), and MUST NOT ask for an assignment. It reports no task, and it MUST run its Bot as it does with no hosting server where a report is refused or not answered: a server of an earlier release answers 404.
  - **The server.** One whose every host is such a host MAY answer every other call of this interface 404 `not_found`. The Bot such an instance hosts is the one its credential names, and a report under another name is answered 403 `unknown_bot` (HOST-1).
  - **A Bot whose host was given no credential of this interface,** as one a manager of an earlier release made, reports nothing, and REP-3 writes nothing for it: its silence says nothing of it.
  - **A process whose reports are never taken.** Such a server MAY write `Unresponsive` in place of REP-3's `Starting` once a process has run for 120 seconds or more with no report taken, and leave the condition as it is for as long after its own restart.
- **AUTH-2.** A client that is answered 401, whatever its code, MUST wait before its next request: from 1 second, doubling to 60 seconds, reset by an answer that is not 401.

## Assignment

- **ASSIGN-1.** `GET .../assignment` answers `Assignment`:
  - `cursor`, an opaque string naming this assignment;
  - `namespace`, the one namespace of the host's Bots;
  - `pc`, true where the place is a PC (PLACE-1), and absent elsewhere;
  - `bots`, every Bot the place assigned to the calling instance, in name order. Each is an `AssignedBot`:
    - `bot`, the Bot in interface 1's file form, as a JSON object that `manifest.Parse` takes, with its `metadata.namespace` and its `metadata.generation`;
    - `binding`, for a Bot a controller declared, the controller binding its `bot.garam.sh/managed-by` label names, in the schema of interface 12's BIND-1. It is absent for a Bot the place declared;
    - `drain`, true while the Bot is to drain (DRAIN-1), and absent otherwise;
    - `resume`, since 0.10.0, only where `drain` is true, the identifier of the message whose task the stop waits for (DRAIN-3), and absent where the server knows none;
    - `wake`, since 0.8.0, a whole number of 1 or more that says the Bot's login came back (ASSIGN-4), and absent until one has.

  The answer is the whole assignment, never a change to an earlier one. A Bot absent from it is no longer the host's.
- **ASSIGN-2.** The call is a long poll, as interface 4's DECL-3 is.
  - **`after`** is the cursor of the assignment the client holds. Where it is absent, or is not the current cursor, the server MUST answer at once.
  - **Where it is the current cursor,** the server MUST hold the request while nothing changes, up to `wait` seconds, and answer at once on a change with the new cursor. Where the wait elapses with no change, it answers the same assignment under the same cursor.
  - **`wait`** is a whole number of seconds from 0 to 50, 50 where it is absent. Another value, or a parameter given twice, is answered 400 `invalid`.
  - **A change** is a Bot assigned, unassigned, or changed in what ASSIGN-1 answers for it, `drain`, `resume` and `wake` included.
- **ASSIGN-3.** The client MUST run a part for each Bot of the latest assignment and no other: it starts a part for a Bot that came, stops the part of a Bot that left, and restarts the part of a Bot whose `bot` or `binding` changed. A change of `drain`, `resume` or `wake` alone MUST NOT restart a part. A Bot that `manifest.Parse` refuses, or that names another namespace than `namespace`, is not run, and is reported with the reason `BotInvalid`.
- **ASSIGN-4.** Since 0.8.0. `wake` ends a wait for a login. A Bot whose workspace is refused for want of its login asks for it again after a wait that doubles to 60 seconds, so a sign-in alone would be followed by up to a minute of nothing.
  - **The server** MUST raise a Bot's `wake` where the place last refused the Bot's workspace because of its login, and that login has come back: the person signed in, the engine confirmed the login, or the Bot is to go on with another account whose login is good. It MUST NOT raise it for a Bot refused for another reason. It MAY start again from nothing when it restarts.
  - **The client** MUST, on a change of `wake` alone, end the wait of a workspace whose last call interface 7 answered 503 `waiting_for_gateway`, ask again at once, also where that call's `Retry-After` is not over, and begin its waits from the shortest. A change that comes while the workspace is asked for counts for the refusal of that call. It MUST leave every other wait as it is, and a workspace that runs.
  - **The login's renewal** is not the wake's: the place still has one login renewed by one of its Bots at a time.

- **PLACE-1.** `pc` tells the host it runs at a PC, the daemon's place on its user's own computer.
  - **The server** MUST set it true there, and MUST NOT set it at a cluster. It MUST NOT change within a host instance's life.
  - **The client** MUST set interface 2's `model.userLogin` true in its sessions where `pc` is true, and MUST NOT set it otherwise (interface 2's MODEL-1).

## Reports

- **REP-1.** `PUT .../bots/{name}/availability` takes a `Report` for a Bot assigned to the instance, and answers 204.
  - **The members.** `available`; `reason`, `Available` exactly where `available` is true, and otherwise one of interface 1's STA-2 reasons; `since`, RFC 3339, when the availability last changed; `observedGeneration`, the generation of the Bot the part runs; `message`, display text of 1 KiB at most.
  - **What is refused.** A body `CheckReport` refuses is answered 400 `invalid`, and nothing of it is taken. A name the place did not assign to the instance is answered 403 `unknown_bot`.
- **REP-2.** The client MUST report a bot on each change of its availability, and at least every 30 seconds while the bot is assigned to it.
- **REP-3.** The place writes each bot's `Available` condition from its host's reports, with the reason of the latest report:
  - a bot never reported since it was assigned, or since its host restarted, is `Starting`;
  - a bot whose latest report is more than 60 seconds old is `Unresponsive`;
  - a bot of a host that stopped is `Stopped`, or the host's termination reason where the place knows one.

## Tasks

A task is one message a Bot's part handles, from taking it to being done with it. The reports are a call of their own and not members of `Report`: a report states what holds now and the next one replaces it (REP-2), so a task that began and ended between two reports would be lost; and a server of release 0.1.0 refuses a report with a member it does not know (T-2), which would cost the bot its availability, while it answers the new call 404 alone.

- **TASK-1.** `PUT .../bots/{name}/tasks/{task}` takes a `Task` for a Bot assigned to the instance, and answers 204.
  - **`{task}`** is the host's identifier of the task, a DNS label, new for each task.
  - **The members.** `summary`, one line of 1 to 200 characters; `outcome`, absent while the task is in hand and otherwise `done`, `failed` or `cancelled`, an open enumeration of 1 to 32 lowercase letters, digits, `_` and `-` that starts with a letter; `links`, only with an `outcome`, at most 10 of `{"url", "title"}`, `title` optional, each `url` of scheme `http` or `https` and at most 2048 bytes. Since 0.3.0, `message`, optional, the identifier of the message the task handles: interface 12's MSG-1 `id` for a message given over that API, 1 to 128 of `A-Z a-z 0-9 . _ -`, not starting with a dot. A client that knows the message's identifier MUST send it in each report of the task, so the daemon can name a tool call's task (interface 12's CALL-2).
  - **What is refused.** What `CheckTask` refuses is answered 400 `invalid`, and nothing of it is taken. A name the place did not assign to the instance is answered 403 `unknown_bot`.
- **TASK-2.** The client MUST report a task when its part takes the message, and again, with its `outcome`, when it is done with it. A task that a stop of the part cut short is `cancelled`. One that the next part of the Bot goes on with, as its workspace runs on, is not cut short: the part that takes its message again goes on with the same task. Nor does a client that ends report the task in hand: TASK-5 leaves that to the place, and the Bot's next host reports the task as one of its own when it takes the message again. `summary` names the task: it MUST NOT hold any part of the message's body, nor a secret value. `links` holds what the Bot's agent adapter reports.
- **TASK-3.** The client MUST send a bot's task reports one at a time, in the order the events happened. It MUST repeat one that is answered 401, 429, 503 or another 5xx, or not answered, as AUTH-2 and REN-1 time it, until it is answered otherwise: a pending stop waits for the end (DRAIN-2). It MUST NOT repeat one answered 204, 400, 403 or 404.
- **TASK-4.** A place that keeps a Bot's activity, as the daemon does (interface 12's ACT-1 to ACT-8), MUST keep it from these reports, timed by its own clock:
  - a task with no `outcome` becomes the task in hand, and one it replaces is recorded as `cancelled`;
  - a task with an `outcome` is recorded as finished with that report's `summary`, `outcome` and `links`, whether or not the place held it in hand;
  - a report of the task already in hand with no `outcome`, or of a task already recorded as finished, changes nothing.
- **TASK-5.** Such a place MUST record the task in hand as `cancelled` when the host instance ends or restarts, or the Bot leaves its assignment. A place that ends the host because it ends itself need not.

A place that keeps no activity takes the reports and answers 204.

## Items

Since 0.6.0. An item is a worker or subagent the harness of a Bot's task in hand runs, which the Bot's agent adapter names (interface 2's SUB-1), so the place lists what the task's helpers work on beside the task (garam-bot ADR 0088).

- **ITEM-1.** `PUT .../bots/{name}/tasks/{task}/items/{item}` takes an `Item` for a Bot assigned to the instance, and answers 204.
  - **`{task}`** is the task the item is of, as TASK-1 names it, and **`{item}`** the host's identifier of the item, a DNS label, new for each item.
  - **The members.** `summary`, one line of 1 to 200 characters; `outcome`, absent while the item runs and otherwise `done`, `failed` or `cancelled`, an open enumeration of TASK-1's form; `steps`, at most 50, each one line of 1 to 128 characters.
  - **What is refused.** What `CheckItem` refuses is answered 400 `invalid`, and nothing of it is taken. A name the place did not assign to the instance is answered 403 `unknown_bot`.
- **ITEM-2.** The client MUST report an item when the adapter reports its start, again when it takes a step, and with its `outcome` when the adapter reports its end: `done`, or `failed` where the call's result is an error. An item still running when its task ends is reported `cancelled` before the task's end. `summary` names the item by the subagent's name and never by its prompt: it MUST NOT hold any part of the message's body, nor a secret value. `steps` names the tools the item called, oldest first, the newest 50 alone, and never their arguments.
- **ITEM-3.** The client MUST send a bot's item reports in the one order of its task reports, one at a time, as TASK-3 says, and MAY send only the latest of the reports of one item still queued. A client answered 404 for an item, as a server of an earlier release answers, MAY send no more item reports for the instance's life.
- **ITEM-4.** A place that keeps a Bot's activity, as the daemon does (interface 12's ACT-9 to ACT-12), MUST keep its items from these reports, timed by its own clock:
  - an item of the task in hand with no `outcome` starts running, and a later such report replaces its `steps`;
  - an item with an `outcome` is recorded as ended with that outcome and that report's `steps`;
  - a report of an item of a task that is not in hand, or of an item already ended, changes nothing;
  - an item still running when its task ends, or as TASK-5 ends the task in hand, is recorded as `cancelled`.

A place that keeps no activity takes the reports and answers 204.

## Usage

Since 0.7.0. What the harness of a Bot's task says of the usage limits of the account it runs on, which the Bot's agent adapter reports (interface 2's USE-1), so the place shows its owner how much is used and knows a limit that was reached for certain (garam-bot ADR 0112).

- **USAGE-1.** `PUT .../bots/{name}/tasks/{task}/usage` takes a `Usage` for a Bot assigned to the instance, and answers 204.
  - **`{task}`** is the task whose harness said it, as TASK-1 names it.
  - **The members.** `limits`, at most 16, each `window` once; of each `percent`, 0 to 100, `limited` and `resetsAt`, each absent where the harness did not say it; `refused`, true where the provider refuses the account's requests, and with it `resumesAt`. An empty `limits` with no `refused` says that requests are refused no longer.
  - **What is refused.** What `CheckUsage` refuses is answered 400 `invalid`, and nothing of it is taken. A name the place did not assign to the instance is answered 403 `unknown_bot`.
- **USAGE-2.** The client MUST report what the adapter reports of the task in hand, in the one order of the bot's task reports, one at a time, as TASK-3 says, so that it is taken before the task's end, and MAY leave out a report still queued where the next one names each of its limits too. It adds nothing of its own. A client answered 404, as a server of an earlier release answers, MAY send no more usage reports for the instance's life.
- **USAGE-3.** A place that keeps the accounts of the Bot's engine, as the daemon does (interface 12's ACCT-9), counts a report to the account the task started on, and none of a task that is not in hand. It takes the account as refused only where a limit whose window it knows is `limited` in the same report. A place that keeps none takes the reports and answers 204.

## Steps

Since 0.12.0. A step is a call of the task in hand, as interface 12's STEPS-2 has it, which the host reports so the place shows the person of the message what the task does (garam-bot ADR 0117).

- **STEPS-1.** `PUT .../bots/{name}/tasks/{task}/steps` takes a `StepsReport` for a Bot assigned to the instance, and answers 200 with a `StepsAnswer`.
  - **`{task}`** is the task in hand, as TASK-1 names it.
  - **The members.** `steps`, at most 200, each a `StepContent` of interface 12, empty where the report says only that the task's harness was heard of. A step is whole but for its output: a report that names none leaves the output the place holds.
  - **What is refused.** What `CheckSteps` refuses is answered 400 `invalid`, a body over `MaxStepsBody` among it, and nothing of it is taken. A name the place did not assign to the instance is answered 403 `unknown_bot`. Neither a refusal nor a log holds anything of a step.
  - **The client** reports a step as it starts and as it ends, in the order of the bot's task reports, so that it is taken between the task's start and its end. It takes secrets out of a step before it reports it (garam-bot ADR 0117 decision 4) and holds it to interface 12's STEPS-4. One answered 404, as a server of an earlier release answers, sends no more reports of steps for the instance's life.
- **STEPS-2.** A place that keeps a Bot's activity MUST keep the steps of the task in hand for its message (TASK-1's `message`), as interface 12's STEPS-2 and STEPS-4 say, and time them by its own clock. It drops the steps of a task that is not in hand, or that names no message, and answers 200. A step still running when its task ends, or as TASK-5 ends the task in hand, is `cancelled`.
- **STEPS-3.** `watched` is true while somebody reads the message's steps (interface 12's STEPS-3). While it is false the client MAY hold back a running step's output; it reports the output whole at the step's end either way. While it is true it reports the output that came at most once in 2 seconds.
- **STEPS-4.** Since 0.12.0, `AssignedBot`'s `stopMessages` names the messages whose task the Bot is to stop: a message that was stopped after its task began (interface 12's STEPS-4). The place names each until the message is done, and wakes a held read of the assignment when it adds one (ASSIGN-2). The client MUST end the task of a named message that runs, by interface 2's TASK-2, and MUST NOT begin one for it. A message that never began is ended by the place and not named.

## A message's environment

The Bot's owner may give a Bot a value its own code reads, such as an API key, as an environment variable of its harness; the owner sees that use as not protected (garam-bot ADR 0066). The owner's client gives the variables with the message, over interface 12 (MSG-9), and the host takes them for that message's task alone.

- **ENV-1.** `GET .../bots/{name}/messages/{message}/environment` answers 200 `MessageEnvironment`, `{"environment": {<name>: <value>}}`, the variables the place holds for the message `{message}` of the Bot `{name}`, with `Cache-Control: no-store`. `environment` is `{}` where the place holds none, for a message it does not know as for one given without variables, so the answer says nothing of another Bot's messages. A name the place did not assign to the instance is answered 403 `unknown_bot`, a `{message}` not of interface 12's MSG-1 form 400 `invalid`, and the call takes no body and no query parameter (T-2).
- **ENV-2.** The place MUST hold a message's variables in memory alone, from the message's being given until its task is done, the message is taken or the Bot is deleted, and answer them for that Bot's message alone. Neither side may write a value of them to a file, a log, a metric, an event, a status, a task report or a refusal: each MUST NOT. A place that restarts holds none, and answers `{}` for every message given before.
- **ENV-3.** Before it gives the agent adapter a task of a message whose identifier it knows, the client MUST make this call, and MUST give the task exactly the variables answered as interface 2's `environment` (its ENV-1), each time it gives the task. It MUST give no task of the message while the call is answered 401, 429, 503 or another 5xx, or not answered, and MUST repeat it as AUTH-2 and REN-1 time it. A server of an earlier release answers 404, which the client reads as `{}`. It MUST hold the answer in memory only until the task is given, and MUST NOT give the variables to another task. An adapter whose release takes no `environment` is given no task of a message whose environment is not empty: the client ends the message rejected rather than run it without the variables.

- **ENV-4.** Since 0.9.0, the place MUST answer 409 `message_done` for a message whose task has ended at the place, one its client forgot among them (interface 12's MSG-13), and the client MUST give the adapter no task of it and end it. The answer comes before any other refusal that would have the client ask again.

## A message's files

A client of interface 12 may give a message files, each whole, that the Bot's task reads (interface 12's MSG-10, garam-bot ADR 0075). The place keeps them; the host's call has the place put them in the Bot's workspace, where its harness reads them.

- **FILES-1.** `PUT .../bots/{name}/messages/{message}/files` puts the files the place holds for the message `{message}` of the Bot `{name}` in the Bot's workspace and answers 200 `MessageFiles`, `{"files": [{"name": <name>, "type": <type>, "size": <bytes>, "path": <path>}, ...]}`, in the order the client gave them, with `Cache-Control: no-store`. It answers `{"files": []}` where the place holds none, for a message it does not know as for one given without files, and then needs no workspace. The call takes no body and no query parameter (T-2), and is repeatable: a file of the same name is replaced by the same content, and the answer is the same. A name the place did not assign to the instance is answered 403 `unknown_bot`, and a `{message}` not of interface 12's MSG-1 form 400 `invalid`. A workspace that does not run, or a write that fails, is 503 `temporarily_unavailable`.
- **FILES-2.** The place writes each file whole at `/workspace/attachments/<message>/<name>`, in the home of the Bot's first attachment's workspace (interface 12's MEM-1), through interface 3's `WriteFile`, which MUST follow no symbolic link at any component of the path (its FILE-3) and creates the directories (its FILE-4), so that code in the workspace cannot send a file out of the message's directory by planting a link. That holds only on a provider that holds FILE-3: the naru Machine provider does not until naru#455 asks it of the file write (interface 3's mapping), so on a workspace it serves, code in the workspace that has planted a link can send a file to where the link points, and the message's directory does not bound a write. A name is one path component (interface 12's MSG-10), so the path stays in the message's directory. `path` answers that path, `size` the file's length in bytes, and `name` and `type` what the client gave.
- **FILES-3.** Before it gives the agent adapter a task of a message whose identifier it knows, the client MUST make this call, and MUST tell the harness in the task's input where each file answered is. It MUST give no task of the message while the call is answered 401, 429, 503 or another 5xx, or not answered, and MUST repeat it as AUTH-2 and REN-1 time it. It allows the call longer than other calls, since the place writes up to 25 MiB. A server of an earlier release answers 404, which the client reads as no file. A Bot with no workspace to put them in is answered 409 `no_home`, and the client ends the message rejected rather than run it without its files. It MUST refuse an answer whose `path` is not the one FILES-2 gives for its `name`, or whose `name` is no single path component.
- **FILES-4.** Neither side may write a file's name or content to a log, a metric, an event, a status, a task report or a refusal: each MUST NOT. A place that no longer holds a message's files, because its task is done, the message is taken or the Bot is deleted, answers `{"files": []}`. The files the place put in a workspace are the Bot's own from then on: the place does not remove them, and the workspace's volume bounds them.

## A suggestion

Since 0.11.0. Some harnesses say, after a task, what the person might say next (interface 2's SUGG-1). The host hands it to the place, which shows it to the person who gave the message and keeps it nowhere (garam-bot ADR 0118).

- **SUGGEST-1.** `PUT .../bots/{name}/messages/{message}/suggestion` takes a `Suggestion`, `{"text": <text>}`, for a Bot assigned to the instance, and answers 204. `{message}` is the message the task handled. `text` is one line of 1 to 500 bytes that interface 2's `ShowableSuggestion` takes. What `CheckSuggestion` refuses is answered 400 `invalid`, and a name the place did not assign to the instance 403 `unknown_bot`. The place MUST take it only for a message that asked for one and is not done, and answers 204 and drops it otherwise.
- **SUGGEST-2.** The client MUST hand on a suggestion only of a task that completed, and before the task's message is done, so that a reader of a done message finds it. A failed call is not repeated, and a client answered 404, as a server of an earlier release answers, goes on as before.
- **SUGGEST-3.** A suggestion is what was said in a conversation. The place MUST hold it in memory alone, and neither side may write it to a file, a log, a metric, an event, a status, a task report or a refusal: each MUST NOT.

## Drain

- **DRAIN-1.** While a Bot's `drain` is true, its part MUST take no new message for the Bot, from any source, and MUST let the task in hand run to its end and report it (TASK-2). The part keeps running and reporting its availability. When `drain` is absent again, as after interface 12's STOP-8, it takes messages again.
- **DRAIN-2.** A server with a pending stop of a Bot, as interface 12's STOP-6 holds one, MUST answer the Bot with `drain` true while it has a task in hand. Once it has none, by a task's end or the host instance's, it MUST complete the stop and take the Bot from the assignment (interface 12's STOP-7 and STOP-3). A start before then MUST clear `drain`. A stop that waits over the server's own restart is interface 12's STOP-10.
- **DRAIN-3.** Since 0.10.0. Where `resume` names a message, a part that has not taken it MUST take that message though `drain` is true, and no other: its task was begun by an earlier part or host. A part whose source gives it another first MUST NOT give the adapter a task of that one while `drain` is true. Where its source does not give the message, the part takes none, and reports the task it had in hand, if any, as `cancelled`: at once for a source it can ask by identifier, and otherwise after 5 minutes. A message that this client was done with is not taken again, whatever `resume` says.

## Limits

- **LIMIT-1.** The server MUST limit, for each host instance, every request it takes. The check comes right after the credential verifies against keys the server holds, and before anything else is read for it. A request past the limit is answered 429 `temporarily_unavailable` with `Retry-After`, refused requests among them. The limit is the server's to choose, and MUST leave room for REP-2's reports and TASK-2's task reports of every Bot assigned to the instance. It SHOULD leave room beside them for a report of steps every 2 seconds of each task that runs at once (STEPS-3): the client sends again with the next one what was refused.
- **REN-1.** A 429 or 503 carrying `Retry-After` MUST be waited at least that long, at most 60 seconds.

## Secrets

- **SEC-1.** Neither side may write a credential, a proof, a value of a message's environment (ENV-2) or a file's name or content (FILES-4) to a log, a metric, an event, a status or a refusal: each MUST NOT. The server logs a call with the host instance, the call and its outcome, and nothing more. A write of a message's files is bounded by its directory only where the provider holds interface 3's FILE-3 (FILES-2).

## Versioning and compatibility

- **A release of `v1alpha1` may add:**
  - a member of an answer, an `AssignedBot`'s among them;
  - an optional member of a report;
  - a call, which a server of an earlier release answers 404 `not_found`;
  - an error code;
  - an outcome of a task, which TASK-1 takes as it takes any other in an outcome's form;
  - a reason of interface 1's STA-2, which REP-1 takes as it takes any other in a reason's form.

  A client ignores an answer member it does not know (T-2).
- **A new version is required** to:
  - remove or rename anything, or change a path;
  - make a request member, header or query parameter required;
  - change what a status means;
  - answer a change to an assignment in place of the whole of it.

  A new version is served at a new path, beside the earlier one while clients move.
- **A new requirement of the server** that no conforming client relies on, a tightening, is a release. One a client must act on is a new version.
- **VER-1.** Each release has a number, `SpecRelease` in this package, from `0.1.0`, and the `api/` module's tag moves with every release.
- **Release 0.2.0** adds the task call (TASK-1 to TASK-5), `AssignedBot`'s `drain` (DRAIN-1, DRAIN-2) and `Assignment`'s `pc` (PLACE-1).
  - **No host client of release 0.1.0 is built**, so the client rules it adds bind every client that is. A client of 0.1.0 would ignore `drain` and `pc` (T-2).
  - **A client of 0.2.0 at a server of 0.1.0** is answered 404 for a task and does not repeat it (TASK-3), and reads neither member.
- **Release 0.3.0** adds `Task`'s `message` (TASK-1), which interface 12's tool calls name their task by (ADR 0061).
- **Release 0.4.0** adds a message's environment (ENV-1 to ENV-3), a call, and the values of SEC-1 (ADR 0066).
  - **A client of 0.4.0 at a server of 0.3.0** is answered 404 for the call and gives each task no environment, which is what that server holds. The daemon serves this interface and runs its client in one binary, so the two move together.
  - **A client of 0.3.0 at a server of 0.2.0** is answered 400 for a task that carries `message`, and does not repeat it (TASK-3): the task is missing from the Bot's activity. The daemon serves this interface and runs its client in one binary, so the two move together.
- **Release 0.5.0** adds a message's files (FILES-1 to FILES-4), a call, and the code `no_home` (ADR 0075).
  - **A client of 0.5.0 at a server of 0.4.0** is answered 404 for the call and gives each task no file, which is what that server holds: a message of interface 12's 0.12.0 reaches a daemon that serves 0.5.0 of this interface, since the daemon serves both in one binary.
- **Release 0.6.0** adds a task's items (ITEM-1 to ITEM-4), a call (garam-bot ADR 0088).
  - **A client of 0.6.0 at a server of 0.5.0** is answered 404 for an item and does not repeat it (ITEM-3): the Bot's activity holds no items, which is what that server keeps. The daemon serves this interface and runs its client in one binary, so the two move together.
- **Release 0.7.0** adds what a task's harness says of its account's usage limits (USAGE-1 to USAGE-3), a call (garam-bot ADR 0112).
  - **A client of 0.7.0 at a server of 0.6.0** is answered 404 for it and does not repeat it (USAGE-2). The daemon serves this interface and runs its client in one binary, so the two move together.
- **Release 0.8.0** adds `AssignedBot`'s `wake` (ASSIGN-4). A client of 0.7.0 ignores it (T-2), and a client of 0.8.0 at a server of 0.7.0 reads none: either waits as before. The daemon serves this interface and runs its client in one binary, so the two move together.
- **Release 0.9.0** adds the code `message_done` (ENV-4), so that a message removed while its client holds it never runs (garam-bot ADR 0113).
  - **A client of 0.8.0 at a server of 0.9.0** takes the refusal as a failure and asks again, so it gives the adapter no task of the message. The daemon serves this interface and runs its client in one binary, so the two move together.
- **Release 0.10.0** adds `AssignedBot`'s `resume` (DRAIN-3, garam ADR-0395). A client of 0.9.0 ignores it (T-2) and takes no message while it drains, so the server's stop then waits as interface 12's STOP-10 bounds it. The daemon serves this interface and runs its client in one binary, so the two move together.
- **Release 0.11.0** adds a message's suggestion (SUGGEST-1 to SUGGEST-3), a call (garam-bot ADR 0118).
  - **A client of 0.11.0 at a server of 0.10.0** is answered 404 for it and the Bot's message is done without a suggestion. The daemon serves this interface and runs its client in one binary, so the two move together.
- **Release 0.12.0** adds the report of a task's steps (STEPS-1 to STEPS-3), a call, and `AssignedBot`'s `stopMessages` (STEPS-4).
  - **A client of 0.12.0 at a server of 0.11.0** is answered 404 for a report of steps and sends no more (STEPS-1). **A client of 0.11.0 or earlier** reports none and ignores `stopMessages` (T-2), so a stopped message of its Bot runs on. The daemon serves this interface and runs its client in one binary, so the two move together.
- **Release 0.13.0** adds HOST-2, a host given its one Bot as a file. No call and no member is added.
  - **A client of 0.13.0 at a server of 0.12.0 or earlier,** or at a place that serves no such interface, is answered 404 and its Bot runs on. **A client of an earlier release** asks for its assignment, as before.
- **A deprecated element** is marked so here and in its Go doc comment, stays in its version, and is removed only by a new version.
- **The first stable version, `v1`,** needs two production implementations passing the suite: the daemon and the cluster connector.

## Open questions

- **A credential at a PC** is decided with the daemon, as interfaces 6 and 7's are (ADR 0039).
- **The termination reason** REP-3 writes for a stopped host is the place's own. Whether interface 1 names the reasons a place may write for one is not decided.
