# Agent v1alpha1

The normative specification of garam-bot's interface 2, the agent, at version `v1alpha1`: the protocol between a bot's process and the adapter that runs an agent harness, such as Claude Code or Codex, inside the bot's workspace. The key words MUST, MUST NOT, SHOULD and MAY are used as RFC 2119 defines them. The schemas are `openapi.yaml` beside this file. The conformance tests are `conformance.md` beside this file.

## Contents
- Scope and implementations
- Transport
- Authentication
- Sessions
- Tasks and events
- Model and tools
- Services
- The task's environment
- Credentials in the workspace
- Versioning and compatibility
- Open questions

## Scope and implementations

- **The bot is the unit, and the agent is its harness** (ADR 0031). The bot's process runs outside the workspace and holds the bot's identity, memory, permissions and mailbox. The harness runs inside the workspace and does the work.
- **The adapter** is the program in the workspace image that serves this protocol and drives one harness. The caller is the bot's process, at the execution place, which reaches the adapter through interface 3's `Dial`.
- **One brain per session.** A session runs one harness. Another agent a bot works with is an MCP tool of the session, not a second harness in it.
- **What the protocol carries:** a session (who the bot is, its instructions, where its model and its tools are), the tasks the bot gives it from its mailbox, and the events the harness produces. Through the events the bot's process keeps the bot's memory, so the memory belongs to the bot and not to the harness.

The package's types are the schema, and `check.go` holds the rules every adapter applies (`CheckSession`, `TaskRequest.Check`).

| Implementation | Harness | State |
|---|---|---|
| `agentfake` | none: it echoes a task's input and calls no model | the reference implementation, built, passing the suite |
| claude-code | Claude Code | first production implementation, `internal/claudeadapter/`, built; passes the suite against its image with `make test-claude-code` |
| codex | Codex, through `agentclientprotocol/codex-acp` | second production implementation: the ACP bridge, `internal/acpadapter/`, which drives any ACP agent as its harness (garam-bot ADR 0048), run as `acp-adapter codex`; built; passes the suite with the real agent and stand-ins of its provider and a tool with `make test-acp-engines` |
| opencode | opencode, `opencode acp` | the ACP bridge, `acp-adapter opencode`; built; passes the suite as Codex does |
| antigravity | Google Antigravity, `agy acp` | the ACP bridge, `acp-adapter antigravity`; built; reaches its model only with the user's login (`model.userLogin`), so its run is a PC's |

The first two implementations the suite runs against are `agentfake` and the claude-code adapter.

## Transport

- **T-1.** The adapter MUST serve HTTP/1.1 on port `Port`, 7700, of the workspace, with every operation under `PathPrefix`, `/agent/v1alpha1/`. The caller reaches it only through interface 3's `Dial`, so the provider carries the connection. The adapter opens no listener beyond that port except loopback-only proxies that forward solely to `model.baseUrl`, the session's tool URLs and its tools' sockets (TOOL-3). Each binds 127.0.0.1 on a port the kernel picks, refuses any upstream but the one configured and follows no redirect, reads its key or token file for each request, and logs neither a key, a token nor a header. Anything in the workspace can reach those loopback ports, which grants it no more than the key and token files it can already read: the adapter and its harness run as one numeric user, so the harness can read those files too.
- **WIRE-1.** Bodies are JSON. The adapter MUST refuse a request body naming a member it does not know with 400 `invalid`, so a caller newer than the adapter learns that its member was not taken. The caller MUST ignore a member it does not know in an answer.
- Every refusal is `ErrorBody`, `{"error": <code>, "message": <text>}`. The codes are `Code`'s. A caller acts on the HTTP status when it does not know the code.

