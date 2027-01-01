# daemon v1alpha1

The local API of `garam-bot daemon`, interface 12: how a program on the same computer reads and drives the daemon's place. Clients include the PC app, a controller's connector, the CLI and a third party's own tool. Decided in ADR 0053, and the place's login by ADR 0058. Its context is set by ADR 0039 (the daemon), ADR 0046 and ADR 0047 (availability and the host child), ADR 0050 (a Workspace on its own) and ADR 0051 (controllers and their bindings).

The key words MUST, MUST NOT, SHOULD and MAY are used as RFC 2119 defines them. Each requirement carries an identifier for the server suite and the client suite to cite; `conformance.md` maps each test to the requirements it holds. The Go types of the schemas below are in `types.go` beside this file.

## Status and tier

- **Version:** `v1alpha1`, pre-stable. `SpecRelease` is 0.69.0 (VER-1). 0.2.0 adds a Bot's activity (ACT-1 to ACT-8) and stopping after the current task (STOP-5 to STOP-10). 0.3.0 lets the admitted uids change while the daemon runs (T-4) and lets an admitted uid reach the socket by a POSIX ACL entry (T-3). 0.4.0 adds the place owner's login to a harness's own account, the sessions that sign it in, and each Bot's auth kind (LOGIN-1 to LOGIN-9, OBJ-9, ADR 0058). 0.5.0 adds messages: a client gives a Bot a message, reads how its task ended and takes it (MSG-1 to MSG-8, ADR 0060). 0.6.0 adds tools: the place owner's client serves a Bot the tools it declares in controller mode, takes its calls and answers them (TOOLS-1 to TOOLS-5, CALL-1 to CALL-10, ADR 0061). 0.7.0 adds a Bot's memory: the place owner reads `MEMORY.md` and the files of `memory/`, and changes or forgets one line of one (MEM-1 to MEM-8, ADR 0065). 0.8.0 adds a message's environment: the client gives, with a message, the variables its task's harness is given, which the daemon holds in memory alone (MSG-9, ADR 0066). 0.9.0 adds the device sign-in: a login session of an engine whose own login shows a code carries it as `userCode` and ends by itself (LOGIN-10, ADR 0068). 0.10.0 adds engine accounts: a place keeps more than one login of an engine, and the daemon moves a Bot to the next when one reaches its usage limit or is refused (ACCT-1 to ACCT-4, ADR 0070). 0.11.0 lets a session sign in a further account of an engine, or sign an expired one in again (ACCT-5). 0.12.0 lets a message carry files, which the Bot's task is given in its workspace (MSG-10, ADR 0075). 0.13.0 lets a message answer when its task began (MSG-11). 0.14.0 has the place answer whether the host sandbox runs in developer mode (PLACE-2, ADR 0078). 0.15.0 lets a login session of `claude-code` name a Bot and sign in that Bot's own workspace (LOGIN-11, ADR 0079). 0.16.0 lists every Bot's sign-in session in the login (LOGIN-12, ADR 0079). 0.17.0 has a Bot's declared `auth` decide its `authKind` before the place's login does (OBJ-9, ADR 0081). 0.18.0 lets the place owner's client hand a PC's mvmd provider the caller certificate and key of the single host's Machine API, with each Bot's secret bindings, which the daemon keeps in memory alone (LINK-1 to LINK-5, ADR 0086). 0.19.0 adds a Bot's items: what its workers and subagents work on, each with its state, its start and its steps (ACT-9 to ACT-12, ADR 0088). 0.20.0 lets a binding of the mvmd link name a model API's key that mvmd's LLM gateway puts in, whose placeholder the daemon draws for each workspace and hands the Bot's host as its model token, with the gateway's URL (LINK-6, ADR 0092). 0.21.0 has the socket's default path follow `XDG_RUNTIME_DIR`, since a PC's daemon is the person's own service (T-2, ADR 0100). 0.22.0 removes the mvmd provider's link of 0.18.0 and 0.20.0 (LINK-1 to LINK-6) with the Machine API it reached (ADR 0095), before the first release, where VER-5 would otherwise keep it. 0.23.0 has a login's session launch the engine's own login command and nothing else: the daemon keeps no login store, writes, reads and verifies no login, and answers every login `unknown` (LOGIN-2, LOGIN-4, LOGIN-7, LOGIN-8, bot ADR 0097). It removes the store, its token and its checks before the first release, where VER-5 would otherwise keep them; no member is removed, and `account` and `checkedAt` are absent from a daemon of 0.23.0. 0.24.0 adds `takesCode` to a login session: a session whose engine's login takes a pasted code carries it `true`, and one that takes none, a device sign-in's session included, carries none, so a client asks for a code only where the session takes one (LOGIN-3, LOGIN-6). 0.25.0 adds a Bot's screen: the place owner lists the Bot's screen targets, watches one as a stream of frames, takes it over and hands it back, types and clicks at it while it is held, and empties its profile while the Bot holds no task (SCREEN-1 to SCREEN-9, bot ADR 0106). 0.26.0 has the Claude login answer what `claude auth status` reports, `notInstalled` among it, and an account with no login answer `missing` (LOGIN-2, ACCT-1). 0.27.0 lets a tool list carry `instructions`, which the daemon gives the Bot's harness as the entry's MCP server instructions (TOOLS-6, garam ADR-0386); a daemon of 0.26.0 or earlier ignores the member and gives none. 0.28.0 says which account needs a sign-in and which Bots wait for it, lists the changes of the logins and the folders that records of before stayed in, and gives a message the reason it waits for or lost its login (ACCT-6 to ACCT-8, MSG-12, bot ADR 0109). 0.29.0 says that an engine's installed version takes no login the place keeps for it (LOGIN-2), and keeps a Bot that requires a sandbox out of a workspace with none (OBJ-10). 0.30.0 says why a sign-in failed (LOGIN-3), names no Bot that waits while the engine only has not answered (ACCT-6), tells a message of a Bot with no model key from one whose key has no value, and says that one waits for an engine that has not answered for long (MSG-12). 0.31.0 says how much of an account's usage limits is used, as its engine last said (ACCT-9, bot ADR 0112). 0.32.0 removes a message's records: the place forgets a message and what its Bot's workspaces keep of its task (MSG-13). 0.33.0 says that a message waits for a usage limit to end (MSG-12). 0.34.0 has the person choose the account the Bots run on, and whether a Bot goes on with another one at a usage limit, which it does no more unless they say so (ACCT-10, ACCT-11, bot ADR 0114). 0.35.0 names the account a Bot had gone on to by itself with the message that ran there first (MSG-13). 0.36.0 says of each Bot whether a confined one like it would work, and why a confined Bot's message waits (OBJ-11, MSG-12, bot ADR 0115). 0.37.0 lets the place owner see and remove what a Bot's workspaces keep on the PC, to the trash, and what is left of Bots the place no longer holds (DIR-1 to DIR-8, bot ADR 0116). 0.38.0 has a stop that waits for a message's task go on waiting over a restart of the daemon (STOP-10, garam ADR-0395). 0.39.0 has a Bot's calls wait for the client that serves next (CALL-11), and a hold and a confirmation of a screen last over a restart where the browser does (SCREEN-9, SCREEN-10). 0.40.0 lets a message ask for what the person might say next, which a completed one answers while the daemon runs (MSG-14, bot ADR 0118). 0.41.0 answers a message's steps, the calls its task made with their state and output, says when its host was last heard of, and stops one message while its Bot goes on (STEPS-1 to STEPS-5, bot ADR 0117). 0.42.0 says where no engine named when a resting account is usable again (ACCT-1), rests such an account longer each time it meets the limit again, names the way back to an account only once a task completed there (MSG-13), and says why a message failed where the key's balance is spent (MSG-12). 0.43.0 says of a message that its task began again from its start (MSG-15), and of a workspace which version of the daemon's software runs it (WS-3). 0.45.0 lets a session sign Claude Code in to a Claude Console account without making an API key (LOGIN-13, bot ADR 0137), says of an account that it is one (ACCT-1), and has no Bot go from or to one by itself (ACCT-11). 0.46.0 lets a client name the conversation a message is the next turn of, with what was said before in it (MSG-16, bot ADR 0141). 0.47.0 lets a session's `method` be `browser`: Codex's sign-in then has the person's browser, on the daemon's computer, sent straight back to it (LOGIN-14, bot ADR 0139). 0.48.0 gives Claude Code its own switch for going on at a usage limit, on until turned off (ACCT-11, ADR 0136). 0.49.0 has a Bot run a model its key is for (WS-4, bot ADR 0137). 0.51.0 adds the window `month` to an account's usage, thirty days, which is what Codex counts a free account's limit over (ACCT-9, ADR 0112). 0.52.0 adds a message's reason `credentialRefused` (MSG-12). 0.53.0 has a message run in no workspace without a sandbox where its client says so (MSG-17, garam ADR-0457). 0.54.0 says why a PC does not let the daemon limit what its Bots use (PLACE-3, garam ADR-0469). 0.55.0 names the kind of that reason (PLACE-3), and says of a done message that a command of its task, or its conversation, was ended for memory (MSG-18, garam ADR-0469). 0.56.0 lets the place owner set the limit of the memory of all Bots together (PLACE-4). 0.57.0 answers each Bot's identity and whether it runs unisolated, which its computer's person chooses for one Bot at a time (OBJ-12, garam ADR-0451). 0.58.0 signs in a login of one Bot's own, which it runs on while it is unisolated (LOGIN-15, ACCT-12, garam ADR-0451). 0.60.0 says of each Bot whether its isolation can be turned off (OBJ-12, garam ADR-0451). 0.61.0 says of each Bot whether the choice to turn its isolation off is kept (OBJ-12). 0.62.0 removes opencode's records of a forgotten message too, and names the program a place lacks to remove them (MSG-13, bot ADR 0113). 0.63.0 lists the recorded changes of one Bot (CHG-1 to CHG-4). 0.64.0 names the Bots that have a second work folder kept aside (DIR-9). 0.65.0 runs no Bot that its declaration has stopped (STOP-11, bot ADR 0154). 0.66.0 has a message say that its task may use the Bot's screen, as its owner gave it at this computer (MSG-19, bot ADR 0156). 0.67.0 takes a Bot that works for another as a worker, which goes as that one goes (OBJ-13, STOP-12, bot ADR 0158). 0.69.0 carries the files of a worker: the place owner has a repository of the Bot worked for cloned into its home, takes a branch or files back, asks whether anything there is nowhere else, and removes the home where nothing ran since (WFIL-1 to WFIL-6, bot ADR 0158).
  - **0.4.0 correction, after `api/v0.19.0`.** LOGIN-2, LOGIN-4 and LOGIN-8 were corrected without a release, because the tagged text rested `loggedIn` on the harness's own check of its login, and that check (`claude auth status`) answers signed in for any token, a made-up one included. A login is `loggedIn` only on a verification the provider answered (LOGIN-2), and a token is written only after one (LOGIN-4). What a client sees differently: a `DELETE` of a session whose write has begun answers 200 with the session still `verifying`, and the session ends as the write does (LOGIN-8). No member changed, and no production server had served 0.4.0's logins.
  - **0.6.0 correction.** LOGIN-4 names the store's owner as the uid the owner's Bots run as, which is the daemon's own account where it signs in on the host (bot ADR 0062), where it named the harness image's uid alone. No member changed, and a client sees nothing of the owner.
- **Implementations it must admit from the start:**

  | Side | Production | Reference |
  |---|---|---|
  | Server | `garam-bot daemon` (goal 5.4) | An in-memory server in `reference/` beside this file, which serves a fixture place |
  | Client | The PC app (garam#2128), the `garam-bot` CLI | `ReferenceClient` in `conformance/client/`, the client suite's own control |

  The two references are built and pass their suites. The production server, `garam-bot daemon` (`internal/daemon/`), serves the release `SpecRelease` names and passes the server suite for it, the login cases included, with stand-ins for Claude Code's own `claude auth login` on the host and in a Bot's workspace (`cmd/garam-bot/daemon_fixture_test.go`); it starts its host child and serves it no workspace yet (goal 5.4). No production client is built. A controller's connector is admitted for everything but a login, which the place owner's uids alone reach (T-5).

- **What `v1` needs:** two server implementations and two production client implementations that pass the suites.

## Terms

- **Daemon:** the server.
- **Client:** any program connected to the daemon's socket.
- **Place:** the execution place the daemon serves: a PC (ADR 0039). A place holds one namespace (ADR 0047).
- **Object:** an object of interface 1's kinds, Bot and Workspace, or of the two its release 0.18.0 removed, WorkspaceClass and BotPool, which this interface keeps for a PC (OBJ-3).
- **Origin:** where an object came from. `api` means it was applied through this API. `file` means it was read from the daemon's declarations directory.
- **Owner:** an object's `bot.garam.sh/managed-by` value. It is `cluster` for the place's own object (interface 1 OWN-1) and otherwise the name of a controller binding.
- **Controller binding:** the place configuration of one controller (ADR 0051 decision 2). It has a name, which is a DNS label and never `cluster`.
- **Task:** one message a Bot's host handles, from taking it to being done with it.
- **Host child:** the one `garam-bot run` process that hosts the place's Bots, served interface 9 by the daemon (ADR 0047). An **instance** is one start of it.
- **Workspace:** one workspace the daemon made through interface 3, for a Workspace object or for a Bot's template. A **Workspace object** is the interface 1 kind.
- **Login:** the place owner's sign-in to a harness's own account, such as a Claude account for the `claude-code` harness, which the owner's Bots use in place of an API key (interface 2's `model.userLogin`). The engine keeps it where it keeps its own login, and the daemon reads none of it (bot ADR 0097). The owner's alone: the daemon serves it to the owner uids its configuration names (T-5, ADR 0058).

## Transport

- **T-1.** The daemon MUST serve this API only on a Unix stream socket. It MUST NOT serve it on a TCP port or on an abstract-namespace socket.
- **T-2.** The socket's path defaults to `$XDG_RUNTIME_DIR/garam-bot/api.sock` where the environment names an absolute `XDG_RUNTIME_DIR`, as a person's session and their `systemd --user` services do, and to `/run/garam-bot-daemon/api.sock` where it names none, as a system service's does. Since 0.21.0; before it, the default was the second alone. The daemon's `--api-socket` flag sets another, and a client takes another from `GARAM_BOT_DAEMON_SOCKET`. A PC's daemon runs as the signed-in person's own service (ADR 0100), so the client of that person finds it with no setting.
  - A client MUST take the path from the environment variable `GARAM_BOT_DAEMON_SOCKET` when it is set, and use the default path otherwise.
  - A packaging that runs the daemon as a user service sets both to the same path under the user's `$XDG_RUNTIME_DIR`.
- **T-3.** The daemon MUST create the socket and give it one of two modes:
  - mode 0600, owned by the daemon's account;
  - mode 0660, owned by the daemon's account and a group its configuration names.

  The daemon MAY also let an account its configuration admits (T-4) reach the socket by a POSIX ACL entry for that uid: search on the directory, and read and write on the socket. The modes then show the ACL's mask as the group's permission.

  The directory that holds the socket MUST NOT be writable by any other account, and MUST NOT be enterable by any account outside the daemon's account, that group and the uids so admitted. The daemon MUST refuse to start when it cannot set these.
- **T-4. The peer check.**
  - On every accepted connection, the daemon MUST read the peer's uid from the kernel: `SO_PEERCRED` on Linux, `LOCAL_PEERCRED` on macOS.
  - It MUST admit only its own effective uid and the uids its configuration lists. The list MAY change while the daemon runs, and a peer whose uid left it is refused from its next request.
  - For any other peer, it MUST answer the first request with 403 `forbidden_peer` and close the connection. It MUST NOT act on that request.
- **T-5. The login is the place owner's.**
  - Every admitted peer has the same rights, but for a login and for tools (TOOLS-5): the daemon MUST serve the login routes and the login data in `state` and `changes` only to the uids its configuration names as the place owner's, and MUST refuse them to every other admitted peer, a controller's connector included.
  - The daemon MUST NOT key a login on the account it runs as. The package runs the daemon as the system account `garam-bot`, which is no person's client, and admits the owner's own uid through its admission directory (T-4, ADR 0057): the owner's uid is what a login keys on, not the daemon's. Where the daemon runs as the owner's own user service, its own uid is one of the owner uids, and a connector running as that same uid reaches the login with it.
  - To a peer that is not an owner uid, a login route is answered 403 `login_forbidden`, and `state` and `changes` carry no `logins`.
  - This version has no authentication beyond T-3, T-4 and this, and no `Authorization` header.
- **T-6.** Requests are HTTP/1.1. The `Host` header is ignored, and a client sends `localhost`.
  - Every path in this document begins `/daemon/v1alpha1/`, except discovery's (VER-2).
  - Bodies are JSON (`application/json`).
  - Both sides MUST ignore a member they do not know.
- **T-7.** A request body larger than 1 MiB MAY be answered 413 `request_too_large`, but for the `PUT` that gives a message, whose body a server reads up to `MaxMessageBody`, 36 MiB (MSG-10). The 413 message names the limit the request has. A server MAY read few such bodies at once, since each is held whole in memory: it answers another 503 `temporarily_unavailable` with a `Retry-After` (T-9), which the client repeats.
- **T-8. Errors.**
  - An error answer carries `{"error": <code>, "message": <text>}`.
  - A client MUST act on the HTTP status when it does not know the code.
  - `message` is display text. A client MUST NOT parse it.