| Call | Meaning |
|---|---|
| `GET .../info` | The harness's name and version, and the release the adapter implements (INFO-1). |
| `PUT .../sessions/{session}` | Start a session with a `SessionSpec`. 201 created, 200 the same spec, 409 `conflict` another spec, 409 `busy` another session lives (SES-1). |
| `GET .../sessions/{session}` | The session's spec and state (SES-2). |
| `DELETE .../sessions/{session}` | End the session, stopping its task. 204, idempotent (SES-3). |
| `POST .../sessions/{session}/tasks` | Give the harness a `TaskRequest`. 202 (TASK-1). |
| `POST .../sessions/{session}/tasks/{task}/stop` | Stop the task. 202 (TASK-2). |
| `GET .../sessions/{session}/events?after=<seq>&wait=<seconds>` | The session's events after `after`, holding up to `wait` seconds for one (EVT-1). |

## Authentication

- **AUTH-1.** Every request MUST carry `Authorization: Bearer <token>`, where the token is the content of `TokenPath`, `/run/garam-bot/agent/token`, in the workspace, surrounding white space removed. The adapter MUST read the file at each request and MUST answer a request without that token with 401 `unauthorized`.
- The caller makes the token, at least 128 bits from a cryptographically secure source, and writes it with interface 3's `WriteFile` before it first reaches the adapter. It replaces it at least every hour, as it does the other tokens (CRED-1), so a token read out of the workspace is worth an hour at most. It is the workspace's own and grants nothing outside it: it is not a garam credential.
- The token, not the connection, is the bar. A provider may serve the adapter's port to more than the caller: mvm-proxy serves a Machine's services to whoever reaches it (interface 3's DIAL-1).

## Sessions

- **INFO-1.** `GET .../info` MUST answer the harness's name, which a Bot's `spec.agent.harness` names, its version, and the `SpecRelease` the adapter implements.
- **SES-1.** A session is identified by the caller with a DNS label. `PUT` is idempotent by identifier: the same spec answers 200, another 409 `conflict`. An adapter holds one session at a time, and MUST answer a `PUT` for another identifier while one lives with 409 `busy`. It MUST refuse with 400 `invalid` a spec that `CheckSession` refuses: no bot name, a model or tool URL that is not absolute `http` or `https`, a `model.userLogin` given with `model.baseUrl` or `model.keyFile`, a key or token file that is not an absolute, clean path, a tool name empty or repeated, a tool that names both a URL and a socket, or a socket that is not an absolute, clean path, a `trustFile` for a tool named by its socket, or a working directory that is not an absolute, clean path.
- **SES-2.** `GET` answers the session's identifier, spec and state, `idle` or `working` with its task, and MUST answer an identifier it does not hold with 404 `not-found`.
- **SES-3.** `DELETE` ends the session, stopping its task, and is idempotent. Afterwards `GET` MUST answer 404 and a new session MUST be taken.
- The adapter starts the harness for a session in `workingDir`, interface 3's data volume `/workspace` when empty, with `instructions` as its system prompt or its equivalent.

## Tasks and events

- **TASK-1.** A task is identified by the caller, 1 to 128 of `[A-Za-z0-9._-]`, and carries one or more inputs from the bot's mailbox. `POST` is idempotent by identifier: the same body answers 202 and runs nothing a second time, and another body MUST be answered 409 `conflict`. A body that differs only in `environment` is the same body: it answers 202 and the task keeps the environment it was first given (ENV-1). One task runs at a time, and a `POST` of another while one runs MUST be answered 409 `busy`.
- **TASK-2.** A stop of a running task MUST end it, with the outcome `stopped`. A stop of a task that has ended answers 202 and changes nothing, and one of a task the session does not hold is 404.
- **EVT-1.** A session's events are numbered from 1 without a gap, in the order they happened. A read answers the events after `after`, 0 when absent, oldest first, with `next`, the number to read after next. When none is there, the adapter MUST hold the read up to `wait` seconds, 0 to `MaxWait` (50) and 50 when absent, and answer as soon as one is added. A `wait` outside that range is 400 `invalid`. The events live as long as the session.
- **EVT-2.** Every task the adapter took MUST end with exactly one `taskDone` event, its last, whose outcome is `completed`, `failed` or `stopped`, with a reason for the last two.
- **MEM-1.** The adapter MUST report the harness's answers as `message` events and its tool calls and their results as `toolCall` and `toolResult` events, each naming its task. The bot's process keeps the bot's memory from them.
- **SUB-1.** Since 0.10.0. Where the harness runs a subagent of its own, a worker it hands part of the task to, the adapter MUST say so: the `toolCall` that starts the subagent carries `call.agent`, the subagent's name as the harness names its kind (claude-code's `subagent_type`, `general-purpose` where the call names none), never its prompt; every event the subagent's own run makes carries `parent`, the `id` of that call; and the call's `toolResult` ends the subagent, failed where `isError`. An event of the harness's own carries no `parent`, and a harness that reports no subagent, as an ACP agent does not, has its adapter set neither member. The bot's process lists the subagent as one of the task's items (interface 9's ITEM-1) and keeps a subagent's `message` events out of the task's answer (garam-bot ADR 0088).

## Model and tools

- **MODEL-1.** Where the harness's model requests go depends on the place. Credentials live only where the bot runs, and garam never holds them (the decision of 2026-12-05 recorded at `garamsh/discussions` discussion 6, comment 20148565).
  - **Through the egress gateway,** where `model.userLogin` is absent or false. The harness MUST send its model requests only to `model.baseUrl`, the LLM listener of the place's egress gateway, carrying as its key the placeholder in `model.keyFile`, read again for each request. The placeholder is what the place's model route gives the workspace: the gateway replaces it with the route's own key, which never enters the workspace, and passes the request on only for the models the route allows the bot (bot ADR 0096). The adapter MUST NOT give the harness any other model credential, and the harness's login, a subscription's among them, is not used.
  - **With the user's login,** where `model.userLogin` is true. The harness MUST use the user's own login, such as Claude Code's subscription or key, and not the egress gateway's listener, and the adapter MUST NOT give the harness any other model credential or a model endpoint. `model.name` still names the model. Where the login comes from depends on the adapter's environment, which the place sets:
    - **The place's token file, removed after release 0.9.0.** Release 0.6.0 let the adapter's environment name `CLAUDE_CODE_OAUTH_TOKEN_FILE`, a file of the place's login token. An adapter built after release 0.9.0 reads no such file and sets no `CLAUDE_CODE_OAUTH_TOKEN`: a place that names the variable gets it ignored. The Claude Code login of the place's account is a configuration folder the place binds into the workspace, `CLAUDE_CONFIG_DIR` naming it, and the harness reads its own sign-in there; the adapter neither supplies nor reads it (ADR 0077).
    - **The user's own setup,** where the place gives no configuration folder, and at every release before 0.6.0. Neither the caller nor the adapter supplies or reads the login: the harness finds it as the user set it up.
    - **A place** names the file only to an adapter of release 0.6.0 or later, since an earlier one does not read it.
  - **The caller** MUST set `model.userLogin` only at a PC, the daemon's place on its user's own computer. At a cluster, model calls go only through the place's egress gateway, with an API key in that cluster's secret store that the gateway alone holds and the workspace never sees, which may be the organization's own. A subscription login is not accepted there, under the provider's terms.
  - **An adapter that cannot use a user's login** MUST refuse a spec with `model.userLogin` true with 400 `invalid`.
  - **A caller sends it** only to an adapter whose `specRelease` is 0.4.0 or later.
  - **History.** The decision of 2026-11-24 (the same discussion, comment 19858505) had every model call billed by API through the gateway and used no subscription login at any place. The decision of 2026-12-05 changes that for a PC.