- **T-9. Retries and back-off.**
  - On 429 or 503, a client MUST wait at least the `Retry-After` the daemon sent.
  - On another 5xx, a refused connection, a missing socket or no answer, it MUST wait at least 1 second before repeating the same request. It doubles the wait each time up to at least 30 seconds.
  - It reports the daemon as unreachable rather than as unsupported (VER-3).

### Error codes

| Status | Code | Meaning |
|---|---|---|
| 400 | `invalid_request` | The request is malformed: bad JSON, a missing member, a value outside its range |
| 400 | `invalid_object` | The object breaks interface 1's admission (OBJ-3). `message` names the rule |
| 403 | `forbidden_peer` | The peer's uid is not admitted (T-4) |
| 403 | `read_only` | The resource's origin is a file of the daemon's configuration or declarations directory (OBJ-6, BIND-3) |
| 403 | `login_forbidden` | The peer is admitted but is not the place owner, whose login alone this is (T-5) |
| 403 | `tool_forbidden` | The peer is admitted but is not the place owner, whose tools alone these are (TOOLS-5). Since 0.6.0 |
| 404 | `not_found` | No such resource, or no such path in this version |
| 409 | `owner_conflict` | The write would change an object's owner (OBJ-5) |
| 409 | `already_claimed` | The registration was claimed before (REG-4) |
| 409 | `unknown_binding` | The object's owner is neither `cluster` nor a binding the place holds (OBJ-4) |
| 409 | `namespace_mismatch` | The object names a namespace other than the place's (OBJ-3) |
| 409 | `login_in_progress` | A session of the harness's login is running (LOGIN-4) |
| 409 | `login_not_waiting` | No session of the given `id` waits for a code (LOGIN-6) |
| 409 | `message_held` | The Bot was given a message under that identifier, taken or not (MSG-1, MSG-7). Since 0.5.0 |
| 409 | `message_not_done` | The message's task has not ended (MSG-7). Since 0.5.0 |
| 403 | `memory_forbidden` | The peer is admitted but is not the place owner, whose Bots' memory alone this is (MEM-4). Since 0.7.0 |
| 404 | `no_home` | The Bot has no home the daemon reads: no workspace of the Bot lifetime from a provider it links, or none made yet (MEM-1). Since 0.7.0 |
| 409 | `workspace_stopped` | The Bot's workspace does not run, and interface 3 reads a running one alone (MEM-1). Since 0.7.0 |
| 409 | `memory_changed` | The line is not what the client read (MEM-5). Since 0.7.0 |
| 413 | `memory_too_large` | The memory file is past 1 MiB (MEM-3). Since 0.7.0 |
| 403 | `screen_forbidden` | The peer is admitted but is not the place owner, whose Bots' screens alone these are (SCREEN-2). Since 0.25.0 |
| 409 | `screen_held` | The target is taken over already (SCREEN-4). Since 0.25.0 |
| 409 | `screen_not_held` | The target is not taken over, so there is none to hand back and no input to send (SCREEN-4, SCREEN-5). Since 0.25.0 |
| 409 | `screen_stopped` | The place's decision refuses the target, so the owner's take over, input, stream or clearing of it is refused as the Bot's calls are (SCREEN-11). Since 0.25.0 |
| 409 | `bot_busy` | The Bot holds a task, so its profile is not emptied (SCREEN-7), or, since 0.37.0, has not stopped, so its folders are not removed (DIR-3). Since 0.25.0 |
| 403 | `folders_forbidden` | The peer is admitted but is not the place owner, whose Bots' folders alone these are (DIR-1). Since 0.37.0 |
| 403 | `steps_forbidden` | The peer is admitted but is not the place owner, who alone reads a message's steps and stops it (STEPS-1, STEPS-4). Since 0.41.0 |
| 409 | `trash_unavailable` | A folder has no trash it can be moved to (DIR-4). Since 0.37.0 |
| 409 | `folder_mounted` | Something is mounted inside a folder (DIR-4). Since 0.37.0 |
| 404 | `no_repository`, `no_branch`, `no_clone`, `no_file` | The folder holds no repository, or it has no such branch, or no such clone was made, or no such file is in it (WFIL-6). Since 0.69.0 |
| 409 | `clone_exists`, `no_room`, `bad_history`, `branch_checked_out`, `branch_rewritten`, `folder_changed` | A copy or a removal was refused (WFIL-6). Since 0.69.0 |
| 413 | `clone_too_large` | The branch or files are too large to copy (WFIL-6). Since 0.69.0 |
| 409 | `tool_not_declared` | The Bot declares no `garam`-mode tool of that name (TOOLS-2). Since 0.6.0 |
| 410 | `cursor_expired` | The cursor is from another start of the daemon or was purged (WATCH-5) |
| 412 | `precondition_failed` | `If-Match` names a revision the resource no longer has (OBJ-7) |
| 413 | `request_too_large` | T-7 |
| 429 | `too_many_requests` | The daemon bounds concurrent requests or watches and is past its bound (WATCH-7) |
| 503 | `temporarily_unavailable` | The daemon is starting or stopping |

## Versioning and discovery

- **VER-1.** Each release of this version has a number, `SpecRelease`, from `0.1.0`. The `api/` module's tag moves with every release (`interfaces.md`).
- **VER-2.** `GET /daemon/versions` MUST answer 200 in every version of this API, now and later, with the shape below. It is the one path outside a version's prefix.

  | Member | Type | What |
  |---|---|---|
  | `versions` | list | Each version served: `{"version": "v1alpha1", "specRelease": "0.14.0"}` |
  | `daemon.version` | string | The daemon's own build version, display text |
  | `declaration.versions` | list | Interface 1's versions the daemon reads, each with the `specRelease` it reads |

- **VER-3.** A client MUST read `GET /daemon/versions` before any other call of a connection's first use. It compares each `specRelease` on major and minor alone. When the daemon serves no version the client speaks, at a release that has every feature the client relies on, the client MUST report the daemon as unsupported, naming both releases. It MUST NOT report that as the daemon being down.
- **VER-4.** A client that writes an object MUST NOT write a field newer than the interface 1 `specRelease` that VER-2 answers.
- **VER-5.** Within `v1alpha1`, a release MAY add an optional member, an error code, a resource type in the watch feed, or a value to an enumeration that this document marks as open. It MUST NOT remove or rename a member, or change what one means. A client reads an open enumeration's unknown value as `unknown`. A change that breaks this rule is a new version at a new path. A daemon serving the new version SHOULD serve the earlier one for at least two of its own releases.

## The place

`GET /daemon/v1alpha1/place`

- **PLACE-1.** The daemon MUST answer 200 with the members below.

  | Member | Type | What |
  |---|---|---|
  | `id` | string | The place's identifier, a UUID the daemon makes at its first start and keeps for good |
  | `kind` | string, open | `pc` |
  | `namespace` | string | The one namespace the place holds |
  | `providers` | list | Each interface 3 provider configured: `name`, `ready` (bool), `message`, `unlimited` (PLACE-3) |
  | `host.state` | string, open | The host child's state: `starting`, `running`, `stopped` or `failed` |
  | `host.instance` | string | The running instance's identifier, a UUID new at each start of the host child, absent while none runs |
  | `host.since` | RFC 3339 time | When `host.state` last changed |
  | `host.message` | string | Display text |
  | `developerMode` | bool | Whether any workspace of the host sandbox runs with no sandbox (PLACE-2). Since 0.14.0 |
  | `botsMemory` | object | The limit of all Bots' memory together (PLACE-4). Since 0.56.0 |

- **PLACE-2.** Since 0.14.0. `developerMode` is written in every answer, and `true` while any Bot of the place is `unisolated` (OBJ-12), so it may change while the daemon runs. Since 0.59.0 it is `true` too while any workspace runs with no sandbox, or may, a deleted Bot's among them. An earlier daemon also answered `true` while the daemon was started in developer mode, which is gone ([garam ADR-0451](../../../../docs/architecture/adr/0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)). No object and no request changes it, and a daemon that serves no host sandbox answers `false`. A client that shows it requires release 0.13.0 (VER-3), since an earlier daemon's answer holds no such member and is not an answer of `false`.
- **PLACE-3.** Since 0.54.0. A provider that limits the memory and CPU of its workspaces (garam ADR-0469) carries `unlimited`, display text that says why, while this PC does not let it: its workspaces, or those the text names, then run with no limit, one of their own or of all together. It may change while the daemon runs. The member is absent where they are limited. Since 0.55.0 it comes with `unlimitedReason`, a string of an open enumeration (VER-5) a client words by itself: `noRunnerUnit`, `notDelegated`, `noMemoryController`, `notInBotsSlice` (each Bot is limited and all of them together are not) or `refused`.
- **PLACE-4.** Since 0.56.0. Where the place holds the memory of all Bots together to a limit (garam ADR-0469), `botsMemory` carries `limitBytes`, `defaultBytes`, `minBytes` and `maxBytes`, and it is absent where it holds them to none. `PUT /daemon/v1alpha1/place/memory` with `{"limitBytes": <integer>}`, which the place owner's uids alone reach (T-5), sets the limit, 0 being `defaultBytes` again, and answers as `GET /daemon/v1alpha1/place` does. A body without `limitBytes`, or a number other than 0 outside `minBytes` to `maxBytes`, is 400 `invalid_request`, and a place without `botsMemory` answers 404 `not_found`. The daemon MUST keep the limit across its restarts. A limit below what the Bots use takes hold as their use falls, and ends nothing by itself.

## Objects

`GET /daemon/v1alpha1/objects`, `GET /daemon/v1alpha1/objects/{kind}`, and `GET`, `PUT` and `DELETE` on `/daemon/v1alpha1/objects/{kind}/{name}`. `{kind}` is `Bot`, `Workspace`, `WorkspaceClass` or `BotPool`.

`garam-bot daemon` takes a Bot or a Workspace in either of two forms: the old one, of interface 1 before its release 0.18.0, whose template names a WorkspaceClass, and interface 1's own, which names none and states `resources`, `permissions.internet` or a service's `scope`. It keeps and answers the form with a class, which the release before reads: it names a class where the write named none, and leaves those three members out of what it answers. It holds them, and applies `resources` to the workspaces it makes; a PC's workspaces reach the network as `permissions.egress` says either way, and nothing at a PC reads a service's `scope` ([garam ADR-0442](../../../../docs/architecture/adr/0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)). A client therefore sends the whole object on each `PUT` (OBJ-2): one that sends back what it read sends none of the three, and the daemon then drops them, except a disk once stated, and the `scope` of a service whose `name`, `server` and `audience` are the same, which it keeps.

- **OBJ-1.** A read answers each object in an entry with these members:

  | Member | Type | What |
  |---|---|---|
  | `object` | object | The object in interface 1's file form, with `metadata.namespace` set to the place's namespace, `metadata.generation`, and its `status` as the daemon writes it |
  | `origin` | string | `api` or `file` |
  | `owner` | string | OWN-1's value: `cluster` or a binding's name |
  | `revision` | string | Opaque. It changes on every change to the entry other than to `activity` (ACT-7) |
  | `stopped` | bool | A Bot only: its stop flag (STOP-1) |
  | `stopping` | bool | A Bot only: a stop after the current task is pending (STOP-6). Since 0.2.0 |
  | `activity` | object | A Bot only: its activity (ACT-2). Since 0.2.0 |
  | `authKind` | string, open | A Bot only: how it reaches its model (OBJ-9). Since 0.4.0 |
  | `confinedReason` | string, open | A Bot only: why a confined Bot like it would do no work, absent where it would (OBJ-11). Since 0.36.0 |
  | `identity` | string | A Bot only: what the daemon names it by where its name cannot (OBJ-12). Since 0.57.0 |
  | `unisolated` | bool | A Bot only: its workspaces run with no sandbox, absent otherwise (OBJ-12). Since 0.57.0 |
  | `unisolatable` | bool | A Bot only: its workspaces would run with no sandbox where its isolation were turned off, absent otherwise (OBJ-12). Since 0.60.0 |
  | `isolationOff` | bool | A Bot only: the choice to turn its isolation off is kept, whether or not it takes effect, absent otherwise (OBJ-12). Since 0.61.0 |
  | `isolationChangedAt` | string, RFC 3339 | A Bot only: when `unisolated` last changed, absent where it never was `true` (OBJ-12). Since 0.59.0 |

  A list answers `{"items": [...]}`, sorted by kind and then name.
- **OBJ-2.** `PUT` takes one object in interface 1's JSON file form as its body. `{kind}` and `{name}` MUST equal its `kind` and `metadata.name`, or the daemon answers 400 `invalid_request`. It answers 201 with the entry when it creates the object, and 200 when it replaces one. The new object takes the place of the old one whole: `PUT` is not a merge.
- **OBJ-3.** The daemon MUST apply interface 1's admission to the object, as a file-form reader does (FILE-1 and SCH-1 to SCH-6), and answer 400 `invalid_object` to one that fails. Beside it, it takes what the old form has: the kinds WorkspaceClass and BotPool, `class` on a template and on a Workspace, `pool` on a Bot that is not Dedicated, and a service with no `scope`. A Bot whose service has none is kept and answered, and its host reports it unavailable until a write states one. If the object carries `metadata.namespace`, the value MUST be the place's namespace, or the daemon answers 409 `namespace_mismatch`. The daemon MUST ignore `status` in a `PUT` (SCH-6).
- **OBJ-4.** The object's owner is its managed-by marker. The daemon MUST answer 409 `unknown_binding` to an owner that is neither `cluster` nor a binding the place holds. While interface 1's release names `garam` as a managed-by value (garam-bot#1366), `garam` is accepted as a binding's name and nothing more.
- **OBJ-5.** The daemon MUST answer 409 `owner_conflict` to a `PUT` whose owner differs from the existing object's. It MUST also answer it to a `DELETE` of an object of another owner when the request carries `?owner=<name>` naming a different one. A controller sends `?owner=` with every write it makes (CLI-5).
- **OBJ-6.** An object of origin `file` MUST be answered 403 `read_only` to `PUT` and `DELETE`. When a file and an API write name the same kind and name, the file wins: the daemon answers 403 `read_only` to the write. When it finds such a conflict on start, it keeps the file's object and drops the API's.
- **OBJ-7.** A write MAY carry `If-Match: "<revision>"`. The daemon MUST answer 412 `precondition_failed` when the entry's revision differs, or when the entry does not exist. `If-None-Match: *` makes a `PUT` create-only, answered 412 when the object exists.
- **OBJ-8.** `DELETE` answers 204. Deleting an object that does not exist answers 404 `not_found`. Deleting a Bot also clears its stop flag.
- **OBJ-9.** The daemon reports each Bot's `authKind` (OBJ-1) from the credential the Bot actually uses: `subscription` where the Bot reaches its model with the place's login, `apiKey` where it reaches it with an API key. Since 0.17.0 a Bot that declares `spec.agent.auth` of `subscription` (interface 1 AUTH-1) is `subscription` whether or not the place keeps a login for its harness, since the Bot may sign in inside its own workspace (LOGIN-11); a declared `apiKey` lowers nothing. Where it cannot tell which the Bot uses, it MUST report `subscription`, never `apiKey`, so that a request the owner must approve is not delivered directly (ADR 0058 decision 6). The enumeration is open, and a client reads a value it does not know as `unknown` (VER-5). It is absent for an object that is not a Bot.
- **OBJ-10.** Since 0.29.0. A Bot whose declaration carries the annotation `bot.garam.sh/sandbox-required`, with any value but `false`, runs in no workspace that its provider runs with no sandbox. The daemon MUST make, start and reach no such workspace for it. Where it would have to, its `Available` condition is `False` with reason `SandboxRequired`, a value of an open enumeration (VER-5), which an earlier daemon answered in developer mode. A client that relies on it requires release 0.29.0 (VER-3), since an earlier daemon keeps the annotation and runs the Bot.
- **OBJ-11.** Since 0.36.0. A Bot whose `spec.agent.confined` is true (interface 1's CONF-1) works only where nobody but the PC's owner sets its engine up. The daemon MUST give it no work but on a login of a plan the engine itself names and the daemon knows for one person's, among the accounts the Bot may use (ACCT-1), or on a model key the place's egress gateway puts in, and MUST give it none at a PC whose administrator left settings of the engine, at a place in developer mode, or on an installed engine program it has not itself seen to keep a session to CONF-1, which it looks at anew after each change of that program. A plan the engine does not name, or names in a word the daemon does not know, is not one person's. It MUST look at the account of each piece of work before it gives it. A Bot's entry, confined or not, answers `confinedReason` where a confined Bot with the same engine, accounts and keys would be given no work now for one of these: `planNotPersonal`, `engineManaged`, `engineNotConfined`, an engine or a place that confines none or an installed program that was seen not to or could not be looked at, `signInNeeded`, no account with a login, or `engineUnanswered`, a plan or a program the daemon has yet to ask or look at, which it does by itself. A login that ended, a usage limit or a missing key is no such reason. A client offers no confined work to a Bot that has one, and requires release 0.36.0 to read it (VER-3).
- **OBJ-12.** Since 0.57.0. A Bot's entry carries `identity`, a UUID in its canonical form that the daemon gives the Bot, which stays the Bot's while the place holds it and which no other Bot is given. It carries `unisolated`, `true` where the Bot's workspaces of the host sandbox run with no sandbox because the computer's person turned its isolation off (garam ADR-0451), and absent otherwise. The daemon reads that choice for the identity from a file only root writes, so no object and no request changes it, and it reads anything else than such a file as isolated. Whatever the file says, it MUST run isolated a Bot that requires a sandbox (OBJ-10), a confined Bot (OBJ-11), a Bot of an engine it gives no login folder of its own, a Bot that does not declare that it runs on a model API key, since one that may run on a login shares its folder with Bots in a sandbox, and a Bot whose workspace is not the host sandbox's. An unisolated Bot runs no message for a sandbox alone (MSG-17). A change takes hold while the daemon runs: a Bot turned isolated has what its workspaces with no sandbox run ended at once, and their data stays. A client that shows either member requires release 0.57.0 (VER-3). Since 0.59.0 `unisolated` stays `true` after that choice is taken back until no workspace of the Bot's runs with no sandbox, and the entry carries `isolationChangedAt`, when `unisolated` last changed, which the daemon MUST keep over its restart. A run it cannot tell to be in a sandbox counts as one that is not, and one whose Bot it cannot tell counts for every Bot; until it can ask about the runs it takes none to have ended. The end of an earlier release's developer mode is a change of every Bot's. A client MUST NOT order two values of `isolationChangedAt`: it keeps the `identity` and the value it saw with what it holds, and drops that where either is another, or where a value it saw is absent. Since 0.60.0 it carries `unisolatable`, `true` where none of what it MUST run isolated holds of the Bot and the daemon takes the person's choice, whether or not the person has made it, and absent otherwise. Since 0.61.0 it carries `isolationOff`, `true` where that choice is kept for the Bot, whether or not it takes effect, so that a client can take it back before the Bot becomes one it takes effect on again, and absent otherwise.
- **OBJ-13.** Since 0.67.0. A Bot whose declaration names one it works for (interface 1's WORK-1) lives with that one.
  - **The daemon MUST refuse** it as `invalid_object`, at each `PUT`, where the place has no Bot of that name, where that Bot is another owner's or works for another itself, where it is a `Worker` that does not carry `bot.garam.sh/sandbox-required` (OBJ-10), where it is a `Chat`, which this release has no workspace for, and where the change is one WORK-1 refuses. A declaration file that carries the field is left out (DMN-5): such a Bot is made through this API alone. Nor does a restart change it: where the place holds no object of a name whose Bot it still knows, it MUST refuse, or leave out the file of, one that differs from that Bot in whether, or for which, it works.
  - **It works for that Bot's `identity`** (OBJ-12), which the daemon gives that Bot where it has none yet and keeps. A Bot made again under that name is another.
  - **A delete of that Bot** deletes those that work for it in the same change, and so does the removal of its declaration file. While its file is there and cannot be read as it, or the directory cannot be read, those that work for it stop and stay.
  - **A daemon of a release before 0.67.0** that takes over the state directory drops them, since it knows no such field, and runs none as an ordinary Bot.
  - **The connectors that the `bot.garam.sh/tool-call-forbidden` annotation of that Bot lists** are forbidden those that work for it too, from the next call on.

## Start and stop

`POST /daemon/v1alpha1/objects/Bot/{name}/stop` and `POST /daemon/v1alpha1/objects/Bot/{name}/start`, with no body. `stop` takes the query member `mode`: `now`, the default, or `after-current` (STOP-5).

- **STOP-1.** `stop` sets the Bot's stop flag and `start` clears it. Each answers 200 with the entry, and each is idempotent. Either answers 404 `not_found` for a Bot that does not exist. The flag applies to a Bot of either origin and any owner.
- **STOP-2.** The flag is the daemon's, not the object's. A `PUT` of the Bot MUST NOT change it, and a `PUT` that replaces the Bot keeps it.
- **STOP-3.** For a stopped Bot, the daemon MUST remove the Bot from the host child's interface 9 assignment within 5 seconds of setting the flag. It MUST also write the Bot's `Available` condition `False` with reason `Stopped`, and a `message` saying the Bot was stopped through the local API. It MAY stop the Bot's workspace (interface 3 `Stop`). It MUST NOT delete the workspace.
- **STOP-4.** For a started Bot, the daemon MUST assign the Bot to the host child again, and from then on writes `Available` as DMN-2 says.
- **STOP-5.** `stop` with `mode=now`, or with no `mode`, sets the flag at once, as STOP-1 says, and ends a pending stop. Any other value but `after-current` MUST be answered 400 `invalid_request`. A daemon of release 0.1.0 ignores `mode` and stops at once, so a client that relies on `after-current` requires release 0.2.0 (VER-3).
- **STOP-6.** `stop` with `mode=after-current` on a Bot that has a current task (ACT-2) MUST answer 200 with `stopping` true and `stopped` false. While the stop is pending:
  - the Bot stays assigned to the host child, and the daemon leaves `Available` as it was;
  - the daemon MUST have the host take no new message for the Bot within 5 seconds;
  - the current task runs on.
- **STOP-7.** A pending stop completes when the Bot has no current task, however the task ended, the host child's end included. The daemon then sets the stop flag, `stopping` is false, and STOP-3 applies. On a Bot with no current task, `stop` with `mode=after-current` completes at once.
- **STOP-8.** `start` cancels a pending stop: `stopping` is false, and the host takes messages again. It is how a client undoes a stop that has not completed.
- **STOP-9.** `stop` with `mode=after-current` is idempotent, and on a stopped Bot changes nothing. A `PUT` of the Bot keeps a pending stop, as STOP-2 keeps the flag, and `DELETE` ends it.
- **STOP-10.** Since 0.38.0. A restart of the daemon does not cut a task short that a pending stop waits for, where the task is of a message (ACT-1's report names it) that its host is to take up again. The stop stays pending: `stopping` is true and `stopped` false, also before the host has taken the message up and the Bot has a current task again, and the host takes no other message for it.
  - **It completes** as STOP-7 says once that task ends. The daemon MUST also complete it within 5 seconds where the message has its end already, was forgotten (MSG-13) or is gone. For a message the daemon holds no record of, as one a controller handed out, it MUST complete it where no host has taken it up within 5 minutes of the restart.
  - **`stop` with `mode=after-current`** in the time before the host has taken up a message whose task began before the restart waits for that task likewise.
  - **Any other pending stop,** whose task is of no message, is completed by a restart: the Bot is stopped afterwards. So was every one before 0.38.0.
- **STOP-11.** Since 0.65.0. A Bot whose declaration has it stop (interface 1's PAUSE-1) takes no new message, its current task runs on, and the daemon MUST then treat it as a stopped one (STOP-3), with the reason `Paused` from the declaration on. Its stop flag stays as it was, and `start` does not run it: a later `workspaceStart` in its declaration does.
- **STOP-12.** Since 0.67.0. A Bot that works for another (OBJ-13) is treated as a stopped one while that Bot is stopped, and as a paused one while that Bot is paused (STOP-11), with that reason. While a stop of that Bot is pending (STOP-5) it takes no new message, and its current task is cancelled where that stop completes first. Its own stop flag stays as it was, and `start` does not run it: a start of that Bot does.

A client that pauses every Bot of the place calls `stop` for each. This version has no route for several Bots at once.

## Activity

`GET /daemon/v1alpha1/objects/Bot/{name}/activity`

What each Bot is doing and has lately done, as its host tells the daemon.

- **ACT-1.** The daemon MUST take activity from the Bot's host alone. It MUST NOT take it from a controller or any other service, and no route of this API writes it.
- **ACT-2.** A Bot's activity has these members. The Bot's entry carries it as `activity` (OBJ-1), and the route above answers it by itself, 200, or 404 `not_found` for a Bot that does not exist.

  | Member | Type | What |
  |---|---|---|
  | `current` | object | The task in hand: `summary` and `startedAt`. Absent when there is none |
  | `finished` | list | The finished tasks held (ACT-5), newest first: `summary`, `finishedAt`, `outcome` and `links` |
  | `items` | list | Since 0.19.0, the items of the Bot's workers and subagents held (ACT-9), newest first: `id`, `summary`, `state`, `startedAt`, `endedAt` and `steps`. Absent where there is none |

- **ACT-3.** `summary` is one line of at most 200 characters that names the task. It MUST NOT hold any part of the message's body, nor a secret value. It is display text, and a client MUST NOT parse it.
- **ACT-4.** `outcome` is `done`, `failed` or `cancelled`, an open enumeration. A task that a stop or the host child's end cut short is `cancelled`. Where the host child ends because the daemon does, none is: what the daemon kept of activity is gone (ACT-6), and the next host reports the task as it takes the message up again. `links` is optional: at most 10 of `{"url": <URL>, "title": <text>}`, `title` optional, each `url` of scheme `http` or `https` and at most 2048 bytes. It holds what the Bot's agent adapter reports.
- **ACT-5.** The daemon MUST keep a finished task for 24 hours from `finishedAt`, and then answer it no more. It MUST hold at most 200 for each Bot, dropping the oldest first.
- **ACT-6.** The daemon MUST keep activity in memory alone: a restart drops it. Deleting a Bot drops its activity.
- **ACT-7.** A change of `activity`, an expiry included, is a change of the Bot's object in the watch (WATCH-3). It MUST NOT change `revision`, so a writer's `If-Match` outlives it (OBJ-7). A change of `stopping` is a change of the entry and does change `revision`.
- **ACT-8.** Starting a task while one is current replaces it, and the replaced one is recorded as `cancelled`: a Bot has one task in hand.
- **ACT-9.** Since 0.19.0. A worker or subagent that the harness of a Bot's task in hand runs is an **item** of the task, as the Bot's host reports it (interface 9's ITEM-1 to ITEM-4): `id`, the host's identifier, unique among the Bot's items; `summary`, of ACT-3's form, a rule that binds the host that writes it; `state`, `running` until the item ends and then its outcome, `done`, `failed` or `cancelled` as ACT-4 names them, an open enumeration; `startedAt`, when the daemon took the first report of it; `endedAt`, when it ended, absent while it runs; and `steps` (ACT-10). The daemon answers the items newest started first, a running one before an ended one of the same start. A daemon whose host reports none answers no `items`, and a client reads its absence as none.
- **ACT-10.** `steps` names what the item did, oldest first: each one line of 1 to 128 characters naming a tool the item called, never its arguments, and at most 50, the newest. Each report of a running item replaces them, and the report of its end replaces them a last time.
- **ACT-11.** An item still running when its task ends, however the task ended, or when the host child ends, MUST be recorded as `cancelled` at that time. A report of an item of a task that is not in hand, or of an item that ended, changes nothing.
- **ACT-12.** The daemon MUST keep an ended item for 24 hours from `endedAt`, and hold at most 200 items for each Bot, dropping the oldest ended item first. ACT-6 and ACT-7 hold of items as of tasks: they are held in memory alone and dropped with the Bot, and a change of one changes the Bot's object in the watch and not its `revision`. A client that relies on `items` requires release 0.19.0 (VER-3), since an earlier daemon's answer holds no such member and is not an answer of none.

## Messages

`PUT`, `GET` and `DELETE` on `/daemon/v1alpha1/objects/Bot/{name}/messages/{id}`. Since 0.5.0: a client that relies on these routes requires release 0.5.0 (VER-3).

A client gives a Bot a message, reads how the task it became ended and what it answered, and takes it. No route lists a Bot's messages: a client keeps the identifiers it gave.

- **MSG-1.** `PUT` gives the Bot a message under `id`, its task's identifier: 1 to 128 of `A-Z a-z 0-9 . _ -`, not starting with a dot. The body is `{"content": "<text>"}`, `content` not empty and at most 1 MiB, and since 0.8.0 an optional `environment` (MSG-9); since 0.12.0 an optional `files` (MSG-10); since 0.40.0 an optional `suggest` (MSG-14); since 0.46.0 an optional `conversation` and `earlier` (MSG-16); since 0.53.0 an optional `sandboxOnly` (MSG-17); since 0.66.0 an optional `screenConfirmed` (MSG-19); the body is bounded as T-7 says. The daemon answers 201 with the message, 404 `not_found` for a Bot that does not exist, and 409 `message_held` where the Bot was given a message under `id` before, taken or not (MSG-7). It MUST NOT change a held message.
- **MSG-2.** The daemon MUST have the Bot's host handle the message as one task whose input is `content`. A Bot that cannot take it now, a stopped Bot included, keeps it waiting until it can. The order in which waiting messages are taken is unspecified.
- **MSG-3.** `GET` answers the message, 200, or 404 `not_found` where the Bot does not exist or holds none under `id`:

  | Member | Type | What |
  |---|---|---|
  | `id` | string | The message's identifier |
  | `state` | string, open | `waiting` until its task ends, and `done` after |
  | `outcome` | string, open | A done message's: `done`, `failed` or `cancelled`, as ACT-4 |
  | `result` | string | A done message's (MSG-5) |
  | `givenAt` | time | When it was given |
  | `startedAt` | time | Since 0.13.0, when the Bot's host first began its task (MSG-11). Absent until it does |
  | `doneAt` | time | A done message's: when its task ended |
  | `reason` | string, open | Since 0.28.0, `signInNeeded` or `signInLost` where its engine's login is why it waits or failed. Since 0.29.0, `modelKeysUnlisted`, `modelKeyMissing` or `modelKeyRefused`, and since 0.30.0 `noModelKey`, where its model key is why it waits. Since 0.33.0, `usageLimit` where the usage limit of its accounts is. Since 0.52.0, `credentialRefused` where the provider refused the credential (MSG-12). Since 0.55.0, `outOfMemory` where its task failed for memory (MSG-18) |
  | `movedTo` | string | Since 0.35.0, the label of the account its Bot had gone on to by itself (MSG-13), absent where it had not |
  | `suggestion` | string | Since 0.40.0, what the harness suggests the person says next, of a completed message that asked (MSG-14) |
  | `restarted` | bool | Since 0.43.0, `true` where its task ran again from its start (MSG-15), absent otherwise |
  | `conversationStarted` | bool | Since 0.46.0, `true` where its conversation began with it (MSG-16), absent otherwise |
  | `stoppedForMemory` | bool | Since 0.55.0, `true` of a done message a command of whose task was ended for memory (MSG-18), absent otherwise |

- **MSG-4.** A task that a stop or the host child's end cut short either ends `cancelled` or leaves its message waiting, to be handled again. Where the Bot's workspace ran on meanwhile, or kept the task's end, handling it again reads on what the task said and runs nothing a second time. A client reads a waiting message again on a change of the Bot's object (ACT-7), and at intervals.
- **MSG-5.** `result` is the text the Bot's agent said in the task, in order, as its host reports it. Where a task ran again on another engine account (ADR 0072), it is the last run's. It is absent where the agent said none, and the daemon MUST cut it to at most 1 MiB.
- **MSG-6.** The daemon MUST keep a message and its result across its restarts until a client takes it, in DMN-4's directory.
- **MSG-7.** `DELETE` takes a done message: 204, and the daemon holds the message no longer, so `GET` answers 404. A message identifier once given is never free again for that Bot: the daemon MUST answer a second `PUT` under it 409 `message_held`, across its restarts. `DELETE` answers 409 `message_not_done` to a waiting message, and 404 `not_found` as `GET` does.
- **MSG-8.** Deleting a Bot drops its messages and their identifiers.
- **MSG-9.** Since 0.8.0, `environment` is an object of variable names to values, each a value the Bot's owner gave the Bot for its own code, such as an API key, which the owner sees as not protected (ADR 0066). Its names and values follow interface 2's ENV-1 (`CheckEnvironment`), and the daemon answers one that breaks it 400 `invalid`, naming no value.
  - **Where it goes.** The daemon MUST give the variables to the Bot's host for the message's task alone (interface 9's ENV-1 to ENV-3), whose adapter gives them to the harness process of that task (interface 2's ENV-1).
  - **Where it never goes.** The daemon MUST hold them in memory alone, from the `PUT` until the message's task is done, the message is taken or the Bot is deleted. It MUST NOT write a value of them to DMN-4's directory, the inbox, a log, an event, the watch, an answer of this API or a refusal: `GET` of the message never answers them. A daemon that restarts holds none, and a message given before then runs without them.
  - **When it changes.** The variables are the message's: a client that changes what a Bot is given, or takes it back, gives the next message the new set, and a message given before keeps its own.
  - **A client** sends `environment` only to a daemon of 0.8.0 or later (VER-3): an earlier one would take the message and drop the member.

- **MSG-10.** Since 0.12.0, `files` is an array of `{"name": <name>, "type": <media type>, "data": <base64>}`, the files the Bot's task is given in its workspace, each whole (ADR 0075). The body is read up to 36 MiB (`MaxMessageBody`), which holds 25 MiB of files in base64 and the content; `content` stays at most 1 MiB. `CheckFiles` is the rule, and the daemon counts the files before it decodes any of them and answers a message that breaks it 400 `invalid` and holds none of it, naming a file by its position and never its name or content:
  - **At most 10 files**, each at most 10 MiB and all at most 25 MiB.
  - **A name is one path component:** 1 to 255 bytes of valid UTF-8 with no `/`, no `\`, no control or format character, and is not `.` or `..`. Two files of a message do not share a name, and a leading dot is allowed.
  - **A type** is a media type of at most 127 bytes with no control or format character, or absent.
  - **Where they go.** The daemon keeps the files in the state directory, readable by its account alone (DMN-4), from the `PUT` until the message's task is done, the message is taken or the Bot is deleted, and writes them nowhere else. The message is not visible, nor is its inbox file given to the host, before its files are kept: a `PUT` the daemon answers 201 holds all of them. Its host has them put in the Bot's workspace by interface 9's FILES-1 to FILES-4, and the harness's task is told where each is.
  - **Where they never go.** The answer of the `PUT`, `GET` of the message, the watch, a log, an event and a refusal never carry a file's name or content.
  - **A client** sends `files` only to a daemon of 0.12.0 or later (VER-3): an earlier one would take the message and drop the member.

- **MSG-11.** Since 0.13.0, a message answers `startedAt`, the time its Bot's host first began its task, as the host reports the start (ACT-1), and the message waiting after that, done or not, keeps it. It is absent while the task has not begun, so a message a Bot holds waiting, or one given to a stopped Bot, has none. A task that runs again on another engine account (ADR 0072) or is reported begun again keeps the first start. The daemon MUST keep it across its restarts as it keeps the message (MSG-6), and a client of a daemon before 0.13.0 reads none (VER-3). The time is the host's start and not the time of the message's `PUT`, which is `givenAt`.
- **MSG-12.** Since 0.28.0, a message answers `reason`, a string of an open enumeration (VER-5), where its engine's login, or since 0.29.0 its model key, or since 0.42.0 that key's balance, is why it stands as it does, and none otherwise:
  - **`signInNeeded`**, of a waiting message whose task does not run now: its Bot waits for a sign-in that is needed, as ACCT-6's `waitingBots`. A message whose Bot waits for the engine to say whose the login is does not have it since 0.30.0 (`engineUnanswered`). A task that ran before and is held to run again has it too. It is absent again once the person signed in, and the message is then handled with no further call.
  - **`signInLost`**, of a message that is `done` with the outcome `failed`: the login of its account ended or changed while its task ran, after the task had used a tool, so the daemon does not run it again. `result` is what the agent said until then (MSG-5). A client tells the person where it stopped and why, and gives a new message to go on.
  - **`modelKeysUnlisted`**, since 0.29.0, of a waiting message at a place of login folders: the owner's client has not told the daemon of every Bot's model key, so whether this Bot was given one is not known, and it does not run on the owner's login in its place.
  - **`modelKeyMissing`**, since 0.29.0, of a waiting message: the Bot was given a model key whose value the owner's client no longer holds. Before 0.30.0 it is also the reason of a Bot that declares that it runs on one and was given none.
  - **`modelKeyRefused`**, since 0.29.0, of a waiting message: the model key the Bot was given names no model, or the Bot may not use it now.
  - **`noModelKey`**, since 0.30.0, of a waiting message: the Bot was given no model key, and declares that it runs on one or has its workspace where the place keeps no login for its engine. An opencode Bot has none at any place, and waits so too where it names no model a key could be for: it goes on once it names a model and has that model's key. It is absent again once the owner's client lists a key for the Bot.
  - **`engineUnanswered`**, since 0.30.0, of a waiting message at a place of login folders: the engine has not said for thirty seconds whose the login of its Bot's account is, as where the PC is offline, and the Bot does not run on it before. The daemon asks again by itself, and the person need do nothing. It is absent again once the engine answered. A confined Bot's message has it at once, and also while the engine's program is yet to be looked at (OBJ-11).
  - **`usageLimit`**, since 0.33.0, of a waiting message at a place of login folders: every account its Bot may use, and needs no sign-in, reached a usage limit. The message is handled with no further call once the first of them is usable again, which the Bot's condition names ("auth exhausted, resumes " and an RFC 3339 time), or since 0.42.0, where no engine named when (ACCT-1's `restGuessed`), gives no time ("auth exhausted, reset unknown").
  - **`balanceEmpty`**, since 0.42.0, of a message that is `done` with the outcome `failed`: its engine answered that the key's balance is spent. It is read from the words of the engine's error in `result`, and from nothing less clear. It is no usage limit: no account rests for it. A client tells the person to add credit and give the message again.
  - **`credentialRefused`**, since 0.52.0, of a message that is `done` with the outcome `failed`: the provider refused the credential its engine ran on, a model key or a login, as the adapter reports it (interface 2's EVT-4) and never as read from words. A client of a Bot that runs on a model key tells the person that the key cannot be used and where to change it, and does not show the engine's own words.
  - **`noSandbox`**, since 0.53.0, of a message that is `done` with the outcome `failed`: it was for a sandbox alone, and its Bot's workspace has none (MSG-17). A client tells the person so, and does not give it again without `sandboxOnly` by itself.
  - **`planNotPersonal`**, **`engineManaged`** and **`engineNotConfined`**, since 0.36.0, of a waiting message of a confined Bot: OBJ-11's reasons. The first ends where the person signs in to an account of a plan of their own, or gives the Bot a model key, and the last where an update of the engine passes; the message is then handled with no further call.

  A client that shows the first two requires release 0.28.0, one that shows `noModelKey` or `engineUnanswered` 0.30.0, one that shows `usageLimit` 0.33.0, one that shows `balanceEmpty` 0.42.0, one that shows `credentialRefused` 0.52.0, one that shows `noSandbox` 0.53.0, and one that shows the others 0.29.0 (VER-3). A reason is at most 64 ASCII letters and digits and begins with a letter. A client takes one it does not know for none, or shows it as it is.
- **MSG-13.** Since 0.35.0. A message whose task runs on another account than its Bot's last message did, while the account the Bot would run on with no usage limit reached is the same, answers `movedTo`, that other account's `label` (ACCT-1) as it is now. So the first message after a move of ACCT-11 has it, the first one back after the limit's end too, and a message that ran again on a further account names the last. Since 0.42.0 the way back to that account after a limit is named by the first message that completes there, once it has: one that runs there and fails or waits again names none, nor does a further one on the other account. A move the person made, by ACCT-10, the Bot's own list or turning ACCT-11 off, gives none. The daemon MUST keep it across its restarts. It is absent once the place holds the account no longer. The label may be the owner's email, so it is absent of an answer to any uid but those a login is served to (T-5).

- **MSG-13.** Since 0.32.0, `POST /objects/Bot/{name}/forget-messages` with `{"ids": ["<id>", …]}`, 1 to 1000 identifiers, forgets those messages, taken or not. The daemon MUST end each waiting message among them, one whose task runs included, so that none begins, let no message of the Bot begin a task while the removal runs, see that no run of their tasks is left, stopping the Bot's workspaces where one may be, remove what the Bot's workspaces and the engines' folders keep of their tasks, and hold the messages no longer. The identifiers stay given (MSG-7). The Bot's memory and every other message's records MUST stay.
  - **Answers.** 204 where nothing of the tasks is left, identifiers the Bot was never given included, and done again. 200 with `{"keptBy": "<harness>"}` where the Bot's engine keeps a record of the tasks that the daemon cannot remove, or has not yet removed, the rest having been removed. Since 0.62.0 the daemon removes opencode's records of a task whose session the workspace recorded. It answers `opencode` for a task that ran and of which it has no record, for a session it finds in no database, for a fork that may hold a copy, and where the removal is still to do. That one it does again, waiting longer after each failure and only while the Bot holds no task, and stops the Bot's workspace first; where the removal needs a program the computer does not have, the answer also carries `"missing": "<program>"`, such as `sqlite3`, and the removal is done once the program is there. Where it goes on trying, the answer carries `"retries": true`. 400 `invalid_request` for no identifier, more than 1000 or one that is none. 404 `not_found` where the Bot does not exist. 503 `temporarily_unavailable` where a record could not be removed or a run could not be seen to have ended, the Bot working on a task that is none of them among the reasons: the messages are not forgotten, and a client asks again.
  - **A client** asks only a daemon of 0.32.0 or later (VER-3), and says nothing is deleted before the answer is 204.
- **MSG-14.** Since 0.40.0. A message given with `suggest` true asks for what the person might say next. Where its task completes and the Bot's harness suggests it (interface 2's SUGG-1), a done message answers it as `suggestion`, one line of 1 to 500 bytes. A harness that suggests nothing, and an engine that has no suggestion, leave the member absent, and the daemon asks no model for one. The suggestion is what was said in a conversation: the daemon MUST hold it in memory alone, from the host's handing it (interface 9's SUGGEST-1) until the message is taken or the Bot is deleted, and MUST NOT write it to a file, a log, a metric, an event, a status or a refusal, so a daemon that restarted answers none. A message asking is one whose tokens are more, where the engine's suggestion is a further request.
  - **A client** sends `suggest` only to a daemon of 0.40.0 or later (VER-3): an earlier one would take the message and drop the member.
- **MSG-15.** Since 0.43.0. A message whose task began, and began again from its start because what it was running in was gone, answers `restarted` `true`, waiting or done: the Bot's workspace ended with the task in hand, as after the PC was turned off or the daemon stayed away for longer than a workspace waits for it. Work the first run did may be done twice, so a client says so before the answer. The daemon MUST keep it across its restarts. A task that goes on under another host or a daemon started anew is no such task, and neither is one that only runs again on another engine account (MSG-11). Where the daemon cannot tell, the member is absent.
- **MSG-16.** Since 0.46.0. A message may carry `conversation`, a name of 16 to 128 of `A-Z a-z 0-9 _ -` that the client drew at random: the conversation the message is the next turn of. The messages a client gives a Bot under one name continue one conversation of the Bot's harness, over restarts of the daemon and a move to another engine account; a message of another name, or of none, is given nothing that was said in it, and one of none is a conversation of its own. The daemon hands the name to the harness as interface 2's CONV-1 says, and answers a malformed one 400 `invalid_request`, repeating neither it nor `earlier`.
  - **`earlier`**, at most 64 KiB and only with `conversation`, is what was said in the conversation before, as the client keeps it. The harness is given it only where the conversation begins with the message (interface 2's CONV-4), so a client sends it with every turn. The daemon MUST drop it once the message is done.
  - **`conversationStarted`** `true`, waiting or done, says the conversation began with the message: the Bot held nothing of it, or could not continue it. It is absent where the conversation went on, and where the harness's adapter names no conversations. A client says that something was lost only where something was: a first message begins a conversation too.
  - **Whose words.** The client answers for what it puts under one name. It MUST NOT give words of another person, or a message from outside the place, under the name of a chat with the Bot's owner.
  - **Forgetting.** A harness keeps a conversation as one record. So `forget-messages` (MSG-13) naming any message of a conversation removes the harness's record of the whole conversation, whichever other messages of it stay, and the next message under the name begins it anew. The daemon MUST drop `earlier` of the conversation's other messages that wait, which may hold the words forgotten. Where `forget-messages` names only messages given without a `conversation`, the daemon cannot tell which conversation's `earlier` repeats their words, so those stay until that conversation is forgotten or its messages are done. The files the conversation's tasks worked on stay.
  - **A client** sends `conversation` only to a daemon of 0.46.0 or later (VER-3): an earlier one would take the message and drop the member, and each message is a conversation of its own there.
- **MSG-17.** Since 0.53.0. A message given with `sandboxOnly` true is for a sandbox alone, whatever its Bot's own declaration says of one (OBJ-10). Before each run of its task, one after a restart of the daemon or on another engine account included, the daemon MUST see whether the Bot's workspace runs with a sandbox. Where it does not, the daemon MUST NOT let the task run, and ends the message at once: `done`, `failed`, with the reason `noSandbox`, no `result`, and its files and variables dropped. It never runs again, also once the workspace has a sandbox. The daemon MUST keep `sandboxOnly` across its restarts as it keeps the message (MSG-6). A task that runs in a sandbox when the place changes ends with that workspace, and asks again as above.
- **MSG-18.** Since 0.55.0. Where a provider limits the memory of its workspaces (garam ADR-0469) and the kernel ended something of the Bot's for it while a message's task ran, the done message says so. It answers `stoppedForMemory` `true` where a command was ended and the task went on, and, where the task ended `failed` after a process of its conversation was ended and no other reason is known, the `reason` `outOfMemory`. A client tells the person in a line of its own. What cannot be read is not told of, and a daemon reads it as it answers the message, so a client that reads a done message once and keeps it has what was known then.
- **MSG-19.** Since 0.66.0. A message given with `screenConfirmed` true says that the Bot's owner gave it themselves at this computer. The daemon MUST answer the screen calls (SCREEN-10) of the task that handles that message, over a restart of the daemon too, and of no other task for it: a task that handles another message or none, and a task of the message once it is done, take nothing from it. A client MUST NOT set it for a message that anything but the owner started: an automation, a request from outside, another person, Bot or device, or an organization. A message with `screenConfirmed` true from an admitted uid that does not name the place owner MUST be refused as SCREEN-2 refuses, 403 `screen_forbidden`, and the Bot is given nothing.
  - **A client** gives such a message only to a daemon of 0.53.0 or later (VER-3), and gives it to no earlier one at all: that daemon would take the message, drop the member and run the task without a sandbox.

## Steps and stop

Since 0.41.0: a client that relies on these routes and on `newsAt` requires release 0.41.0 (VER-3). A step is a call that a message's task made: the Bot's host reports it to the daemon (interface 9's STEPS-1) and the daemon answers it to whoever reads the message, so that the person sees what the task does (bot ADR 0117).

- **STEPS-1.** `GET /daemon/v1alpha1/objects/Bot/{name}/messages/{id}/steps?after=<revision>&wait=<seconds>` answers `{"revision", "total", "steps"}`, with `Cache-Control: no-store`, to the place owner's uids alone (T-5): a step holds the commands a task ran and what they printed. Another admitted peer is answered 403 `steps_forbidden`.
  - **`revision`** grows with each change of the message's steps. **`total`** counts every step the message had, those no longer kept among them. **`steps`** are those that changed after `after`, each whole, in the order they started; all of them where `after` is absent or is a revision the message's steps never had.
  - **The wait.** Where `after` is the revision the steps are at, the daemon holds the request until they change, at most `wait` seconds, 0 to 50 and 50 where absent, and then answers none. It bounds the requests it holds with those of the watch (WATCH-7).
  - **What is refused.** 404 `not_found` for a message the Bot does not hold, one taken or forgotten among them; 400 `invalid_request` for an `after` that is no revision or a `wait` out of range.
- **STEPS-2.** A step has an `id`, its own among the message's, a `state` of `running`, `done`, `failed` or `cancelled`, `startedAt`, and `endedAt` once it left `running`, both of the daemon's clock. Where the host says them it has `parent`, the step of the subagent it is of; `name`, the tool's; `tool` and `server`, of a tool server; interface 2's `kind`; `label`, the phrase the model wrote; `title`; `subject`, what it acts on, or `command`; `output`, `outputCut` and `exitCode`. An ended step changes no more. A step still running when its task ends, when a task takes the message again, when its host ends or when its Bot is stopped, is `cancelled`.
- **STEPS-3.** A message's task is watched while a read of its steps is in hand and for 10 seconds after one. The host hears it in the answer to its report (interface 9's STEPS-3), and reports the output of a running step only while it is.
- **STEPS-4. The sizes, and a stop.**
  - **Sizes.** A step's `output` is at most 32 KiB, its beginning and its end where it is longer, with its size before in `outputCut`. A message keeps at most 256 KiB of output and 200 steps: past them the oldest ended steps lose their output, then the oldest running ones, and past the most steps the oldest ended steps go. `label` and `title` are one line of at most 120 characters, `subject` of 200, `command` at most 2 KiB. No character of `label`, `title`, `subject`, `name` or `tool` is one that draws nothing: a control, a format or direction character, a line separator, a zero-width character, a variation selector or a blank filler. And `name`, `tool`, `id` and `parent` at most 128 bytes. `CheckStep` is the rule. A bidirectional control in `command` or `output` is not refused: the daemon keeps it as a mark that shows, of as many bytes.
  - **Stop.** `POST /daemon/v1alpha1/objects/Bot/{name}/messages/{id}/stop` answers the place owner's uids alone, 403 `steps_forbidden` another, with 200 and the message as it now stands, and 404 `not_found` for one the Bot does not hold. A message whose task never began ends at once, `cancelled` with no result, and never begins. One whose Bot is stopped, which has no host for it, ends at once too, begun or not. Any other whose task began stands as it is until its host has ended it, which the daemon asks in the Bot's assignment (interface 9's STEPS-4), across its restarts until the message is done. A message that was asked to stop is given to no task again, a restarted host's included, and ends `cancelled`. A message that is done is not changed. The Bot and its other messages go on.
- **STEPS-5. Where steps are kept.**
  - The daemon MUST keep a message's ended steps with its record, for the daemon's own account alone to read, across its restarts, until the message is taken or forgotten or its Bot deleted. The output of a running step is held in memory until the step ends.
  - It MUST drop a step's output 7 days after the step ended, and keep its size.
  - No step and no part of one is written to a log, an event of the watch or a refusal, and a report of steps changes no object of the watch.
  - A message answers `newsAt`, when its host last reported anything of its task, and none before the first report.

## Tools

`PUT`, `GET` and `DELETE` on `/daemon/v1alpha1/objects/Bot/{name}/tools/{tool}`, `GET /daemon/v1alpha1/toolcalls`, `PUT /daemon/v1alpha1/toolcalls/{id}` and `POST /daemon/v1alpha1/toolcalls/handover`. Since 0.6.0: a client that relies on these routes requires release 0.6.0 (VER-3).

The client serves a Bot the tools the Bot declares in interface 1's controller mode: a `tools` entry with neither `server` nor a credential (TOOL-1 there). It tells the daemon which MCP tools each such entry offers, takes the Bot's calls of them, and answers each one (ADR 0061). The daemon speaks MCP to the Bot's harness and carries only the calls. These routes are the place owner's alone (TOOLS-5).

### Tool lists

- **TOOLS-1.** `PUT` gives the list of the MCP tools that the Bot's entry `{tool}` offers. The body is `{"tools": [...]}`, at most 128, with the `instructions` of TOOLS-6 where the client gives any, each with these members, and the daemon answers 200 with the list it now holds:

  | Member | Type | What |
  |---|---|---|
  | `name` | string | The MCP tool's name, 1 to 128 of `A-Z a-z 0-9 _ -`, unique in the list |
  | `title` | string | Optional display name |
  | `description` | string | Optional, what the tool does, as the Bot's model reads it |
  | `inputSchema` | object | The JSON Schema of the call's arguments, an object whose `type` is `object` |
  | `annotations` | object | Optional, MCP's tool annotations, passed as given |

- **TOOLS-2.** The daemon answers 404 `not_found` for a Bot that does not exist, and 409 `tool_not_declared` where the Bot declares no `garam`-mode entry named `{tool}`. A list that breaks TOOLS-1 is answered 400 `invalid_request`, and the daemon keeps the list it held.
- **TOOLS-3.** `GET` answers the list, 200, or 404 `not_found` where the Bot does not exist or holds none for `{tool}`. `DELETE` drops it, 204, or answers 404 `not_found` as `GET` does.
- **TOOLS-4.** The daemon MUST keep a list across its restarts, in DMN-4's directory, and MUST drop it when its Bot is deleted or its Bot's entry stops being a `garam`-mode one. The harness of the Bot is told of the list the daemon holds when it lists the entry's tools, and of none where the daemon holds no list.
- **TOOLS-5.** The daemon MUST serve the routes of this section only to the uids its configuration names as the place owner's, as T-5 serves a login, and MUST answer any other admitted peer 403 `tool_forbidden`. The calls carry the Bot's work and an answer acts as its tool server.
- **TOOLS-6.** The body MAY also carry `instructions`, a string of at most 8 KiB: what the client tells the Bot's harness of the entry, such as who the Bot is. The daemon keeps it with the list (TOOLS-4), and answers it as the `instructions` of MCP's `initialize` on that entry (DMN-9). It is given beside the Bot's own instructions and changes none of them. A longer one breaks TOOLS-1's list (TOOLS-2). Since 0.27.0.

### Calls

- **CALL-1.** A call is one MCP `tools/call` the Bot's harness makes of a `garam`-mode entry. The daemon holds it, open, until it is answered or ends (CALL-7). Each call has these members:

  | Member | Type | What |
  |---|---|---|
  | `id` | string | The daemon's identifier, 1 to 128 of `A-Z a-z 0-9 . _ -`, never given to another call, across restarts |
  | `bot` | string | The Bot's name |
  | `task` | string | The identifier of the message the Bot's current task handles: MSG-1's `id` for a message given over this API |
  | `tool` | string | The `tools` entry's name |
  | `name` | string | The MCP tool's name |
  | `arguments` | object | The call's arguments, as the harness sent them |
  | `deadline` | time | When the call ends unanswered (CALL-7) |

- **CALL-2.** `bot` MUST be the Bot whose credential the harness's request carried, issued by the place for that Bot, and never a value the request names. `task` MUST be the one the Bot's host reports as its task in hand when the call arrives. A call that arrives while the Bot has no task in hand is not held: the harness is answered `no_task` (CALL-8). The daemon decides no permission: the client decides on `bot`, `task`, the tool and the arguments, which are the Bot's own and untrusted.
- **CALL-3.** `GET /daemon/v1alpha1/toolcalls?wait=<seconds>` takes the calls no poll has taken, of every Bot, and answers `{"calls": [...]}`, 200, oldest first. Where none waits, the daemon MUST hold the request up to `wait` seconds and answer as soon as one arrives, and answers an empty list after it. `wait` is from 0 to 50 and defaults to 50; another value is answered 400 `invalid_request`.
- **CALL-4.** The daemon MUST answer each call to one poll at most, once, and never again: an answer the client did not read leaves the call to end at its deadline (CALL-7). A poll that its client ended before the daemon answered takes none. A client that serves tools keeps a poll waiting: it polls again at once after each answer.
- **CALL-5.** `PUT /daemon/v1alpha1/toolcalls/{id}` answers a call the client was given, with this body, and the daemon answers 204 and gives it to the harness as MCP's `CallToolResult`:

  | Member | Type | What |
  |---|---|---|
  | `content` | list | MCP content blocks, each an object with a string `type`, passed as given |
  | `structuredContent` | object | Optional, MCP's structured result, passed as given |
  | `isError` | bool | Optional, true where the tool failed, as MCP reads it |

  The body is at most 1 MiB, `MaxToolPayload`; a larger one, or one that breaks the table, is answered 400 `invalid_request`, and the call stays open. A call that is not open, never given, answered already or ended, is answered 404 `not_found`.
- **CALL-6.** A call's `arguments`, serialised, are at most 1 MiB. The daemon MUST NOT hold a larger one, and answers the harness `too_large`.
- **CALL-7.** A call ends, and the harness is answered a tool error (CALL-8), where:
  - no poll takes it within 5 seconds of its arrival, `ToolClaimWindow`, or longer as CALL-11 says: `no_client`;
  - it is not answered by its `deadline`, 2 minutes after its arrival, `ToolCallTimeout`: `timed_out`;
  - its Bot is deleted: `bot_deleted`.

  A call also ends where the harness's request ends before its answer, and on the daemon's restart, which ends the harness's request. A daemon that is told to end SHOULD let the calls in hand end first (DMN-9).
- **CALL-8.** A tool error is a `CallToolResult` with `isError` true and one `text` content block that starts with its code and a colon, such as `no_client: no client serves this tool`. The codes are `no_client`, `timed_out`, `too_many_calls`, `no_task`, `too_large` and `bot_deleted`, an open enumeration. A tool error ends the call, and not the task: the Bot's model reads it.
- **CALL-9.** The daemon MUST hold at most 16 open calls of one Bot, `MaxOpenToolCalls`. A call past that is not held: the harness is answered `too_many_calls`.
- **CALL-10.** A call of a tool name absent from the list the daemon holds (TOOLS-4) is not held: the harness is answered as MCP answers an unknown tool, a JSON-RPC error `-32602`.
- **CALL-11.** `POST /daemon/v1alpha1/toolcalls/handover`, with no body, says that another client serves the tools next, as where a program is replaced by its next version. The daemon answers 204, and answers every poll that waits with an empty list. Until the next poll, and for one minute at most, `ToolHandoverWindow`, a call that no poll takes waits for that minute's end in place of CALL-7's 5 seconds. A daemon that starts and holds a list from before (TOOLS-4) waits so for the client that served it. The client that hands over makes no poll after it, and still answers the calls it took. Since 0.39.0.

## Memory

`GET /daemon/v1alpha1/objects/Bot/{name}/memory`, `GET .../memory/{file}`, `POST .../memory/edit` and `POST .../memory/forget` let the place owner read a Bot's memory and change one line of it (ADR 0065). The memory is the Bot's own: it writes `MEMORY.md`, an index of one line per memory, at the root of its home, and a file of `memory/` for each topic (ADR 0059 decisions 1 and 6).

- **MEM-1.** The daemon reads and writes a file in the home of the Bot's first attachment's workspace, through interface 3's `ReadFileBounded` (release 0.10.0) and `WriteFile`, at `/workspace/MEMORY.md` and `/workspace/memory/{file}`. A Bot the place does not hold is 404 `not_found`. A Bot that has no such workspace (its first attachment is not a template of the `Bot` lifetime, or its class names no provider the daemon links) or whose workspace is not made yet is 404 `no_home`; one whose workspace does not run is 409 `workspace_stopped`. A daemon that links no workspace provider answers every Bot `no_home`.
- **MEM-2.** `GET .../memory` answers `{"file": "MEMORY.md", "content": "<text>"}`, which is empty where the Bot has written none. `GET .../memory/{file}` answers the same for one file of `memory/`, 404 `not_found` where it holds none. `{file}` is one path component matching `[A-Za-z0-9_-][A-Za-z0-9._-]*\.md` that holds no `..`, and 400 `invalid_request` otherwise. Interface 3 lists no directory, so the routes list none: the index is how a client finds a file.
- **MEM-3.** The daemon answers 413 `memory_too_large` for a file past 1 MiB (`MaxMemoryFile`), for a read and for a change, and a change that would leave a file past it. The daemon reads through interface 3's bounded read, which follows no link at any component of the path and stops at that bound, so a Bot cannot point a file of its home elsewhere: a path that passes through a link is 404 `not_found`, and a path that is no regular file (a FIFO, a device, a directory) holds no file and reads as none. A workspace provider that offers no bounded read serves no memory, and the daemon answers it 503 (`temporarily_unavailable`, as for a workspace it cannot reach).
- **MEM-4.** The routes are served to the uids the place names as its owner's (T-5) alone, and any other admitted peer is 403 `memory_forbidden`. The memory holds whatever the Bot saw, so a controller's connector is not served it (ADR 0058 decision 5).
- **MEM-5.** `POST .../memory/edit` takes `{"file": "MEMORY.md" or a file of memory/, "line": n, "was": "<the line's text>", "text": "<its new text>"}`. `line` counts from 1; `was` is not empty and one line; `text` is not empty, one line, at most 4096 bytes. The daemon replaces line `line` with `text`, keeping every other line, and answers 204. It answers 409 `memory_changed` where the file has no such line or the line is not `was`, so a client that read an older file changes nothing, and 404 `not_found` where the file does not exist. It writes nothing for a request it refuses.
- **MEM-6.** `POST .../memory/forget` takes the same body without `text`, and drops the line, with the rules of MEM-5. A body with `text` is 400 `invalid_request`, as an edit without it is.
- **MEM-7.** The daemon writes a file whole, as interface 3's `WriteFile` does, so a change the Bot's own write overtakes is lost, and the Bot's next task starts from the file as the last write left it: the Bot reads `MEMORY.md` at each conversation's start (ADR 0059 decision 5). The daemon orders its own changes.
- **MEM-8.** A daemon whose provider reads a file while following a link, or has no bound on its size, does not hold ADR 0059's reading rule; interface 3's next release adds both, and the routes stay served meanwhile (garam#2562).

## Screen

`GET /daemon/v1alpha1/objects/Bot/{name}/screen`, `GET .../screen/{target}/frames`, `POST .../screen/{target}/takeover`, `POST .../screen/{target}/handback`, `POST .../screen/{target}/input`, `POST .../screen/{target}/clear-profile` and `POST .../screen/confirm-task` let the place owner see and drive what a Bot's screen targets show (bot ADR 0106). A target is one the Bot declares on, `enabled`, of a kind the daemon runs, which is `browser`; the Bot's own calls of it are the screen tools of its tool socket, and these routes are the person's.

- **SCREEN-1.** `GET .../screen` answers `{"targets": [{"target": "browser", "state": "...", "held": false}]}`, one for each target the Bot declares on, in the declaration's order, and `[]` where it declares none. `state` is `ready` where no browser runs yet, `running`, or `stopped` where the place's decision refuses the target. A Bot the place does not hold is 404 `not_found`, and a `{target}` the Bot declares no such target on is 404 `not_found`.
- **SCREEN-2.** The routes are served to the uids the place names as its owner's (T-5) alone, and any other admitted peer is 403 `screen_forbidden`. What a target shows is what the Bot is shown, so no other account sees it.
- **SCREEN-3.** `GET .../screen/{target}/frames` answers `text/event-stream`: one event, `data: {"png": "<base64>"}`, for each frame of the target's current tab, the first at once and the next about every second, until the client closes the request or the target is no longer declared on. While no browser runs the stream carries the comment line `: waiting` in place of a frame. The daemon MUST keep a frame on this connection: it writes it to no file and no log, and sends it nowhere else.
- **SCREEN-4.** `POST .../takeover` marks the target held, starts its browser where none runs, and answers 204; one already held is 409 `screen_held`. `POST .../handback` ends the hold and answers 204; one not held is 409 `screen_not_held`. While a target is held every call the Bot makes of it is a tool error `taken-over`, which the Bot's model reads, and the Bot's references to the page are void once it is handed back. The Bot's call in hand of the target is cancelled at once and answers `taken-over`, a navigation the page has not finished included, and the take over is answered 204 once that call has ended and not before. A hold ends with the target's declaration being turned off, with a restart that the browser does not outlive (SCREEN-9), and with its lease (SCREEN-12).
- **SCREEN-5.** `POST .../input` takes `{"type": "click", "x": n, "y": n}`, `{"type": "text", "text": "..."}` or `{"type": "scroll", "dx": n, "dy": n}` and answers 204, only while the target is held (409 `screen_not_held` otherwise, before the body is read for its type). A `type` that is none of those is 400 `invalid_request`. A sign-in the person makes while holding is the Bot's: the browser's profile keeps it.
- **SCREEN-6.** The daemon starts a browser at the Bot's first call of the target or at the owner's take over, and for no Bot that declares no target on.
- **SCREEN-7.** `POST .../clear-profile` ends the target's browser, empties its profile (its cookies, sign-ins and stored data) and answers 204. A Bot that holds a task (ACT-2) is 409 `bot_busy`, and the profile is left as it was. The daemon checks the Bot's activity and empties the profile as one step, so that no call of the Bot starts a browser between the two.
- **SCREEN-8.** A hold the owner made is not the Bot's to end: the Bot's calls answer `taken-over` until the owner hands the target back, and resume after.
- **SCREEN-9.** A hold is written to no file. Since 0.39.0 it lasts over a restart of the daemon where the target's browser runs on over it, and ends with the browser otherwise.
- **SCREEN-10.** `POST .../screen/confirm-task` is the owner's confirmation (garam ADR 0366) that the Bot may use its screen for the task it has in hand, or for its next one where it has none, as a task given at the PC is. It answers 204. A Bot the place does not hold, and a Bot that declares no screen target the daemon runs, is 404 `not_found`. Until it is made, and where the task's message did not say it (MSG-19), the Bot's calls of the screen answer `not-confirmed`; it is written to no file. Since 0.39.0 it lasts over a restart of the daemon, for the task it was made for, where the target's browser runs on over it, and a restart asks again otherwise.
- **SCREEN-11.** The place's decision, which the declaration carries as the annotation `bot.garam.sh/tool-call-forbidden` (a comma list of connectors, `screen-browser` for the browser), refuses the owner's take over, input, stream and clearing of a target it forbids as it refuses the Bot's calls: 409 `screen_stopped`, with no browser started, and `GET .../screen` lists its `state` as `stopped`.
- **SCREEN-12.** A take over is a lease of one minute. The owner's frames and input renew it, and a take over that nothing renews, because its client ended with no hand back, ends and the Bot has the target again, with its references to the page void. The stream (SCREEN-3) makes a frame at most twice a second, and a frame larger than 4 MiB is not sent.

## Workspaces

`GET /daemon/v1alpha1/workspaces` and `GET /daemon/v1alpha1/workspaces/{name}`.

- **WS-1.** A read answers each workspace the daemon made through interface 3, with:

  | Member | Type | What |
  |---|---|---|
  | `name` | string | interface 3's name of the workspace |
  | `provider` | string | the provider's name, as PLACE-1 lists it |
  | `class` | string | the WorkspaceClass it was made from, when one was named |
  | `phase` | string, open | interface 3's phase: `pending`, `running`, `stopping`, `stopped`, `failed` or `unknown` |
  | `reason` | string | interface 3's reason, display text |
  | `for.kind`, `for.name` | strings | The Workspace object or the Bot it was made for |
  | `holder` | string | The Bot that holds it, absent when none does (ADR 0050) |
  | `version` | string | Since 0.43.0, the version of the daemon's software that runs it (WS-3) |

  A list answers `{"items": [...]}`, sorted by name.
- **WS-2.** Workspaces are read-only through this API. A client changes one by changing the object it was made for.
- **WS-3.** Since 0.43.0. Where a program of its own runs a workspace, which goes on while the daemon is replaced, `version` is that program's version, as VER-1's `daemon.version` is the daemon's. One that differs is a workspace still on another version than the daemon: it moves to the daemon's once its Bot has no task in hand, and not before the daemon's version has proved to run. It is absent where the workspace has no such program.
- **WS-4.** Since 0.49.0. Where the owner's client lists, beside a Bot's model key, the models that key is for, as it does for a key of a cloud that has names of its own for a model, a Bot of the host sandbox runs on that key the model it declares where that is one of them, and the first otherwise (interface 7's WS-1, bot ADR 0137). An earlier daemon has the Bot ask for the model it declares, which such a cloud does not have. A client MUST NOT offer such a key to the Bots of a daemon before 0.49.0.

## Folders

`GET /daemon/v1alpha1/objects/Bot/{name}/folders`, `POST .../folders/remove`, `GET /daemon/v1alpha1/folders` and `POST .../folders/remove` let the place owner see and remove what the Bots' workspaces keep on the PC: each workspace's data, with the Bot's memory and files, its HOME and its engine's folder (bot ADR 0116). Since 0.37.0.

- **DIR-1.** The routes are served to the uids the place names as its owner's (T-5) alone, and any other admitted peer is 403 `folders_forbidden`.
- **DIR-2.** `GET .../objects/Bot/{name}/folders` answers `{"folders": [{"path": "..."}]}`, one for each workspace of the Bot's that the daemon keeps on the PC: `path` is the folder that holds its data. It measures nothing, so that it answers as fast for a large folder. A Bot with none answers `[]`, and one the place does not hold 404 `not_found`.
- **DIR-3.** `POST .../objects/Bot/{name}/folders/remove` with `{"permanent": false, "conversations": false}`, each member optional, removes those folders and answers 204, and where there is none answers 204 too. The Bot MUST be stopped (STOP-3), else 409 `bot_busy`. The daemon MUST see each workspace stopped before it changes anything, since 0.67.0 those of the Bots that work for it too (OBJ-13), one deleted meanwhile among them, and let no task of the Bot begin meanwhile. It goes on though the client ends the request.
- **DIR-4.** Unless `permanent` is `true`, the daemon MUST move the folders to the trash of the freedesktop.org Trash specification 1.0, once it has removed for good every secret in them: the logins, keys and tokens an engine or a tool keeps in a file, the database an engine keeps its credentials in among them. With `conversations` `true` it MUST first remove the engines' records of the Bot's conversations too. It follows no link out of a folder and copies none. Where a folder has no trash it can be renamed into, which it finds by renaming an empty file it made beside the folder, it answers 409 `trash_unavailable` and has changed none; it MUST NOT then remove one for good unless a later request says `permanent`. It MUST make every rename it can take back before it removes anything for good. A move that fails leaves the folder, and the request made again goes on; a move cut short is taken back before the workspace starts again. A login the place keeps for an account (ACCT-1) is none of the Bot's folders and stays; a Bot's own (ACCT-12) goes when its object is deleted. Where something is mounted inside one of the folders, such as another disk, it MUST NOT reach into it: it answers 409 `folder_mounted` and has removed none, `permanent` or not. The daemon keeps each Bot's browser folder by the Bot's identity, removes its profile (SCREEN-7) with the folders, and moves what the browser saved to the trash as the rest. A browser folder that records no owner is no Bot's: it is listed as left (DIR-5) and removed only as DIR-6 says.
- **DIR-5.** `GET /daemon/v1alpha1/folders` answers `{"items": [{"bot": "...", "uid": "...", "path": "..."}]}`, what is left of each Bot the place no longer holds, one of its name's since made anew included, sorted by `bot`. The daemon MUST NOT remove one of these by itself.
- **DIR-6.** `POST /daemon/v1alpha1/folders/remove` with `{"uid": "...", "permanent": false}` removes what is left of that Bot as DIR-4 says, keeping its conversations, and answers 204; where nothing of it is left, 204 too. A body with no `uid` is 400 `invalid_request`.
- **DIR-7.** `POST .../objects/Bot/{name}/folders/check`, with no body, answers 204 where DIR-4 can move those folders to the trash and 409 `trash_unavailable` where it cannot, and 404 `not_found` for a Bot the place does not hold. It stops nothing and changes nothing of the folders, so a client asks it before it deletes anything.
- **DIR-8.** `GET /daemon/v1alpha1/folders/{uid}/size` answers `{"bytes": n}`, what is left of that Bot holds, following no link, and `0` where nothing of it is left. It takes as long as the folders are large.
- **DIR-9.** Since 0.64.0 the answer of DIR-5 names in `kept`, as `{"bot": "..."}`, each Bot the place holds that has two work folders of one workspace, one for running with the place's network and one for running without it, sorted by `bot` and each once, and leaves `kept` out where there is none. The Bot works in the one it worked in last, and the daemon MUST NOT delete or empty either by itself.\n
## Workers' files

A worker is a Bot whose `spec.worksFor.as` is `Worker` (OBJ-13). Since 0.69.0.

- **WFIL-1.** The routes below are served to the uids the place names as its owner's (T-5) alone, as DIR-1 says. Each names a worker; a Bot that works for none as a worker is 400 `invalid_request`. The other Bot is always the one it works for: no request names it.
- **WFIL-2.** `POST .../objects/Bot/{name}/clones` with `{"folder": "...", "branch": "...", "name": "..."}` makes in the worker's home a clone `name` of the one branch `branch` of the repository `folder` of the other Bot's home, on a branch named after the worker, and answers 200 `{"base": "..."}`, the commit it begins at. The worker need not have run. The clone MUST hold no configuration, hook or object store of the source's, and its `origin` MUST NOT name a user or a password.
- **WFIL-3.** `POST .../objects/Bot/{name}/take` with `{"clone": "...", "as": "...", "branch": "..."}` or `"files": [...]` brings a clone's branch back as `worker/{as}`, or its files into `from-workers/{as}/`, and answers 200 `{"base": "...", "commit": "..."}`, with no `commit` for files. It MUST replace nothing and move a branch only forward.
- **WFIL-4.** `GET .../objects/Bot/{name}/unsaved` answers what in the worker's home is nowhere else: `proved`, `repositories`, `files`, `more`, `unreadable`, `bytes` and `checked`. The worker MUST be stopped (STOP-3), else 409 `bot_busy`, and begins no task while it is looked at. `proved` MUST be `false` wherever anything was not checked.
- **WFIL-5.** `POST .../objects/Bot/{name}/unsaved/remove` with `{"checked": "..."}`, as WFIL-4 answered it, removes the worker's home and answers 204. The worker MUST be stopped. Where it ran, or a clone or a take reached it, since that check, it MUST answer 409 `folder_changed` and remove nothing; a restart of the daemon alone changes nothing.
- **WFIL-6.** A refusal of WFIL-2, WFIL-3 or WFIL-5 answers a code of the table of error codes and MUST leave both homes as they were.

## Changes of Bots

`GET /daemon/v1alpha1/bot-changes?bot=<name>` lets the place owner read what was created, changed and deleted of one Bot through this API. Since 0.63.0.

- **CHG-1.** The route is served to the uids the place names as its owner's (T-5) alone, and any other admitted peer is 403 `login_forbidden`. It answers `{"items": [...]}`, the newest first, and `[]` for a name the record holds nothing of, whether or not the place holds a Bot of it. A request with no `bot` is 400 `invalid_request`.
- **CHG-2.** The daemon MUST add to the record each create, change and delete of a Bot object made through this API that succeeds, and nothing for a put that changes no field. A line holds `bot`, the name; `change`, one of `created`, `changed` and `deleted`; `at`; `count`; `owner`, the object's; and `uid`, the peer's (T-4). It holds `byBot`, a Bot's name, where the daemon can tell that the peer is a process of that Bot's run with no sandbox, and leaves it out where it cannot: an absent `byBot` does not say that a person asked. A `changed` line holds `fields`, the changed paths under `spec`, `metadata.labels` and `metadata.annotations`, by the field names of the object's schema: a change of a WorkspaceClass it names is of `spec.workspaces`, and of its BotPool `spec.pool`. A client MUST take a `change` it does not know as `changed`. A path stops at a map and at a list, and a line holds no value of any field.
- **CHG-3.** The record is for reference and is not evidence. It is a file of the daemon's account, which a Bot that runs with no sandbox under that account can change, and such a Bot can also have a line name another Bot. A client MUST NOT present it as proof of who did what, and nothing may decide a permission by it.
- **CHG-4.** The daemon keeps the latest 200 lines of each Bot's name. A `changed` of the same `fields` with the same `owner`, `uid` and `byBot` within 10 minutes of the last joins its line, whose `at` becomes the latest one's, `count` their number and `since` the first one's. A delete removes the earlier lines of the Bot's name and adds one `deleted` line, which the daemon removes 90 days later, or earlier where it holds more than 500 of them, the oldest first.

## Controller bindings

`GET /daemon/v1alpha1/bindings`, and `GET`, `PUT` and `DELETE` on `/daemon/v1alpha1/bindings/{name}`.

- **BIND-1.** A binding carries these members. Its schema follows the controller binding file of garam-bot#1367, and the two MUST stay one schema.

  | Member | Type | What |
  |---|---|---|
  | `name` | string | A DNS label, never `cluster` |
  | `botTokenUrl` | URL | The controller's interface 6 server |
  | `messageSourceUrl` | URL | The controller's interface 11 server. When absent, the controller's Bots take messages from their inbox |
  | `trust` | PEM | The roots the controller's endpoints chain to |
  | `messageJwks` | object | The RFC 7517 JWKS that the controller's messages are signed with |
  | `toolBrokerUrl` | URL | The controller's tool broker, absent if it has none |
  | `origin` | string | Answered only: `api` or `file` |
  | `revision` | string | Answered only, as OBJ-1 |

- **BIND-2.** `PUT` answers 201 or 200 as OBJ-2 does, and takes `If-Match` as OBJ-7 does. `{name}` MUST equal the body's `name`.
- **BIND-3.** A binding of origin `file`, from the daemon's configuration, MUST be answered 403 `read_only` to `PUT` and `DELETE`.
- **BIND-4.** `DELETE` of a binding that some object still names as its owner MUST be answered 409 `owner_conflict`.

## Registrations

`POST /daemon/v1alpha1/registrations`, `GET /daemon/v1alpha1/registrations`, `GET /daemon/v1alpha1/registrations/{id}`, `POST /daemon/v1alpha1/registrations/{id}/claim` and `POST /daemon/v1alpha1/registrations/{id}/report`.

A registration hands a controller's one-time token from the client that has it, such as the PC app, to the controller's connector at the place. The daemon only holds the token and never reads it.

- **REG-1.** A create carries `controller`, a DNS label naming the controller, and `token`, an opaque string of at most 4096 bytes. It need not name a binding the place holds. The daemon answers 201 with the registration, without the token:

  | Member | Type | What |
  |---|---|---|
  | `id` | string | A UUID the daemon makes |
  | `controller` | string | As sent |
  | `state` | string, open | `Pending`, `Claimed`, `Registered`, `Failed` or `Expired` |
  | `message` | string | Display text, set by the report |
  | `createdAt`, `updatedAt` | RFC 3339 times | |

- **REG-2.** The daemon MUST keep the token in memory alone. It MUST NOT write the token to a disk, a log, a crash report or any answer but REG-4's. Every answer that carries a registration MUST leave the token out, apart from REG-4's, and so MUST the watch feed.
- **REG-3.** A registration still `Pending` one hour after its creation becomes `Expired`, and the daemon drops its token.
- **REG-4.** `claim` answers 200 with `{"token": <token>}` to the first claim of a `Pending` registration. It sets the registration to `Claimed` and drops the token. Every later claim, whatever the state, MUST be answered 409 `already_claimed`. Of claims that arrive at once, at most one is answered 200.
- **REG-5.** `report` carries `state`, `Registered` or `Failed`, and a `message`. It is accepted only for a `Claimed` registration and answers 200. In any other state it is answered 409 `already_claimed`.
- **REG-6.** The daemon keeps a registration in a final state (`Registered`, `Failed` or `Expired`) for at least 24 hours, then removes it. Registrations live in memory alone: a restart of the daemon drops them all, and with them any token.

## Logins

`GET /daemon/v1alpha1/logins`, `GET /daemon/v1alpha1/logins/{harness}`, `POST` and `DELETE` on `/daemon/v1alpha1/logins/{harness}/session`, and `POST /daemon/v1alpha1/logins/{harness}/session/code`. Since 0.4.0.

A login is the place owner's sign-in to a harness's own account, such as a Claude account for the `claude-code` harness, which the owner's Bots use in place of an API key (interface 2's `model.userLogin`). The owner signs it in through a session: the daemon launches the engine's own login command, answers the address it prints, and hands it the code the person pastes where it takes one. The engine writes the login where it keeps it, and the daemon keeps, reads, verifies, copies and moves none of it (bot ADR 0097, which replaced ADR 0058's login store). A login is the owner's alone, so the daemon serves these routes to the owner uids its configuration names (T-5).

- **LOGIN-1.** A read answers each login the place keeps, one for each harness whose own sign-in the place runs, with these members. A list answers `{"items": [...]}`, sorted by `harness`. A place that keeps none answers an empty list, and a harness it keeps no login for is answered 404 `not_found` on every route above.

  | Member | Type | What |
  |---|---|---|
  | `harness` | string | The harness, as interface 2 names it, such as `claude-code` |
  | `state` | string, open | `unknown` since 0.23.0; `loggedIn`, `missing` or `expired` from a daemon of an earlier release (LOGIN-2) |
  | `account` | string | Absent since 0.23.0 (LOGIN-2). From a daemon of an earlier release, the account signed in as the harness reported it. Display text |
  | `checkedAt` | RFC 3339 time | Absent since 0.23.0 (LOGIN-2). From a daemon of an earlier release, when the daemon last checked the login |
  | `message` | string | Display text |
  | `session` | object | The latest session (LOGIN-3), absent when none was started since the daemon's start |
  | `botSessions` | array of session | The session of every Bot whose workspace sign-in was started since the daemon's start, sorted by `bot` (LOGIN-12), absent when none was. Since 0.16.0 |

- **LOGIN-2.** Since 0.26.0 `state` of `claude-code` is what the engine itself answers about the logins of the place's accounts: `loggedIn` where one is signed in and not `expired`, `expired` where each signed-in one is, `missing` where none is signed in, `notInstalled` where the daemon finds no `claude` to run, and `unknown` where Claude Code answers neither. Since 0.29.0 a place that keeps an engine's accounts keeps them as login folders (bot ADR 0109), asks the engine in a sandbox, and says so of Codex too; the state is `unsupported` where the installed version of an engine takes no login from one: no Bot runs on a login of that engine and a session of it ends `failed` until another version is installed, which the daemon finds by itself. `loggedIn` says that Claude Code holds a login, not that the provider takes it. A daemon of 0.23.0 to 0.25.0 answers `unknown`. The login carries no `account` and no `checkedAt`. The daemon MUST NOT read, copy or verify what an engine's login wrote (bot ADR 0097); it asks the engine's own status command and nothing else. A sign-in that ends `succeeded` marks the account it signed in `ready`. `message` is display text. The enumeration stays open (VER-5), and a client reads a value it does not know as `unknown`. A change of any member of a login, a session's included, is a change of type `login` in the watch (WATCH-2).
- **LOGIN-3.** A session carries these members:

  | Member | Type | What |
  |---|---|---|
  | `id` | string | A UUID the daemon makes |
  | `state` | string, open | `starting`, `waitingForCode`, `verifying`, `succeeded`, `failed`, `cancelled` or `expired`. The first three are the session running |
  | `url` | URL | The address the person opens to sign in, present only while `waitingForCode` (LOGIN-5) |
  | `userCode` | string | The one-time code the person types at `url`, present only while `waitingForCode` of a device sign-in (LOGIN-10). Since 0.9.0 |
  | `takesCode` | bool | Whether the session takes a pasted code (LOGIN-6): `true` where the engine's login takes one, absent where it takes none — a device sign-in's session included (LOGIN-10) — and in the answer of a daemon of a release before 0.24.0. Since 0.24.0 |
  | `message` | string | Display text, such as why the session failed |
  | `reason` | string, open | Why a `failed` session failed, where a client acts on it: `codeRefused` where the engine said that it does not take the pasted code, so the client starts a new session and shows its `url`; `timedOut` where the engine neither finished the sign-in nor refused the code in time; `unsupported`, since 0.45.0, where the installed engine offers no such sign-in. Absent for any other failure and any other state. Since 0.30.0 |
  | `account` | string | The account the session signs in (ACCT-5), absent for the engine's own login. Since 0.11.0 |
  | `bot` | string | The Bot whose workspace the session signs in (LOGIN-11), absent otherwise. Since 0.15.0 |
  | `createdAt`, `updatedAt` | RFC 3339 times | |
  | `expiresAt` | RFC 3339 time | When a session waiting for its code expires (LOGIN-8), present only while `waitingForCode` |

- **LOGIN-4.** `POST …/session`, with no body or with the body of ACCT-5 or LOGIN-11, starts a session of the harness's login and answers 201 with the login, its new `session` in it. The daemon MUST hold the answer up to 60 seconds for the session to leave `starting`, and answers it still `starting` past that; the watch then carries the rest. It MUST answer 409 `login_in_progress` while a session of the harness is running, whoever started it. A session launches the engine's own login command and does nothing else with the login. Since 0.29.0 it runs in a sandbox, in a login folder made for it that no Bot has seen, which takes the account's place once the sign-in succeeded; an account made for `{"account": "new"}` is removed again where it does not (bot ADR 0109). The engine writes the login into that folder. The daemon MUST NOT read, copy, move or verify what the engine writes, MUST NOT keep a token or another credential of the login in memory or on a disk, and MUST NOT set one in any process's environment. A session is `succeeded` once the engine's login reports itself done: a command that ends signed in after the person finished at the address (LOGIN-10), or one that reports itself signed in after it took the code (LOGIN-6). It is `failed` where the command fails or reports no sign-in, with `message` the display text of why. A place that keeps no accounts of Claude Code answers a session of `claude-code` 400 `invalid_request`.
  - **Before release 0.23.0.** A session ran an engine's long-lived-token flow and wrote the token it printed to the place's login store once a call of the harness with it succeeded (ADR 0058, ADR 0062); for `claude-code` that flow ended with release 0.14.0 (bot ADR 0077). ADR 0097 removed the store, and no daemon of 0.23.0 writes one.
- **LOGIN-5.** The daemon MUST take `url` from what the harness's login prints, and from nothing a client sends. It MUST answer only an absolute `https` URL of at most 4096 bytes. Where the harness prints none such, the session fails, and the daemon answers no address.
- **LOGIN-6.** `POST …/session/code` carries `{"id": <session id>, "code": <the code the person pasted>}`. A `code` empty, longer than 1024 bytes, or holding a line break MUST be answered 400 `invalid_request`. Where the harness's latest session is not that `id`, or is not `waitingForCode`, the daemon MUST answer 409 `login_not_waiting`, so a session takes one code. Otherwise it hands the engine's login the code, holds the answer up to 60 seconds while the session is `verifying`, and answers 200 with the login. The session is `succeeded` once the engine reports itself signed in after the code, and `failed` where the engine refuses the code or reports no sign-in; either way the daemon reads nothing the engine wrote (LOGIN-4). A person who mistyped the code starts a new session. A session whose engine's login takes no code (LOGIN-10) is answered 409 `login_not_waiting`. A session says whether it takes a code as `takesCode` (LOGIN-3); a client that asks for a code by it requires release 0.24.0 (VER-3), since an earlier daemon's session holds no such member.
- **LOGIN-7.** The daemon MUST keep a code in memory alone, until it hands it to the engine's login, and MUST NOT write it to a disk, a log, an answer or the watch. It MUST NOT answer, log or put in the watch any part of the engine's output but the address of LOGIN-5 and the `userCode` of LOGIN-10, and MUST keep none of it past the run, since the engine may print a credential. The login itself is the engine's, where the engine keeps it, and no answer and no change in the watch carries any part of it (LOGIN-2, LOGIN-4). `account` is display text and no credential.
- **LOGIN-8.** A session still `waitingForCode` 10 minutes after its address was answered becomes `expired`, and the daemon ends the engine's login command. `DELETE …/session` ends a running session of the place's own login as `cancelled`, ends the engine's login command and answers 200 with the login; since 0.16.0 `DELETE …/session?bot=<name>` does so for that Bot's session (LOGIN-12) and no other. It answers 200 and changes nothing for a session that has ended, and 404 `not_found` where the harness has had no session since the daemon's start. A `DELETE` stops a `verifying` session too, since the daemon writes nothing the engine's run could be in the middle of (LOGIN-4). What the engine wrote before it was ended is the engine's, and the daemon neither reads nor removes it, apart from the folder it made for a `new` account (LOGIN-4, ACCT-5).
- **LOGIN-9.** The daemon keeps sessions in memory alone: a restart drops them, and a running one with them. The login outlives the restart, since the engine keeps it, and the daemon reads nothing of it at its start (LOGIN-2).
- **LOGIN-10.** Since 0.9.0. A harness whose own login ends by itself once the person finishes at its address, such as Codex's `login --device-auth` and, from 0.23.0 to 0.28.0, Claude Code's `claude auth login` of the place's own login (LOGIN-4), is a device sign-in. Its session is `waitingForCode` with `url`, and with `userCode` where the engine shows one, both taken from what the harness printed and from nothing a client sends; since 0.24.0 its session carries no `takesCode` (LOGIN-3), and no code goes back: `POST …/session/code` answers 409 `login_not_waiting` for it. The session becomes `verifying` once the engine reports that the person finished at the address, then `succeeded` once the engine's run ends signed in, or `failed` where it does not (the message carrying no part of the engine's output, LOGIN-7). The daemon reads, verifies and writes nothing of the login (LOGIN-4). LOGIN-8's expiry and cancel apply, and a cancel ends the harness's run. A client shows `userCode` beside `url` where there is one, and does not ask for a code; a client of an earlier release that ignores `userCode` shows an address whose code it cannot show.
- **LOGIN-15.** Since 0.58.0. A Bot that runs unisolated and on a login runs on a login of its own (garam ADR-0451 decision 9). The body of ACCT-5 MAY carry `"ofBot": <name>` with `"account": "own"`, which no account's id is, so that a daemon of an earlier release answers 404 and signs nothing in; it MAY stand beside `method`. It then signs that Bot's own login in: the account it has, else a new one, which stays only where the sign-in completes. It asks nothing of whether the Bot is unisolated yet, since its owner signs in before turning the isolation off. A Bot the place does not hold is answered 404 `not_found`; `ofBot` with another `account` or with none, or beside `bot`, and a Bot that is never unisolated (confined, one that requires a sandbox, one that runs on a key, another engine's than `claude-code`, a workspace of another provider, a place that turns no isolation off) are answered 400 `invalid_request`, and no session starts. Where the Bot is deleted, or has become one that is never unisolated, before the sign-in completes, the daemon MUST remove what was signed in and end the session `failed`. Until it is signed in, an unisolated Bot on a login does no work, and its waiting message's reason is `signInNeeded` (MSG-12).

## Accounts

`GET /daemon/v1alpha1/accounts/{harness}`, `PUT /daemon/v1alpha1/accounts/{harness}/order`, since 0.28.0 `GET /daemon/v1alpha1/accounts/{harness}/changes` and `GET /daemon/v1alpha1/accounts/{harness}/records`, since 0.34.0 `PUT /daemon/v1alpha1/accounts/{harness}/in-use` and `GET` and `PUT` on `/daemon/v1alpha1/account-switching`, and `PUT` and `DELETE` on `/daemon/v1alpha1/accounts/{harness}/{id}`. Since 0.10.0.

An account is one login an engine runs on: a subscription the owner signed in, or a paid API key. A place keeps the engine's own login as the account `default` and any number beside it, each a folder the daemon owns, readable by the daemon's account alone, and never sent to the garam server or to a client (ADR 0070). A Bot declares an ordered list of the accounts it may use (`spec.agent.accounts`, interface 1), empty for every account of the place. The Bot runs on the account in use where its list is empty or names it, and else on the first of its list (ACCT-10). Where that account reaches its usage limit it rests until the reset the engine names, though no longer than the limit's window is long (ACCT-9), or where it names none as ACCT-1 says, and where its provider refuses the login it is expired; at a limit the Bot waits, or goes on with another account where the person allows it (ACCT-11). A limit of one model alone does so for the Bots whose tasks run on that model, and the account's `state` stays `ready`. Accounts are the owner's alone, as a login is (T-5).

- **ACCT-1.** `GET` answers `{"items": [...]}`, the harness's accounts in the place's order, each with these members. A harness the place keeps no accounts for is answered 404 `not_found` on every route above. No member carries a credential (LOGIN-7).

  | Member | Type | What |
  |---|---|---|
  | `id` | string | The account's identifier, `default` for the engine's own login |
  | `label` | string | Display text: the name the owner gave the account (ACCT-3), else the email its engine names, else one of the daemon's own. A daemon writes an email to no log line and no error |
  | `kind` | string, open | `subscription` or `apiKey` |
  | `state` | string, open | `ready`, `resting`, `expired`, or since 0.26.0 `missing` where the engine reports no login in the account |
  | `restUntil` | RFC 3339 time | When a `resting` account is usable again, absent otherwise |
  | `restGuessed` | boolean | `true` where no engine named `restUntil`: it is when the daemon tries the account again, and a client shows no time for it. Absent otherwise. Since 0.42.0 |
  | `signIn` | string, open | `needed` or `mayBeNeeded` (ACCT-6), absent otherwise. Since 0.28.0 |
  | `waitingBots` | array of string | The Bots that wait for that sign-in (ACCT-6), absent where none does. Since 0.28.0 |
  | `usage` | array | How much of the account's usage limits is used (ACCT-9), absent where nothing is known. Since 0.31.0 |
  | `inUse` | boolean | `true` of the one account the harness's Bots run on (ACCT-10), absent of the others. Since 0.34.0 |
  | `bots` | array of string | The Bots whose next task runs on the account, or waits for it (ACCT-10), absent where none does. Since 0.34.0 |
  | `method` | string | `console` of an account signed in to as LOGIN-13 says, absent of any other. A client signs the account in again the same way. Since 0.45.0 |
  | `botIdentity` | string | The `identity` (OBJ-12) of the Bot whose own login the account is (ACCT-12), absent of an account of the place. Since 0.58.0 |

  Where the engine names no reset, the account rests an hour. Since 0.42.0, one that meets such a limit again after that rest rests twice as long as before, up to a day. It rests an hour again once a task completed on it, it was signed in again, or its last such rest ended more than a day ago.

  An account whose `restUntil` has passed is `ready`. A change of an account or of the order is a change of type `login` for the harness in the watch (WATCH-2).
- **ACCT-2.** `PUT …/order` carries `{"order": [<id>, ...]}`, which names each account of the harness once and no other, and answers 200 with the list in that order. Any other body is answered 400 `invalid_request`.
- **ACCT-3.** `PUT …/{id}` carries `{"label": <text>}`, one line of 1 to 128 characters, and answers 200 with the list. An account the place does not hold is answered 404 `not_found`, and a label that is empty, longer or holds a line break 400 `invalid_request`.
- **ACCT-4.** `DELETE …/{id}` removes the account and its login from the place and answers 204. `default` is the engine's own login and is refused with 400 `invalid_request`; an account the place does not hold is answered 404 `not_found`. A Bot that ran on the removed account moves to the next. Since 0.61.0, where the account is a Bot's own login (LOGIN-15) and the engine has a logout command, the daemon runs it on that login before the login goes; a logout that fails does not keep the account.
- **ACCT-5.** Since 0.11.0. The body of `POST /daemon/v1alpha1/logins/{harness}/session` (LOGIN-4) MAY be `{"account": <value>}`, where the value is `new`, to sign in a further account of an engine the place keeps accounts of, or the `id` of any held account, to sign that account in again (typically where its provider refused it, `expired`; a `ready` or resting one is accepted too). With no body, or `default`, the session signs in the engine's own login as before, and its `account` member is absent; for `new` or an id it repeats the value. An account removed while its session runs is not brought back: the session fails and no account is added. The session is the same session of LOGIN-4 to LOGIN-10 with these differences: it is the harness's one session, so a second one, of any account, is answered 409 `login_in_progress`; on success the folder the engine signed in is added to the place's accounts (`new`), or the named account is signed in again in its own folder (an id), and the engine's own login the Bots use is not changed. Since 0.23.0 the daemon reads none of the login (LOGIN-4), so it does not tell which account the person signed in to: the person signs an id's folder in to the account it names. A session that ends other than `succeeded` leaves every account as it was. A running session does not delay ACCT-1 to ACCT-4, which are answered as without one. A harness the place keeps no accounts of, or whose sign-in cannot add one, answers 404 `not_found` for the first case and 400 `invalid_request` for the second, and an id the place does not hold 404 `not_found`; a body that is not JSON of this shape is 400 `invalid_request`. A change of accounts is a change of type `login` for the harness (WATCH-2).
- **ACCT-6.** Since 0.28.0, at a place whose Bots run on login folders (bot ADR 0109). A daemon of such a place says what it asks the person about each account's login:
  - **`signIn` is `needed`** where no Bot runs on the account until the person signs in to it: it was never signed in to, its login is gone or another account's, or its provider refused it. Its `state` is then `missing` where it never held a login and `expired` otherwise.
  - **`signIn` is `mayBeNeeded`** where the engine has not said for ten minutes whose the login is, as where the PC is offline. The daemon asks the engine again by itself, and the person need do nothing: a client asks them for no sign-in. Since 0.30.0 its `state` is the one the account had, and no Bot is named in its `waitingBots`; before, its `state` was `expired` and the Bots that wait for the answer were named. It ends by itself once the engine answers, or at a sign-in.
  - **`waitingBots`** names, sorted, the Bots that wait for a sign-in that is `needed`: each is not stopped, runs on no model key, has no other account to run on now, and does not go on at one it had moved to before that sign-in was needed. A Bot is named by one account at most, so a person who signs in to every account that names a Bot has every Bot run. A client that asks for the sign-ins in one place asks for the accounts with `waitingBots`.
  - A change of `signIn` is a change of type `login` in the watch (WATCH-2). `waitingBots` changes with the harness's Bots too, so a client reads the accounts again after a change of a Bot's object.
  - A place with no login folders answers neither member, and a client then goes by `state`.
- **ACCT-7.** Since 0.28.0. `GET …/changes` answers `{"items": [...]}`, the changes of the harness's logins that the daemon saw, the oldest first, 500 at most over all harnesses, and none at a place with no login folders. Where there are more, the daemon drops renewals before any other. No member names whose a login is or carries a part of one.

  | Member | Type | What |
  |---|---|---|
  | `account` | string | The account's `id`, which the place may no longer hold |
  | `change` | string, open | `signedIn`: the person signed in. `renewed`: the file changed and the login is still the person's. `gone`: there is no login, or none the engine takes. `replaced`: it is another account's |
  | `at` | RFC 3339 time | When the daemon saw it |
  | `since` | RFC 3339 time | When the daemon last saw the login as it was, absent where it had seen none |
  | `bots` | array of string | Every Bot that ran on the login between `since` and `at`, sorted. Any of them could have made the change and the daemon cannot tell which, so a client that shows them blames none |

  A `renewed` change alone is no change in the watch.
- **ACCT-8.** Since 0.28.0. `GET …/records` answers `{"items": [...]}`, sorted by `folder`: the folders that the harness's Bots shared before the place had login folders, and that something stayed in which the daemon gave to no Bot. It deletes nothing there. An answer names no record. A change of it is a change of type `login` for the harness in the watch (WATCH-2).

  | Member | Type | What |
  |---|---|---|
  | `folder` | string | The folder's path on the PC |
  | `account` | string | The account whose folder it was, absent for the person's own |
  | `unknown` | integer | How many records of runs are of no one Bot, absent where none |
  | `unread` | integer | How many files could not be read, absent where none |
  | `leftBehind` | boolean | `true` where an earlier daemon made the account's folder again after it was set aside |
  | `engineNotes` | boolean | `true` where the engine's own notes are there, which it kept for all Bots together |
  | `notCopied` | array of string | The Bots whose records there could not be copied to them, which the daemon tries again at its next start |
- **ACCT-9.** Since 0.31.0. `usage` of an account is what its engine last said of the account's usage limits: Claude Code while a Bot's task ran on it, so an account no task ran on has none, and Codex where the daemon asks it whose the login is. The daemon MUST answer no value the engine did not say, and MUST NOT read a login or ask the provider for one. The entries are at most one for each of the three windows below, the shorter first, and the daemon keeps nothing said of any other:

  | Member | Type | What |
  |---|---|---|
  | `window` | string, open | `fiveHour`, `week` or, since 0.51.0, `month`: what the limit counts over, five hours, seven days or thirty |
  | `percent` | number | How much of it was used, 0 to 100, absent where the engine named none |
  | `limited` | boolean | `true` where the limit was reached, absent otherwise. The account's `state` says whether Bots run on it: one may go on past a limit |
  | `resetsAt` | RFC 3339 time | When the window begins anew, absent where the engine named none. It is never later than the window is long after `asOf`: a later one the engine named is cut to that |
  | `asOf` | RFC 3339 time | When the engine said so |

  An entry whose `resetsAt` passed, or with none one older than its window, is not answered, since nothing is known of the new window: a client shows it as unknown and not as 0. A sign-in to the account (ACCT-5) drops its entries and ends its rest: a `resting` account is `ready`. What a task that began before the sign-in says or fails of changes nothing of it. An account rests no longer than the window of the limit it reached is long, and seven days where the engine did not say which that is, thirty for Codex, whose words name a reset and no window, whatever time the engine named. A change of an entry other than of `asOf` alone is a change of type `login` in the watch (WATCH-2).
- **ACCT-10.** Since 0.34.0. One account of a harness is in use. `PUT …/in-use` carries `{"account": <id>}` and answers 200 with the list, in which that account alone is `inUse`. An account the place does not hold is answered 404 `not_found`, and one whose `state` is `expired` or `missing`, or whose `kind` is `apiKey`, 400 `invalid_request`: a Bot spends money on a key its person allowed it alone.
  - **A Bot whose `spec.agent.accounts` is empty, or names the account in use anywhere in it, runs on the account in use.** A Bot whose list does not name it runs on the first account of its list and is not moved: the person may have left the other out since it is another company's or billed otherwise. `bots` names, sorted, each Bot of the harness that runs on the place's logins under the one account its next task runs on or waits for, so that a client can say where a Bot stayed; whether it stayed for its own list is read from that list and `inUse`.
  - A Bot whose task runs as the account changes ends that task on the account it began on, and moves before its next.
  - A Bot that waits for a sign-in to the account it ran on moves too, since the person said where it is to go on.
  - Until the person chose one, the account in use is the first of the place's order that was signed in to, and it stays so where the order changes or its login ends. Where the account in use is removed, it is again the first that was signed in to.
  - A change of it is a change of type `login` for the harness in the watch (WATCH-2).
- **ACCT-11.** Since 0.34.0. Where an engine's switch is off, a Bot of it whose account reached a usage limit waits for the limit to end. Where it is on, the Bot goes on with the next account of its own list, or of the place's order where that is empty, that rests at no limit, needs no sign-in and is of the same `kind`, and is back at the account in use with its first task after that one's limit ended. Since 0.45.0 no Bot goes on so from or to an account whose `method` is `console`, whose use is billed: only the person has a Bot run there. Where the account in use is removed, the Bots go on with no such account by themselves either, and where the place holds no other none is `inUse` until the person says which or signs in to one. A Bot whose own list names not the account in use passes over such an account in it, but where the list names nothing else. A login that its provider refused moves no Bot in either case. Before 0.34.0 every Bot went on so. Since 0.48.0 `GET /daemon/v1alpha1/account-switching` answers `{"auto": <boolean>, "claude": "on" | "off" | "unset", "codex": <boolean>}`: `claude` is the switch of `claude-code`, `on` until the person turns it off, `codex` that of every other engine, `false` until they turn it on, and `auto` is `true` where both are on. A switch `on` by default moves a `claude-code` Bot between subscriptions alone, and one the person turned on between paid keys too: a `PUT` of `true` without `ifUnset` turns it on so, as does the one switch of a release before 0.48.0. A daemon that could not read what it kept of the switches and the account in use answers `claude` `off` and `codex` `false`. `claude` is `unset` where a daemon before 0.48.0 kept the switches and did not say whether the person had turned its one switch off, and a Bot then waits as where it is off. `PUT` sets what its body names of `claude`, `codex` (booleans) and `auto` (both), and answers as `GET` does; a body that names none of them is 400 `invalid_request`. With `"ifUnset": true`, `claude` is taken only where it is `unset`. From 0.34.0 to 0.47.0 both requests carried `{"auto": <boolean>}` alone, one switch for every engine, `false` until the person changed it.
- **ACCT-12.** Since 0.58.0. An account of LOGIN-15 is one Bot's own and carries `botIdentity`. That Bot runs on it while it is unisolated, and on no other account; isolated, it runs on the accounts its list and the place give it, as before. No other Bot runs on it, whatever its list names, it is never `inUse`, ACCT-10 refuses it with 400 `invalid_request`, ACCT-2's order need not name it, and it gives the place's login no state (LOGIN-2). ACCT-3 and ACCT-4 rename and remove it as any other. When its Bot is deleted the daemon signs it out and removes it, again where that failed. Turning the Bot's isolation on again removes nothing: the account stays, unused while the Bot is isolated, until it is removed. A record of an account that cannot be read gives the account to no Bot.
- **LOGIN-11.** Since 0.15.0. The body of `POST /daemon/v1alpha1/logins/{harness}/session` (LOGIN-4) MAY be `{"bot": <name>}`, which starts a sign-in of that Bot's own workspace instead of the place's: Claude Code's `claude auth login`, run in the workspace of the Bot's first attachment, so that the login is written inside the workspace by Claude Code and the daemon reads and copies none of it (bot ADR 0077, ADR 0079). It is served for `claude-code` and for a Bot whose harness is `claude-code`; another harness, or a body with both `bot` and `account`, is 400 `invalid_request`, a Bot the place does not hold 404 `not_found`, a Bot with no workspace of its own or none made yet 404 `no_home`, and one whose workspace does not run 409 `workspace_stopped`. Each Bot has a session slot of its own, so a second session of the same Bot is 409 `login_in_progress` and sessions of different Bots, or of the place's own login, run together; the login's `session` shows the place's own where one runs, else a running Bot's, and the session repeats `bot` (LOGIN-12 lists every Bot's). Unlike ACCT-5's, the person is shown a code: the session is `waitingForCode` with the address Claude Code printed, the person opens it, signs in and pastes the code it shows (LOGIN-6), and the session `succeeded` once Claude Code reports the workspace signed in (`claude auth status`), `failed` where it does not within 60 seconds, with `message` the display text of why. The daemon keeps the code in memory until it hands it to Claude Code (LOGIN-7), reads no file of the login, and changes the place's own login, its accounts and its Bots' auth kinds in no way. The login stays in the workspace's volume, so a workspace made again is signed in again. `DELETE …/session` (LOGIN-8) ends the sign-in in the workspace. A daemon of an earlier release ignores `bot` and would start the place's own sign-in, so a client requires 0.15.0 before it names a Bot.
- **LOGIN-12.** Since 0.16.0. A login of `claude-code` MAY carry `botSessions`, the session of every Bot whose workspace sign-in (LOGIN-11) was started since the daemon's start: each Bot's latest, running or ended, each repeating its `bot`, sorted by `bot`, and absent where none was started. It is written in every answer that carries the login: a read, the list, the state, a change of type `login` (WATCH-2), and the answers to a start, a code and a cancel. A session named in it is the one `session` of the same answer would show for that Bot, so a client follows its own Bot's session by the entry whose `bot` it started and whose `id` the start answered, and not by `session`, which shows one session of the several that may run together. A session of the place's own login or of an account is not listed. An entry ends and is replaced as a session does (LOGIN-8), and a start of the same Bot again replaces that Bot's entry. `DELETE …/session?bot=<name>` ends that Bot's running session and no other (LOGIN-8), and answers 404 `not_found` for a Bot that has started none; a `DELETE` without `bot` ends the session of the place's own login and no Bot's, so one Bot's cancel never ends another's. A daemon of an earlier release writes no `botSessions`, so a client that follows a Bot's session by it requires 0.16.0 and else follows `session`.
- **LOGIN-13.** Since 0.45.0. The body of ACCT-5 MAY carry `"method": "console"`, alone or beside `account`, which signs `claude-code` in to a Claude Console account, whose use is billed as the API's. The session is that of LOGIN-4 to LOGIN-10 in all else, and it makes no API key: where the installed Claude Code offers no such sign-in, the session is `failed` with the `reason` `unsupported` (LOGIN-3). Without `method` the session is the engine's usual sign-in, also for an account that was signed in this way before. Another value, a harness other than `claude-code`, or a `method` beside `bot` MUST be answered 400 `invalid_request` and start no session. The account is a login as any other: a Bot on it is `subscription` (OBJ-9). A daemon of an earlier release ignores the member and starts the usual sign-in, so a client MUST NOT send it to one.
- **LOGIN-14.** Since 0.47.0. The body of ACCT-5 MAY carry `"method": "browser"`, alone or beside `account`, by which the client says that the person opens `url` in a browser on the daemon's computer; a client MUST NOT send it otherwise. It is served for `codex`. The session ends by itself (LOGIN-10) with no `userCode`: its `url` sends the browser back to `http://127.0.0.1:1455/auth/callback`, where the daemon listens while the engine's sign-in runs, on that loopback address alone, and hands the engine in its sandbox each `GET` of that path under that `Host`, and nothing else. The daemon MUST take that call only from the user who started the session: it refuses a connection whose uid is not the one of the request that started it, and one whose uid it cannot read. The daemon MUST stop listening once the sign-in ends, is cancelled or expires, and MUST NOT log the request or its query. Where the daemon cannot listen there, the engine ends before it shows an address, or its `url` is not a page of `auth.openai.com` that returns to that address, the session is the device sign-in of LOGIN-10. A client that shows a session with neither `userCode` nor `takesCode` for `codex` offers the person the device sign-in, which it starts by ending the session and starting one without `method`. A client that sends it requires release 0.47.0 (VER-3).

## Provider links

Release 0.22.0 removes the route `PUT /daemon/v1alpha1/providers/mvmd/link` and the error code `link_forbidden`, which 0.18.0 and 0.20.0 added (LINK-1 to LINK-6, ADR 0086, ADR 0092). The link handed a PC's mvmd provider the caller of the single host's Machine API, and mvmd serves no Machine API any more: a PC runs its Bots in the OS sandbox and an organization's cluster reaches mvmd through agent-sandbox (ADR 0095, ADR 0099). The daemon answers the path 404 `not_found`, as any path it does not serve. The rule numbers LINK-1 to LINK-6 are not used again.

## Place credentials

`GET /daemon/v1alpha1/credentials/jwks`

The daemon issues the place's credentials to the host child (ADR 0047), which presents them to interfaces 6, 7 and 9. A server of one of those interfaces that is not the daemon, such as a controller's interface 6 server, verifies them here.

- **CRED-1.** The answer is an RFC 7517 JWKS of EC P-256 public keys, each with `kid`, `alg` `ES256` and `use` `sig`. It MUST hold every key that signed a credential still within its lifetime.
- **CRED-2.** A place credential is a compact JWS signed ES256 with a key of CRED-1. Its header carries the key's `kid`. Its claims are:
  - `iss`: `urn:garam-bot:place:<place id>`;
  - `sub`: the host child's instance (PLACE-1 `host.instance`);
  - `aud`: exactly one audience, that of the interface the credential is for. That of a controller's interface 6 server (BIND-1 `botTokenUrl`) is the binding's `name` followed by `-connector`, `garam-connector` for a binding `garam`, so a controller cannot present at another's server a credential it was sent;
  - `iat` and `exp`, with `exp` at most 3600 seconds after `iat`;
  - `jti`: unique.
- **CRED-3.** The daemon MUST make its signing keys in memory at each start and MUST NOT write them to a disk. A credential issued before a restart therefore stops verifying, as interfaces 6 and 7 require of their servers (their CRED-2). It SHOULD replace its signing key at least every 24 hours.
- **CRED-4.** A server that verifies a credential through this API MUST check the signature against CRED-1's JWKS, as well as `iss`, `aud` and `exp`. It MUST check that `sub` is the place's current `host.instance`. A Bot that a request names under interface 9's header MUST be one the place assigns to that instance: a Bot that exists, is not stopped (a pending stop is not yet a stop, STOP-6), and whose owner is the verifying controller's binding.

## Watching

`GET /daemon/v1alpha1/state` and `GET /daemon/v1alpha1/changes?after=<cursor>&wait=<seconds>`.

- **WATCH-1.** `state` answers the whole place in one snapshot, with these members:
  - `place`, as PLACE-1;
  - `objects`, as OBJ-1;
  - `workspaces`, as WS-1;
  - `bindings`, as BIND-1;
  - `registrations`, as REG-1;
  - `logins`, as LOGIN-1, since 0.4.0, and to the place owner's uids alone (T-5);
  - `cursor`, an opaque string.

  The snapshot is consistent: it holds every change up to `cursor` and none after it.
- **WATCH-2.** `changes` answers `{"cursor": <cursor>, "changes": [...]}`. Each change carries these members:
  - `type`: `place`, `object`, `workspace`, `binding`, `registration` or, since 0.4.0, `login`, which the place owner's uids alone are given (T-5). This is an open enumeration, and a client MUST skip a change whose `type` it does not know.
  - `key`: `place`; `<kind>/<name>` for an object; a login's `harness`; or the resource's name or `id`.
  - Either `value`, the resource as `state` answers it, or `deleted: true`.
- **WATCH-3.** The changes are coalesced. An answer names each key at most once, with its value at the time of the answer. It names every key that changed after `after`.
- **WATCH-4.** When a change exists after `after`, the daemon MUST answer at once. Otherwise it MUST hold the request for up to `wait` seconds and answer as soon as a change is made. An answer with no change carries the same cursor and an empty `changes`. `wait` is from 0 to 50 and defaults to 50.
- **WATCH-5.** A cursor carries the start of the daemon that made it. A cursor from another start, or one the daemon no longer holds, MUST be answered 410 `cursor_expired`. The daemon MUST hold a cursor for at least 10 minutes after making it.
- **WATCH-6.** A change becomes visible to `changes` within 1 second of the daemon making it, including the daemon's own writes of `status`.
- **WATCH-7.** The daemon MUST hold at least 16 concurrent `changes` requests. Past its bound, it answers 429 `too_many_requests` with a `Retry-After`.

## The client's obligations

These are what the client suite tests.

- **CLI-1.** The client reaches the socket as T-2 says. It reads discovery and reports an unsupported release as VER-3 says.
- **CLI-2.** The client ignores unknown members (T-6). It reads an open enumeration's unknown value as `unknown` (VER-5), and skips a change whose `type` it does not know (WATCH-2).
- **CLI-3.** On 410 `cursor_expired`, the client reads `state` again and continues from its cursor. It MUST NOT repeat `changes` with the expired cursor.
- **CLI-4.** The client backs off as T-9 says. It repeats `changes` at once after an answer, with or without changes.
- **CLI-5.** A controller MUST write only objects whose owner is its own binding, and MUST send `?owner=<its binding>` with each `DELETE`. It MUST NOT write an object of another owner or of origin `file`. It MUST NOT clear a stop flag, or cancel a pending stop, that it did not set.
- **CLI-6.** A client MUST NOT repeat a `claim` after any answer, or after no answer. It reports the failure and waits for a new registration. A connector reports every registration it claims, as `Registered` or `Failed` (REG-5).
- **CLI-7.** A client MUST NOT write a registration's token to a disk or a log. The client that created the registration drops its copy once the daemon answers 201.
- **CLI-8.** A writer writes no field newer than VER-4 allows.
- **CLI-9.** A client that signs a login in requires release 0.4.0 (VER-3). It MUST hand the person a session's `url` only where it is an absolute `https` URL, and otherwise reports the session as failed.
- **CLI-10.** A client MUST send a session's code once, and MUST NOT send it again after any answer or after no answer: it starts a new session instead. It MUST NOT write a code to a disk or a log, and drops it once sent.
- **CLI-11.** A controller MUST NOT start, answer or cancel a login's session, and MUST NOT read a login: a login is the place owner's, and the client that signs it in is one the owner uses, such as the PC app or the CLI. The daemon refuses such a call from a controller's peer (T-5).
- **CLI-12.** A client that serves tools requires release 0.6.0 (VER-3) and runs as one of the place owner's uids (TOOLS-5). It keeps a poll of CALL-3 waiting while it serves, answers each call it takes once, before its `deadline`, and decides each on its `bot` and `task` (CALL-2). It MUST NOT write a call's arguments or its answer to a log.

## Daemon obligations

What `garam-bot daemon` (goal 5.4) must do beyond serving the routes above. The server suite tests what a fixture can drive. The daemon's own tests cover the rest.

- **DMN-1.** The daemon sets `metadata.generation` on an object, from 1, and increments it on each change of `spec`. Every condition it writes carries the `observedGeneration` of the spec it acted on.
- **DMN-2.** The daemon writes each Bot's `Available` condition as interface 1 STA-2 sets it, from the host child's interface 9 reports, as ADR 0047 derives it:
  - `Paused` for a Bot its declaration has stopped (STOP-11);
  - `Paused` or `Stopped` for a Bot whose own Bot to work for is (STOP-12);
  - `Stopped` for a stopped Bot (STOP-3), or the host child's termination reason;
  - `Starting` until the host child first reports the Bot;
  - `Unresponsive` when the last report is more than 60 seconds old;
  - otherwise the reported condition.
- **DMN-7.** The daemon records a Bot's tasks (ACT-1) from what the host child tells it, and tells the host child of a pending stop (STOP-6). Interface 9 carries both (ADR 0047).
- **DMN-3.** The daemon writes each Workspace object's `Ready` condition as ADR 0050 derives it, with its reasons (`Running`, `Pending`, `Asleep`, `ClassNotFound`, `ProviderUnavailable`, `Failed`).
- **DMN-4.** The daemon keeps objects of origin `api`, stop flags, bindings of origin `api`, messages with their results (MSG-6), the identifiers given (MSG-7) and tool lists (TOOLS-4) across its restarts. It stores them in a directory that only its account may read. It keeps no secret value in the objects, flags and bindings: interface 1 names a secret only by reference (SEC-1). A message's environment is never kept (MSG-9). A message's files are kept until its task is done, in a directory the daemon's account alone may read, under no name a client gave (MSG-10). A message's content and result, and a tool list, are text the daemon keeps as given.
- **DMN-5.** The daemon re-reads its declarations directory on a change to it, and at least every 60 seconds. It applies the same admission to the directory's objects as OBJ-3 does. A file that fails admission is left out, and the daemon logs it by name. Since 0.67.0 the Bot that such a file declared before keeps its identity, its stop flag and its messages until the file declares it again or is removed, and runs nothing meanwhile. After a restart, which knows no Bot by a file that fails, that holds of each Bot the daemon kept an identity of and that no object is of, until no file fails.
- **DMN-6.** The daemon logs no request body and no `Authorization`-like value. It logs no registration token (REG-2), no login code, and no long-lived token, and it logs no harness output but the address of LOGIN-5 (LOGIN-7).
- **DMN-8.** The daemon runs one session of a login at a time (LOGIN-4) and keeps no login store: a Bot's engine uses the login where the engine keeps it (bot ADR 0097, ADR 0099).
- **DMN-9.** The daemon's tool proxy serves a Bot's `garam`-mode tools to its harness over MCP's Streamable HTTP transport, as interface 8's tool surface does, and answers MCP's `initialize`, `tools/list` and `tools/call` itself: the instructions and the list from TOOLS-4, and each call as CALL-1 to CALL-10 say. It reaches the harness through a Unix socket it binds into each workspace, so the Bot declares no network for it (ADR 0061). The daemon logs no call's arguments and no answer.

## How a third party drives it

The API needs no garam and no garam-bot library:

- **From a shell.** For example, `curl --unix-socket "$XDG_RUNTIME_DIR/garam-bot/api.sock" http://localhost/daemon/versions`, and `curl --unix-socket … -X PUT --data-binary @bot.json http://localhost/daemon/v1alpha1/objects/Bot/helper`.
- **By the CLI.** The `garam-bot` CLI is a client of this API, and every command it offers on a daemon maps onto one of the routes above.
- **As a controller** (ADR 0051 decision 6). A controller's connector:
  1. watches registrations for its own `controller` name, and claims its token;
  2. registers its binding;
  3. writes objects that name its binding as owner;
  4. follows `changes` and reads their status;
  5. verifies its Bots' place credentials as CRED-4 says.

  garam's host connector (garam#2134) was one such connector until garam ADR-0331 removed it, and the PC app (garam#2128) is a client that creates registrations, reads the state, and starts and stops Bots and shows their activity.

## Open questions

- Different rights for different peers, for example a read-only client.
- A stop flag on a BotPool, and a flag that applies to all of a controller's Bots at once.
- An OpenAPI document beside this file, should a client generator need one.
- Whether a sign-in needs a second confirmation: the daemon serves the login to the owner's uids, so a process running as one of them can sign the place into an account of its choosing (T-5).
- A route that signs a login out. Until one exists, a person signs out with the engine's own command, such as `claude auth logout`, since the daemon keeps no login to remove (LOGIN-4).
- A TCP listener for a client that cannot reach a Unix socket, such as a sandboxed desktop app. It would need authentication of its own.