- **MODEL-2, removed in release 0.11.0.** Releases 0.2.0 to 0.10.0 let a session name `model.trustFile`, the roots of interface 5's model gateway. The egress gateway takes a model request at the listener the place gives, and an adapter of 0.11.0 refuses the member (WIRE-1).
- **The egress gateway's listener and the tool servers are reached by the workspace's egress.** Their URLs are addresses the workspace's egress rules allow (interface 3's NET-1), so the place runs them where its workspaces can reach them. With `model.userLogin`, the harness reaches its provider itself, so the egress has to allow that.
- **TOOL-1.** The harness's tools are the MCP servers of `tools`, over MCP's Streamable HTTP transport, and the harness's own tools inside the workspace (its file edits and its shell). The adapter MUST NOT configure an MCP server the session does not name. Each request to a server carries the token in its `tokenFile`, read again for each request.
- **TOOL-2.** Where a tool's `trustFile` is given, the adapter and its harness MUST verify that tool's `url` against the roots in that file alone, and MUST read the file again when it changes. A file that cannot be read, or holds no certificate, sends no request on to that server. Without it, the system's roots verify the server.
  - **What the file is.** The caller writes it from the roots the place gives for its tool proxy (interface 7's TRUST-2), and rewrites it with the tokens.
  - **A caller sends it** only to an adapter whose `specRelease` is 0.3.0 or later.
- **TOOL-3.** A tool MAY name its server by `socket` in place of `url`: the absolute path in the workspace of a Unix socket whose root, `/`, is the server's MCP endpoint, as interface 8's controller mode serves a controller-mode tool at a socket its place binds into the workspace (interface 3's SOCK-1). The adapter MUST send each of that tool's requests to the socket, at its root, with the token of its `tokenFile` as TOOL-1 says, and nowhere else. A harness that reaches MCP servers by URL alone is given a loopback proxy of T-1 that forwards to the socket. Such a tool has no `trustFile`: the socket is no network, and nothing verifies it.
  - **Why a socket.** A workspace may have no network at all, as each Bot's workspace at a PC has unless the Bot declares egress, and a socket in the workspace's file system reaches the place with none (garam-bot ADR 0063).
  - **A caller sends it** only to an adapter whose `specRelease` is 0.7.0 or later.
- **One Tool interface, three ways of authenticating, all outside the workspace.** Every tool reaches the harness as one MCP server URL with a token file, whatever it is. What the tool itself authenticates with is decided at the execution place, where the bot's process, or a proxy of its own, holds it and adds it to each call:
  - `garam`: a short-lived token garam issues for the bot and the tool, narrowed to the bot's scope (`docs/architecture/bot-system.md` §External apps, garam-bot#1208);
  - `secretRef`: a secret the declaration names by reference (interface 1's SEC-1), read at the place;
  - `federated`: a token exchanged at the tool's own issuer for the bot's.

  A tool is not a resource of its own: there is no Connection kind here or in garam. An organization's installation of garam's app for a service, and each bot's grant to use it, are garam IAM's (`docs/architecture/bot-system.md` §External apps).

## Services

A service is reached by the harness directly, with the service's own client in the workspace, not as an MCP server (ADR 0054): codehub, the bots' code repository, has no MCP server (codehub's ADR 0026).

- **SVC-1.** For each entry of `services`, the adapter MUST present the service to its harness as this table states for its `name`, and MUST NOT give the harness any other credential for it. A service is reached through the egress gateway's connection of the service's name: the caller obtains, exchanges and writes no token for it, and the workspace holds none (CRED-1).

  | `name` | The adapter presents it as |
  |---|---|
  | `codehub` | codehub's CLI `ch` on the harness's `PATH`, with `CH_SERVER` the entry's `url` and `CH_TOKEN_FILE` a file of the adapter's own in the harness's environment, and none of `ch`'s exchange settings (`CH_EXCHANGE_*`). The harness may call codehub's HTTP API itself with the same token. |

  - **The placeholder** is the entry's `placeholder`: 1 to `MaxPlaceholderBytes` visible ASCII characters (`CheckSession`), which the place named for the service in interface 7's WS-1 `services` and the caller passes on unchanged, `{{connection:<name>}}` at a PC and `{sandbox-route:<name>}` at a cluster. The adapter holds no placeholder of its own and writes the entry's, in a file in its session's own folder, never under interface 7's token directory. It names a route and is no secret: the egress gateway puts the bot's token for the service in its place on the request, as it does the model's placeholder (MODEL-1).
  - **A service the place does not reach** has no entry: where the place's egress gateway has no route for the service, the caller names it to no adapter and writes no file for it, and interface 7's WS-1 answers it absent. It is never given a file holding a token or a dummy value, so its client fails at once rather than send a request the service answers 401. A client that reads it sends nothing the workspace could use anywhere else.
  - **The service and its object store are reached by the workspace's egress,** as the egress gateway's listener is: `ch` moves object bytes to presigned URLs of codehub's object store, so the place's egress rules (interface 3's NET-1) allow that store's host as well as `url`'s.
- **SVC-2.** `info` answers in `services` the names the adapter presents, and the adapter MUST refuse with 400 `invalid` a session naming any other. A caller names a service only to an adapter that answers it.
  - **A caller sends `services`** only to an adapter whose `specRelease` is 0.5.0 or later.

## The task's environment

A bot whose code must hold a value its owner gave it, such as an API key its own program reads, is given that value as an environment variable of its harness. The owner sees such a use as not protected: everything the harness runs can read the value and send it on (garam-bot ADR 0066).

- **ENV-1.** A task MAY carry `environment`, an object of variable names to values. Each name is a letter or `_`, then letters, digits or `_`, at most 128, and is not reserved (below); at most `MaxEnvironmentVariables` (64) are named; names and values together hold at most `MaxEnvironmentBytes` (64 KiB); no value holds a NUL. The adapter MUST refuse a task that breaks one of these with 400 `invalid`, naming no value (`CheckEnvironment`). The reserved names are those the harness or its model, tools and services depend on, which an owner's grant can neither set nor redirect: every name beginning `ANTHROPIC_`, `CLAUDE_`, `GARAM_` or `CH_`; every name ending `_PROXY` or `_proxy`; every name beginning `LD_` or `DYLD_` (the dynamic loader's), `GIT_` (git's, whose `GIT_SSH_COMMAND`, `GIT_CONFIG_*` and `GIT_EXEC_PATH` run commands), `PYTHON` (Python's) or `npm_config_` and `NPM_CONFIG_` (npm's configuration); the shell's and the account's `NODE_OPTIONS`, `NODE_PATH`, `BASH_ENV`, `ENV`, `SHELLOPTS`, `BASHOPTS`, `PS4`, `PROMPT_COMMAND`, `IFS`, `PATH`, `HOME`, `USER`, `LOGNAME`, `SHELL`, `TMPDIR`, `GCONV_PATH` and `GLIBC_TUNABLES`; the interpreters' `PERL5OPT`, `PERL5LIB`, `PERLLIB`, `PERL5DB`, `RUBYOPT`, `RUBYLIB`, `JAVA_TOOL_OPTIONS`, `_JAVA_OPTIONS`, `JDK_JAVA_OPTIONS` and `CLASSPATH`; what a tool runs, reads its configuration from or signs in through, `EDITOR`, `VISUAL`, `PAGER`, `XDG_CONFIG_HOME` and `SSH_AUTH_SOCK`; and whom it trusts, `SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE` and `CURL_CA_BUNDLE` (`ReservedEnvironmentName`, garam-bot ADR 0087); a bot's own code names its key another way. The reserved names are a boundary, so a release MAY add to them as a fix, without a new version: the place that holds the owner's values gives no message under a grant made before a name was added, naming the variable and never its value, and shows its owner the grant as refused, to rename or take back. The place that holds the owner's values refuses such a grant when it is made. It MUST give the harness process that runs the task each variable, so the processes the harness starts inherit it, and MUST NOT give it to a task that does not carry it. A variable the adapter sets itself for the harness, those of MODEL-1, SVC-1 and its own, keeps the adapter's value: `environment` cannot redirect the harness's model, tools or services. A harness process that outlives a task, as an ACP agent does, MUST be started again for a task whose environment differs from the one it was started with.
- **ENV-2.** The adapter MUST hold a task's environment in memory alone, for that task, and MUST NOT write any value of it to a file, a log, an event, an answer or a refusal. A session's spec does not hold it, so `GET` of a session never answers it.
- **A caller sends it** only to an adapter whose `specRelease` is 0.8.0 or later, since an earlier one refuses the member (WIRE-1); a task whose environment it cannot give is not given to such an adapter.
- **WMODEL-1.** A task MAY carry `model`, at most 128 of the characters MODEL-1 of interface 1 allows. The adapter MUST run that task on it in place of the session's `model.name`, and the next task that carries none on the session's again. An adapter that cannot choose a model MUST answer the task's events with a failed end naming the harness and the model rather than run on another; one given a malformed name answers 400 `invalid` (`TaskRequest.Check`). The member is in the task's body but not in what TASK-1 compares, so a task given again with another model is the same task. A caller sends it only to an adapter of 0.8.0 or later (WIRE-1).

## A Bot's home

- **HOME-1.** A session MAY carry `home`: the Bot's definition, `soul` (`SOUL.md`), `instructions` (`INSTRUCTIONS.md`) and `config`, files of the harness's own configuration, each a `path` relative to its configuration folder and its `content`. A session with `home` MUST NOT carry `workingDir` or `instructions` of its own: the home is where the harness works, and its instructions are the home's (`CheckSession`). A `config` path is clean and relative, and no path repeats (`CheckSession`); which paths a harness takes is its own: each lies under a root of `HomeConfigRoots` for the adapter's harness, a file root named alone and a directory root with its files beneath it (`Home.CheckConfig`, which an adapter's check calls): `claude-code` has `settings.json`, `CLAUDE.md`, `skills`, `agents`, `commands`; `codex` has `AGENTS.md`, `skills`; `opencode` has `agents`, `commands`. A file the adapter writes itself to reach the egress gateway is no root (codex's `config.toml`, opencode's `opencode.json`). An adapter that carries `home` and has no folder of the Bot's own for its harness MUST refuse a non-empty `config` with 400 `invalid` rather than drop it (ADR 0074 decision 4). At each task's start the adapter MUST write the definition, replacing a link at the path of each file it writes (and at each root of the harness's `HomeConfigRoots`) rather than following it, `SOUL.md` and `INSTRUCTIONS.md` at the root of its working root (`/workspace`) and each root of the harness's `HomeConfigRoots` in the harness's configuration folder, replaced whole by the definition's and empty where it names none; the harness's own state there is not touched. It does not replace a link at a folder above those paths, the working root, the configuration folder or `repo`: the adapter and the harness run as one user, so the Bot can already write what the adapter can, and the replacing guards the daemon's and the owner's reads of the volume, not the adapter. The configuration folder is the harness's own `CLAUDE_CONFIG_DIR`: with the user's login (MODEL-1) it is the one the place gives the adapter, and through the gateway it is `/workspace/.claude`, both on the Bot's volume (ADR 0059 decision 1), so sessions and transcripts stay with the volume; through the gateway the harness's `HOME` is `/workspace/.home` likewise. The ACP adapter's folder is its profile's, in the session's own folder (not the volume), written afresh at each start of the agent beside the gateway's configuration: codex's `CODEX_HOME` and opencode's `OPENCODE_CONFIG_DIR`; under the user's login its agent has the user's own, which the Bot's files do not replace, and antigravity names none, so each refuses a non-empty `config`. It builds the system prompt from the session, never from the files on disk.
- **HOME-2.** Under `home` each task starts a new conversation in a worktree of its own. The adapter makes `repo` the first time, a repository with one empty commit on `main`, and for each task `tasks/<task-id>`, a worktree on a new branch `task/<task-id>` from `main`; a task given again works in the worktree it has. It gives the harness, at the conversation's start, the SOUL, the instructions, then `MEMORY.md` where it exists, read without following a link and at most 1 MiB, and the path of `memory/`, presented as notes the Bot wrote itself, with less authority than the SOUL and the instructions.
- **HOME-3.** Under `home` a task's identifier is also a safe path component and branch name (`TaskRequest.CheckHome`):
  - it does not begin with `.` or `-`, holds no `..`, and does not end in `.` or `.lock`;
  - the adapter MUST refuse any other with 400 `invalid`, and the caller rejects such a message before it gives it;
  - a caller sends `home` only to an adapter whose `specRelease` is 0.9.0 or later, since an earlier one refuses the member (WIRE-1); an adapter that makes no home answers 0.8.0, as the ACP adapter did until garam#2670;
  - the ACP adapter makes one ACP session for each task, in the task's worktree, and starts its agent again for each, which writes the gateway's configuration afresh in the session's own folder, not on the volume; the home's prompt is the session's system prompt where the agent takes one and the prompt's first block where it does not; its `HOME` is `/workspace/.home` through the gateway;
  - it writes `config` files only into its profile's folder through the gateway (HOME-1, garam#2686) and refuses them otherwise.

## Credentials in the workspace

- **CRED-1.** The caller puts no secret into a workspace's files. The caller MUST NOT write any credential into it but the tokens this protocol names: the adapter's token, the model's key and the tool tokens. It MUST NOT write a token for a service. Each token MUST live at most an hour, and the caller rewrites it before it expires. The model's key is a placeholder that reaches nothing but the egress gateway's listener for this workspace, so it has no lifetime of its own, and the caller rewrites it with the tokens, as the place answers it then. The bot's own token is an RFC 8693 exchange made at the place (`docs/architecture/bot-system.md` §Authentication, garam-bot#1208), and stays there.
  - **A service has no token** in the workspace. Its client sends the placeholder the place named, and the place's egress gateway puts the bot's token for it in place on the request (SVC-1, bot ADR 0108).
- **A task's environment** (ENV-1) is the owner's choice for the bot, at the place that holds the owner's values, and reaches the harness's processes alone, never a file of the workspace, so CRED-1 does not bind it. Its value lives as long as the owner gives it: taking it back leaves it out of the next task.
- **A user's login** (MODEL-1) is the user's own, at a PC alone. Where the harness needs it inside the workspace, the place puts it there, never the caller, and where the place names its token file the adapter gives it to the harness process for the session alone (release 0.6.0), so CRED-1 does not bound its lifetime.

## Versioning and compatibility

- **A release of `v1alpha1` may add** an operation, an optional member of a request, a member of an answer, an event type, a session state, an error code, or an optional input the place gives the adapter's environment, whose absence keeps what the earlier release did. An adapter refuses a request member it does not know (WIRE-1), so a caller sends a member only to an adapter whose `specRelease` names it, and a place sets an input only for an adapter whose `specRelease` names it.
  - **Release 0.2.0** adds `model.trustFile`, an optional member of a request (MODEL-2).
  - **Release 0.3.0** adds a tool's `trustFile`, an optional member of a request (TOOL-2).
  - **Release 0.4.0** adds `model.userLogin`, an optional member of a request, whose absence keeps the gateway. With it, `model.baseUrl` and `model.tokenFile` are absent (MODEL-1).
  - **Release 0.5.0** adds `services`, an optional member of a request (SVC-1), `info`'s `services`, a member of an answer (SVC-2), and the service tokens of CRED-1.
  - **Release 0.12.0** removes a service's `tokenFile` and `ServiceTokenDir`, and the service tokens of CRED-1: a service is reached through the egress gateway (SVC-1, bot ADR 0108). It adds the service's `placeholder`, which the place names, since a cluster's gateway replaces `{sandbox-route:<name>}` and a PC's `{{connection:<name>}}`, so no adapter holds the form. The removal is made before the first release, as release 0.11.0's was, where the rule below would otherwise ask a new version: every caller and adapter is built in this repository, a caller names a service only to an adapter of 0.12.0 or later, and an earlier adapter would refuse a service without a `tokenFile` (WIRE-1).
  - **Release 0.6.0** adds `CLAUDE_CODE_OAUTH_TOKEN_FILE`, an optional input of the adapter's environment that names the file of the place's login token; its absence keeps the user's login of release 0.4.0 (MODEL-1). It is no member of a request: the place, not the caller, puts the login in the workspace.
  - **The release after 0.9.0** removes `CLAUDE_CODE_OAUTH_TOKEN_FILE`, the optional input release 0.6.0 added, because the place no longer keeps a token for the adapter to read: a Claude account is a configuration folder the harness signs in to itself (ADR 0077). An adapter that sets none of it stays conformant to every release it claimed; a place that still sets the variable gets it ignored, and no request member changed.
  - **Release 0.7.0** adds a tool's `socket`, an optional member of a request, in place of its `url` (TOOL-3).
  - **Release 0.8.0** adds a task's `environment`, an optional member of a request (ENV-1, ENV-2, garam-bot ADR 0066), and its `model` (WMODEL-1, ADR 0071).
  - **Release 0.9.0** adds the session's `home`, an optional member (HOME-1 to HOME-3, ADR 0059).
  - **Release 0.10.0** adds an event's `parent` and a tool call's `agent`, members of an answer (SUB-1, ADR 0088). A caller of an earlier release ignores both (WIRE-1), and reads a subagent's events as the harness's own, as it did.
  - **Release 0.11.0** removes `model.tokenFile` and `model.trustFile`, the token and roots of interface 5's model gateway, and adds `model.keyFile`, the placeholder the egress gateway's listener takes (MODEL-1, bot ADR 0096). garam runs no model gateway, so interface 5 is retired with them. The removal is made before the first release, where the rule below would otherwise ask a new version: every caller and adapter is built in this repository, a caller sends `keyFile` only to an adapter of 0.11.0 or later, and an earlier adapter refuses it (WIRE-1).
- **A new version is required** to remove or rename anything, make a member required, tighten a rule of `check.go`, or change what an operation means, its idempotency or the state it leaves after a failure. A new version is served at a new path, beside the earlier one while callers move.
- **VER-1.** Each release has a number, `SpecRelease` in this package, from `0.1.0`, which `info` answers, and the `api/` module's tag moves with every release.
- **VER-2.** A caller MUST skip an event type it does not know, and read a session state it does not know as `unknown`. This is what makes adding either a compatible release.
- **A deprecated element** is marked so here and in its Go doc comment, stays in its version, and is removed only by a new version.
- **The first stable version, `v1`,** needs two production implementations passing the suite: the claude-code and codex adapters.

## Open questions

- **The terms of service of wrapping Codex.** Billing is decided: by API through the gateway, with no subscription login (comment 19858505), except at a PC, where the harness uses the user's own login (MODEL-1). For Claude Code the check is recorded on garam-bot#1210: an organization's own API key through the gateway is the one mode this version supports, under the Commercial Terms, with the binary unmodified and its built-in authentication neither removed nor disabled. Whether garam may pay for a bot's usage itself is not decided and nothing here builds it. The user's login at a PC is not part of that check. The Codex adapter's issue checks its own before it ships.
- **Density.** How many workspaces, and so how many harnesses, an execution place runs at once is not measured. The PC daemon's and the cluster's targets wait for a measurement.
- **Several sessions in one adapter.** This version holds one. A workspace shared by bots (interface 1's `SharedRead`) does not need more, since each bot has its own workspace for its harness.
- **Events past a session.** The events live as long as the session. A bound on how many it keeps, with 410 for a cursor before it, is an addition.
- **Approvals.** A harness that asks before a tool call is answered by the session's permissions, which the bot's process enforces at its tool proxy. The ACP bridge answers an ACP agent's permission request with `allow_once` for the same reason (garam-bot ADR 0048). An event that asks the bot's process to approve a call is an addition.
