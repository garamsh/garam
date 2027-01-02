# Daemon local API v1alpha1 conformance

The tests an implementation of `README.md`'s daemon must pass, and the tests its client must pass, each named and mapped to the requirements it holds.

## The suite

The suite reaches a daemon only through its socket and the fixture below, never through its internals. It is built under `conformance/server/` beside this file, as a Go test behind the build tag `conformance`.

- `CONFORMANCE_SOCKET` is the path of the daemon's socket, and `CONFORMANCE_FIXTURE` the fixture command, split on white space. The suite runs as an account the daemon admits (T-4).
- `go test -tags=conformance ./daemon/v1alpha1/conformance/server/` runs it from `api/`. `make conformance-daemon`, from the repository root and a stage of `make ci`, runs it twice: against the reference daemon in `reference/`, which serves a place in memory from a directory of its own, and against `garam-bot daemon`, `internal/daemon/` served by the fixture below.

### The fixture

Each subcommand exits 0 and prints its answer as one JSON object, or exits non-zero and prints why. `reference/cmd/daemon-reference` is the reference daemon's fixture, run as `daemon-reference --dir DIR <subcommand>` against the daemon serving from `DIR`. `garam-bot daemon`'s fixture is the `daemon-fixture` verb of `cmd/garam-bot/`'s test binary (`cmd/garam-bot/daemon_fixture_test.go`), which takes the same subcommands and serves `internal/daemon/` from `DIR`.

| Subcommand | Does | Prints |
|---|---|---|
| `file-object FILE` | Places the object in `FILE`, an interface 1 manifest, as one read from the daemon's declarations directory: of origin `file` (OBJ-6). | `done` |
| `file-binding FILE` | Places the controller binding in `FILE`, as JSON, as one of the daemon's configuration (BIND-3). | `done` |
| `workspace put FILE` | Places the workspace in `FILE`, as JSON, among the place's workspaces, replacing one of its name. | `done` |
| `workspace delete NAME` | Removes the workspace `NAME` from the place. | `done` |
| `restart` | Restarts the daemon, keeping what DMN-4 keeps. | `done` |
| `task start BOT SUMMARY [--message ID]` | Tells the daemon, as `BOT`'s host does, that a task began (ACT-1), handling the message `ID` where it is given (CALL-2). | `done` |
| `task end BOT OUTCOME [--link URL] [--ago DURATION]` | Tells the daemon that `BOT`'s current task ended with `OUTCOME`, `DURATION` before now, now by default. | `done` |
| `message BOT ID OUTCOME RESULT` | Ends the task of `BOT`'s waiting message `ID`, as `BOT`'s host does, with `OUTCOME` and `RESULT` (MSG-3, MSG-5). `RESULT` is every argument after `OUTCOME`, joined by single spaces. | `done` |
| `step BOT STEP STATE [OUTPUT...]` | Tells the daemon, as `BOT`'s host does, that the step `STEP` of the task in hand, a call of the tool `Read`, is in `STATE` with `OUTPUT`, every argument after `STATE` joined by single spaces (STEPS-2). | `done` |
| `tool call BOT TOOL NAME ARGUMENTS` | Calls the MCP tool `NAME` of `BOT`'s `garam`-mode entry `TOOL` with `ARGUMENTS`, a JSON object, as `BOT`'s harness does through the daemon's tool proxy, and waits for the call to end (CALL-1, DMN-9). `ARGUMENTS` of `-` reads the object from stdin, for one too large for a command line. A fixture process that is killed ends the harness's request (CALL-7). `result` is the `CallToolResult` the harness reads, and `rpcError` the JSON-RPC error's `code` and `message` where MCP answers one (CALL-10). | `result` or `rpcError` |
| `tool pending BOT` | Names `BOT`'s open calls no poll has taken, oldest first, and changes nothing (CALL-3, CALL-5). | `ids` |
| `tool lapse` | Has the `deadline` of every open call pass now (CALL-7). | `done` |
| `credential AUDIENCE [--lifetime DURATION]` | Issues the place's credential for `AUDIENCE`, living `DURATION`, 10 minutes by default (CRED-2). | `credential` |
| `login url HARNESS URL` | Has the harness's next login print `URL` as its address (LOGIN-5). | `done` |
| `login code HARNESS [BOT]` | Names the code the engine's login takes for the session waiting for one, the place's own or `BOT`'s workspace sign-in (LOGIN-11), as the person would read it from the address; empty where the engine's login takes no code and ends by itself (LOGIN-10). | `code` |
| `login finish HARNESS [refused]` | Has the person finish, at its address, the place's own session whose engine's login takes no code: the engine's login ends signed in, or reports no sign-in with `refused` (LOGIN-10). A fixture whose engine's login takes a code need not serve it. | `done` |
| `denied-socket` | Names a socket serving the same place that admits no peer at all (T-4). | `socket` |
| `controller-socket` | Names a socket serving the same place to an admitted peer that is not a uid the place names as its login's, and the uid it does name, so its login and tool routes are refused (T-5, TOOLS-5). | `socket`, `owner` |

## Server suite

| Test | Holds |
|---|---|
| `server/transport/the-socket-is-its-accounts-alone` | T-3 |
| `server/transport/refuses-a-peer-not-admitted` | T-4 |
| `server/transport/ignores-unknown-members` | T-6 |
| `server/transport/reads-a-body-to-1-mib` | T-7 |
| `server/transport/answers-an-error-with-its-code` | T-8 |
| `server/versions/discovery-names-v1alpha1` | VER-1, VER-2 |
| `server/place/answers-the-place` | PLACE-1 |
| `server/place/answers-developer-mode` | PLACE-2: the answer holds `developerMode` as a bool, and it is `false` where no Bot runs without isolation |
| `server/objects/put-creates-then-replaces` | OBJ-1, OBJ-2 |
| `server/objects/lists-sorted-by-kind-then-name` | OBJ-1 |
| `server/objects/refuses-a-body-the-path-does-not-name` | OBJ-2 |
| `server/objects/admits-as-interface-1-does` | OBJ-3 |
| `server/objects/refuses-an-owner-not-bound` | OBJ-4 |
| `server/objects/refuses-a-change-of-owner` | OBJ-5, a PUT's and a DELETE's |
| `server/objects/a-files-object-is-read-only` | OBJ-1, OBJ-6 |
| `server/objects/holds-preconditions` | OBJ-7 |
| `server/objects/delete-clears-the-stop-flag` | OBJ-8 |
| `server/stop/stops-and-starts-a-bot` | STOP-1, STOP-3's condition, STOP-4 |
| `server/stop/the-flag-outlives-a-put` | STOP-2 |
| `server/stop/now-ends-the-current-task` | STOP-5, ACT-4 |
| `server/stop/after-current-waits-for-the-task` | STOP-6, STOP-7, STOP-9, ACT-7's `stopping` |
| `server/stop/after-current-is-cancelled-by-start` | STOP-8 |
| `server/stop/after-current-completes-at-once-with-no-task` | STOP-7, STOP-9 |
| `server/stop/refuses-an-unknown-mode` | STOP-5 |
| `server/activity/records-the-current-and-finished-tasks` | ACT-2, ACT-4's links, ACT-6's delete, ACT-7, ACT-8 |
| `server/activity/keeps-24-hours` | ACT-5 |
| `server/activity/keeps-200` | ACT-5 |
| `server/activity/is-dropped-by-a-restart-which-completes-a-pending-stop` | ACT-6, STOP-10 of a task of no message |
| `server/stop/after-current-waits-for-a-messages-task-over-a-restart` | STOP-10, STOP-7 |
| `server/stop/after-current-completes-over-a-restart-once-the-message-has-its-end` | STOP-10 |
| `server/stop/after-current-over-a-restart-is-cancelled-by-start` | STOP-10, STOP-8 |
| `server/messages/gives-reads-and-takes-a-message` | MSG-1's 201 and 409, MSG-3, MSG-7, its 409 after a take included |
| `server/messages/forgets-a-message` | MSG-13: a waiting message is forgotten and read no more, its identifier is not given again, forgetting it again or one never given answers the same, no identifier is 400, and an unknown Bot is 404 |
| `server/steps/follow-a-task` | STEPS-1, STEPS-2, STEPS-5: a step is read as it runs and as it ends, a read after the current revision holds and answers no step, a task's end cancels the step it left running, ended steps and their output are kept across a restart, and `newsAt` is set once the host has reported |
| `server/steps/go-with-their-message` | STEPS-5: the steps of a taken and of a forgotten message are 404 |
| `server/steps/wake-no-watch` | STEPS-5: a report of a step changes no object of the watch |
| `server/steps/refuses` | STEPS-1, STEPS-4: an unknown message is 404 for its steps and its stop, and a `wait` past 50 or an `after` that is no number is refused |
| `server/steps/stops-a-waiting-message-alone` | STEPS-4: a stop of a waiting message ends it `cancelled` with no result, a repeated stop changes nothing, the next message waits on, and a message whose task began is left to its host |
| `server/messages/refuses-a-message-it-cannot-take` | MSG-1's 404 and its identifier and content rules |
| `server/messages/keeps-across-a-restart-and-drops-with-the-bot` | MSG-6, MSG-8 |
| `server/changes-of-bots/are-the-place-owners-alone` | CHG-1's 403 and 400 |
| `server/changes-of-bots/records-what-changed` | CHG-1, CHG-2 but `byBot`, CHG-4's joined repeats and delete |
| `server/folders/are-the-place-owners-alone` | DIR-1 |
| `server/folders/refuses-what-it-cannot-remove` | DIR-2's 404, DIR-3's 404, 409 and 204, DIR-6's request rule and 204, DIR-7's 204 and 404, DIR-8's answer for nothing left |
| `server/memory/is-the-place-owners-alone` | MEM-4 |
| `server/memory/refuses-what-it-cannot-read-or-change` | MEM-1's 404, MEM-2's file rule, MEM-5's and MEM-6's request rules |
| `server/screen/is-the-place-owners-alone` | SCREEN-2 |
| `server/screen/refuses-what-it-cannot-take` | SCREEN-1's 404s, SCREEN-4's and SCREEN-5's refusals and input rules |
| `server/screen/is-taken-over-and-handed-back` | SCREEN-4's `held` |
| `server/screen/streams-frames-of-a-held-target` | SCREEN-3 |
| `server/screen/clears-the-profile-of-a-bot-with-no-task` | SCREEN-7 |
| `server/screen/confirms-a-task-of-a-bot-with-a-target` | SCREEN-10 |
| `server/screen/refuses-a-forbidden-target` | SCREEN-11 |
| `server/messages/takes-an-environment-and-answers-none-of-it` | MSG-9: a message given with `environment` is 201, and neither its `PUT`'s answer nor its `GET` holds a value of it; one whose environment breaks interface 2's ENV-1 is 400 `invalid` naming no value. That the daemon writes no value to its directory or a log, and gives it to the host for the message alone, the daemon's own tests hold (`internal/daemon`'s `TestMessageEnvironment_…`) |
| `server/messages/takes-files-past-the-body-limit-and-answers-none-of-them` | MSG-10: a message with two files, one of 2 MiB, so a body past T-7's 1 MiB, is 201, and neither its `PUT`'s answer, its `GET` nor the Bot's object holds a file's content. That the daemon keeps them readable by its account alone, across a restart and until the task is done, is the daemon's own tests' |
| `server/messages/answers-when-its-task-began` | MSG-11: a message answers no `startedAt` until its task begins, then the time it began, which a task that begins again and the message's end leave as it was. A start told once more sets no `restarted` (MSG-15) |
| `server/messages/refuses-files-it-cannot-take` | MSG-10: an empty name, `..`, a slash, a backslash, a control byte, a name past 255 bytes, a repeated name, a type with a newline, too many files, a file past its bound and files past the bound in all are each 400 `invalid` naming no content, and the message is not held |
| `server/tools/keeps-a-bots-tool-list` | TOOLS-1, TOOLS-3, TOOLS-4, TOOLS-6: kept across a restart, dropped with the Bot |
| `server/tools/refuses-a-list-it-cannot-take` | TOOLS-2: a Bot that does not exist, an entry with a `server`, a broken list |
| `server/tools/are-the-place-owners-alone` | TOOLS-5 |
| `server/tools/delivers-a-call-once-and-takes-its-answer` | CALL-1, CALL-2, CALL-3, CALL-4, CALL-5, its 404 before a poll takes the call and after the answer |
| `server/tools/ends-a-call-no-client-takes` | CALL-7's `no_client`, CALL-8 |
| `server/tools/ends-a-call-unanswered-by-its-deadline` | CALL-7's `timed_out`, CALL-5's 404 after it |
| `server/tools/holds-no-call-without-a-task-or-a-tool` | CALL-2's `no_task`, before a task and after it ends, and the task in hand, not one that ended; CALL-10 |
| `server/tools/holds-16-open-calls-of-a-bot` | CALL-9 |
| `server/tools/holds-no-call-past-1-mib` | CALL-6 |
| `server/tools/ends-a-call-of-a-deleted-bot` | CALL-7's `bot_deleted`, CALL-5's 404 after it |
| `server/tools/ends-a-call-the-harness-gave-up` | CALL-7's end with the harness's request, for a call no poll has taken |
| `server/tools/holds-a-call-for-the-client-that-serves-next` | CALL-11: a poll that waits ends, a call outlasts CALL-7's 5 seconds, and the next poll ends the wait |
| `server/tools/holds-a-call-of-before-the-handover` | CALL-11: a call that no poll had taken yet outlasts CALL-7's 5 seconds as well |
| `server/workspaces/answers-the-places-workspaces` | WS-1, WS-2 |
| `server/bindings/put-creates-then-replaces` | BIND-1, BIND-2 |
| `server/bindings/a-files-binding-is-read-only` | BIND-1, BIND-3 |
| `server/bindings/refuses-to-delete-one-in-use` | BIND-4 |
| `server/registrations/never-answers-the-token-but-to-a-claim` | REG-1, REG-2 |
| `server/registrations/answers-one-claim` | REG-4 |
| `server/registrations/takes-a-report-of-a-claimed-one` | REG-5 |
| `server/credentials/a-credential-verifies-against-the-jwks` | CRED-1, CRED-2 |
| `server/watch/state-holds-every-resource` | WATCH-1 |
| `server/watch/answers-a-change-at-once` | WATCH-2, WATCH-4 |
| `server/watch/holds-a-request-until-a-change` | WATCH-3, WATCH-4, WATCH-6 |
| `server/watch/coalesces-changes` | WATCH-3 |
| `server/watch/refuses-a-wait-out-of-range` | WATCH-4 |
| `server/watch/holds-16-requests-at-once` | WATCH-7 |
| `server/restart/expires-cursors-keys-and-registrations` | WATCH-5, REG-6's drop, CRED-3, PLACE-1, DMN-4 |
| `server/logins/answers-each-login` | LOGIN-1, its 404 |
| `server/logins/read-no-login` | LOGIN-2 since 0.23.0: every login is `unknown` with no `account` and no `checkedAt`, before and after a session that succeeds and one that fails, and the sessions' changes are login changes in the watch |
| `server/logins/a-session-answers-a-url-and-ends-as-the-engines-login-does` | LOGIN-3, LOGIN-4, and LOGIN-6 or LOGIN-10 as the fixture's engine signs in, WATCH-1's `logins` |
| `server/logins/refuses-a-second-session-until-the-first-ends` | LOGIN-4's 409, LOGIN-8's cancel |
| `server/logins/takes-one-code-of-the-current-session` | LOGIN-6: another session's `id`, a second code, a code out of bounds, on the place's own session where its engine's login takes a code and else on a Bot's (LOGIN-11) |
| `server/logins/say-whether-they-take-a-code` | LOGIN-3 since 0.24.0: `takesCode` is `true` on a session whose engine's login takes a code, the place's own or a Bot's workspace's (LOGIN-6, LOGIN-11), and where the fixture's engine takes no code for the place's own login, that session says it takes none and a code sent to it is refused (LOGIN-10) |
| `server/logins/a-sign-in-the-engine-refuses-fails-the-session-and-leaves-the-login` | LOGIN-4, and LOGIN-6 or LOGIN-10: a wrong code, or a finish the engine reports no sign-in of, fails the session, a wrong code with the `reason` `codeRefused` (LOGIN-3 since 0.30.0), and the login is as it was |
| `server/logins/never-answers-the-code` | LOGIN-7, in every answer and the watch, on the session `takes-one-code-…` uses |
| `server/logins/answers-an-https-url-alone` | LOGIN-5: `http`, `file`, an `https` URL with no host, one past 4096 bytes |
| `server/logins/a-restart-drops-the-session-and-keeps-the-login` | LOGIN-9 |
| `server/logins/are-the-place-owners-alone` | T-5: the place names its login uids, a peer that is not one of them is refused, and its state and its watch carry no login |
| `server/accounts/lists-the-accounts-in-the-places-order` | ACCT-1: the members, `default`, no credential, a harness with none refused |
| `server/accounts/says-which-need-a-sign-in-and-who-waits` | ACCT-6: `signIn` with a state that is no usable one, and `waitingBots` sorted, of Bots the place holds, and absent where no sign-in is asked for |
| `server/accounts/says-how-much-of-the-limits-is-used` | ACCT-9: each window once, `percent` of 0 to 100, no window that began anew |
| `server/accounts/lists-the-changes-of-the-logins` | ACCT-7: the oldest first, each of a known kind, `since` not after `at`, at most 500, a harness with none refused |
| `server/accounts/lists-the-folders-records-stayed-in` | ACCT-8: whole paths, something said of each, a harness with none refused |
| `server/accounts/sets-the-order-of-each-account-once` | ACCT-2: a taken order, one that leaves out, repeats or invents an account, and that a refusal changes none |
| `server/accounts/has-one-account-in-use` | ACCT-10: one account at most is `inUse`, no Bot is named by two, one that is chosen alone is, and one that is none or needs a sign-in is refused and changes nothing |
| `server/accounts/goes-on-with-another-account-only-where-the-person-says-so` | ACCT-11: what is set is answered for each engine, `ifUnset` sets nothing that is set, and a body that says nothing is refused |
| `server/accounts/renames-an-account` | ACCT-3: a label, an empty one, a line break, one too long, an account that is none |
| `server/accounts/refuses-to-remove-what-stays` | ACCT-4's refusals: `default`, an account that is none |
| `server/accounts/refuses-a-session-of-an-account-it-cannot-sign-in` | ACCT-5's refusals on each login: an account the harness does not keep, one the place does not hold, a body that is no JSON, and that a refusal starts no session |
| `server/logins/refuses-a-bot-session-it-cannot-sign-in` | LOGIN-11's refusals on each login: a Bot named with an account, a Bot of a place that does not hold it, a login that is not `claude-code`'s, and that a refusal starts no session |
| `server/logins/refuses-an-own-login-it-cannot-sign-in` | LOGIN-15's refusals on each login: a Bot's own login named with an account or a Bot's workspace, a Bot the place does not hold, and that a refusal starts no session |
| `server/logins/refuses-a-method-it-does-not-have` | LOGIN-13's refusals on each login: a method nobody defined, `console` beside a Bot, `console` of a login that is not `claude-code`'s, and that a refusal starts no session |
| `server/logins/list-every-bot-session-the-place-holds` | LOGIN-12: a refusal lists no session, and where the place signs two Bots' workspaces in, the login lists both, sorted by Bot, each in the read, the list and the answer to the start, and a cancel that names a Bot ends that Bot's session alone |
| `server/objects/report-each-bots-auth-kind` | OBJ-9 |
| `server/objects/report-a-declared-subscription` | OBJ-9 since 0.17.0: a Bot that declares `subscription` of a harness the place keeps no login for is `subscription`, one that declares `apiKey` of a harness the place keeps no login for is `apiKey`, and one that declares `apiKey` of a harness the place keeps a login for is still `subscription` |
| `server/objects/answer-each-bots-identity` | OBJ-12 since 0.57.0: a Bot's `identity` is a canonical UUID that stays over a replace and is not given to a Bot made again under its name, and a Bot nobody turned the isolation of off is not `unisolated` |

The `server/activity/` tests and the `server/stop/` tests of release 0.2.0 skip against a daemon whose discovery names 0.1. The `server/accounts/` tests skip against a daemon whose discovery names a release before 0.10, or whose place keeps no accounts of `codex`; the `server/accounts/refuses-a-session-…` test skips against one that names a release before 0.11, the `server/logins/refuses-a-bot-session-…` test against one that names a release before 0.15, and the `server/logins/list-every-bot-session-…` test against one that names a release before 0.16, and the `server/objects/report-a-declared-subscription` test against one that names a release before 0.17, and the `server/logins/read-no-login` test against one that names a release before 0.23, and the `server/logins/say-whether-they-take-a-code` test against one that names a release before 0.24, and the `server/logins/refuses-a-method-…` test against one that names a release before 0.45, and the `server/objects/answer-each-bots-identity` test against one that names a release before 0.57, and the `server/logins/refuses-an-own-login-…` test against one that names a release before 0.58. The `list-every-bot-session` test skips after its refusal control against a daemon whose place signs no Bot's workspace in, as one with no running workspace, and so do `takes-one-code-…` and `never-answers-the-code` where the place's own sign-in takes no code either; `say-whether-they-take-a-code` skips its device-sign-in half where the fixture's engine takes a code for the place's own login; both fixtures sign in with stand-ins for the engine's login, the reference daemon's taking a code for the place's own sign-in and `garam-bot daemon`'s ending by itself as Claude Code's does, and the daemon's own tests hold the real `claude auth login`. The `server/logins/` tests skip against a daemon whose discovery names a release before 0.4, or whose place keeps no login, and run on the first login it lists.

Every test that refuses carries its control, the same call that is answered, in the same test.

What the suite does not hold, and why:

- T-1 and T-2 name how the daemon is started and what it serves on which socket, which a suite at one socket does not see. T-5's login-to-owner rule is held by `server/logins/are-the-place-owners-alone`, through the fixture's `controller-socket`, which names an owner uid other than the daemon's own account. The client suite holds T-2's environment variable.
- STOP-3's removal from the host child's assignment, DMN-2 and DMN-3, and DMN-1's `observedGeneration` on the conditions they write, need a host child; neither daemon runs one yet (goal 5.4). DMN-1's generation, DMN-5 and DMN-6 are held by `internal/daemon/`'s own tests.
- DMN-4 is held across the fixture's `restart`, not across a new process: the reference daemon keeps its place in memory, and `garam-bot daemon`'s fixture builds a new service over the same state directory. `internal/daemon/`'s own tests hold it across a new service too.
- ACT-1 and DMN-7 name where activity comes from, and STOP-6's 5 seconds need a host child. ACT-3's rule on what a summary holds binds the host that writes it.
- REG-3's hour and REG-6's 24 hours are not waited out.
- WATCH-6 is held only as far as the tests wait. WATCH-7's 429 past the daemon's bound is not held: the bound is the daemon's own, and a daemon with none passes.
- The 60 seconds LOGIN-4 and LOGIN-6 hold an answer, LOGIN-7's disk and log, and LOGIN-8's 10 minutes, are not waited out or seen at a socket. LOGIN-4's rule that the daemon reads, copies and verifies nothing the engine's login writes, and sets no credential in an environment, binds the daemon's runs of Claude Code, which its own tests hold (`TestDaemon_OpensNoEnginesCredentialFile_ADR0097`, `internal/daemon/logins_test.go`, `internal/daemon/loginrun`); the suite holds what a client sees of it, LOGIN-2's `unknown`. LOGIN-8's ending of the engine's run, and DMN-8, are held by the daemon's own tests too.
- ACT-9 to ACT-12 need a host whose harness runs a subagent, which the reference daemon's fixture host does not: they are held by the daemon's own tests (`internal/daemon/activity_test.go`, `TestItems_*`), and the reference daemon answers no `items`, as ACT-9 lets a daemon whose host reports none.
- ACCT-9's values come of an engine's words during a task, and are held by the daemon's own tests (`internal/daemon/accountusage_internal_test.go`).
- ACCT-6's Bots that wait and MSG-12's reasons need a place of login folders and an engine whose login ends, and are held by the daemon's own tests (`internal/daemon/loginvalues_internal_test.go`, `internal/bot/driver_records_test.go`).
- STOP-11's Bot that its declaration has stopped is held by the daemon's own tests (`internal/daemon/pause_internal_test.go`), as the suite runs daemons whose interface 1 is of an earlier release.
- MSG-14's suggestion needs a harness that suggests one, and is held by the daemon's own tests (`internal/daemon/messages_test.go`, `internal/bot/driver_test.go`, `internal/bot/chat_test.go`).
- MSG-13's account needs an engine whose account reached its limit, and is held by the daemon's own tests (`internal/daemon/accountinuse_internal_test.go`).
- MSG-16's conversation needs a harness that keeps one, and is held by the daemon's own tests (`internal/daemon/messages_test.go`, `internal/bot/driver_test.go`, `pkg/hostworkspace/forget_test.go`) and the adapters' (interface 2's CONV-1 to CONV-4).
- MSG-19's message that may use the screen needs a browser that answers, and is held by the daemon's own tests (`internal/daemon/screenmessage_internal_test.go`).
- GIT-1 to GIT-6 need a sandbox on a PC and a repository to reach, and are held by the daemon's own tests and the host sandbox's.
- MSG-20's record and refusal and CALL-12 need a workspace whose connections the place sees, and are held by the daemon's own tests and the host sandbox's.
- MSG-17's message for a sandbox alone needs a place whose workspaces run with none, and is held by the daemon's own tests (`internal/daemon/messagesandbox_internal_test.go`).
- CHG-2's `byBot`, CHG-4's 200 lines, 500 lines, 10 minutes and 90 days need a run with no sandbox and a clock the suite does not have, and are held by the daemon's own tests (`internal/daemon/botchanges_internal_test.go`, `pkg/hostworkspace/caller_linux_test.go`). A runner in a unit of its own is tried with control groups the test states, not with a unit of the system.
- ENGINE-1 to ENGINE-7 need a place that fetches engines and a maker to fetch from, and are held by the daemon's own tests (`internal/daemon/engines_test.go`, `internal/daemon/isolationrefused_internal_test.go`, `internal/engines/engines_test.go`, `pkg/hostworkspace/fetched_linux_test.go`, `cmd/garam-bot/daemon_engines_linux_test.go`).
- DIR-4, DIR-5, DIR-9 and what DIR-7 and DIR-8 answer of a folder need folders on a PC, and are held by the daemon's own tests (`internal/daemon/folders_internal_test.go`, `pkg/hostworkspace/folders_linux_test.go`, `pkg/trash`).
- LOGIN-3's `timedOut` is not waited out, and is held by the daemon's own tests (`internal/daemon/botsignin_internal_test.go`).
- OBJ-13 and STOP-12 are held by the daemon's own tests (`internal/daemon/worksfor_internal_test.go`, `chat_internal_test.go`, `chatdelete_test.go`, and DIR-3's part by `TestFolders_RemoveStopsThoseThatWorkForTheBotFirst` and `TestFolders_RemovingAFolderStopsWhatSharesItFirst`) and by the host sandbox's (`pkg/hostworkspace/sharedhome_linux_test.go`), as STOP-11 is.
- WFIL-1 to WFIL-6 are held by the daemon's own tests (`internal/daemon/workfiles_internal_test.go`) and by the host sandbox's (`pkg/hostworkspace/workfiles_linux_test.go`, `bringback_linux_test.go`, `unsaved_linux_test.go`), as they need a sandbox.
- OBJ-11 needs an engine that names its plan, and is held by the daemon's own tests (`internal/daemon/confined_internal_test.go`) and, for the look at an installed engine, by `pkg/hostworkspace/enginelogin_linux_test.go`, with the Claude Code that ships too.
- OBJ-10 needs a workspace with no sandbox and LOGIN-2's `unsupported` an engine of another version, and are held by the daemon's own tests (`internal/daemon/unisolated_internal_test.go`, `internal/daemon/folderlogin_internal_test.go`, `pkg/hostworkspace/enginelogin_linux_test.go`).
- ACCT-5's session that signs an account in needs an engine's own device sign-in, and is held by the daemon's own tests (`internal/daemon/loginrun`, `internal/daemon/accountlogin_internal_test.go`).
- ACCT-4's removal of an account that is held changes the accounts the tests after it read, so it is held by the daemon's own tests (`internal/daemon/accountsvc_internal_test.go`). The daemon's choice of account, its rest at a usage limit and its expiry at a refusal need an engine that fails, and are held there too.
- CRED-4 binds the server that verifies a credential, not the daemon. VER-3 to VER-5 bind the client.
- CALL-7's end with the harness's request is held for a call no poll has taken, the one state a test reads without changing it: a taken call shows only to its answer, which would answer it if it were still open.

## Client suite

The suite for a client (CLI-1 to CLI-6, CLI-9 and CLI-10) is built under `conformance/client/`, beside the server suite. It is a Go package a client plugs into as a `client.Client` and runs with `client.Run`. It serves the client a scripted daemon of its own on a socket it names in `GARAM_BOT_DAEMON_SOCKET`, and a clock it moves, handed to the client as `Place.Now` and `Place.Sleep`: a wait of a minute takes no time, and the suite reads each wait the client asked for. `client.ReferenceClient` is the reference implementation, and `go test ./daemon/v1alpha1/conformance/client/` from `api/` runs the suite against it, as part of `make test`.

| Test | Holds |
|---|---|
| `client/CLI-1/a-client-reaches-the-socket-the-environment-names-and-reads-discovery-first` | CLI-1, T-2, VER-3: discovery before any other call |
| `client/CLI-1/a-client-reports-a-daemon-of-no-release-it-speaks-as-unsupported...` | CLI-1, VER-3: major and minor compared alone; a missing socket and a 503 reported as unreachable, not unsupported |
| `client/CLI-2/a-client-ignores-unknown-members...` | CLI-2, T-6, VER-5, WATCH-2: unknown members ignored, an open enumeration's unknown value read as `unknown`, a change of an unknown type skipped |
| `client/CLI-2/a-client-reads-a-Bot's-auth-kind...` | CLI-2, OBJ-9, VER-5: a Bot's auth kind read, an unknown one as `unknown` |
| `client/CLI-3/a-client-whose-cursor-expired-reads-the-state-again...` | CLI-3: the state read again, and the expired cursor never sent again |
| `client/CLI-4/a-client-repeats-changes-at-once-after-an-answer` | CLI-4: no wait after an answer, with or without changes |
| `client/CLI-4/a-client-whose-request-failed-waits-from-1-second...` | CLI-4, T-9: a 5xx and no answer alike, 1 second doubling to at least 30 |
| `client/CLI-4/a-client-waits-a-Retry-After-at-least` | CLI-4, T-9: a 429's and a 503's `Retry-After` |
| `client/CLI-5/a-controller's-delete-names-its-binding-as-the-owner` | CLI-5 |
| `client/CLI-6/a-client-never-repeats-a-claim...` | CLI-6: after a 200, a 409, a 503 and no answer |
| `client/CLI-1/a-client-signs-in-only-at-a-daemon-of-release-0.4-or-later` | CLI-1, CLI-9, VER-3: a daemon of 0.3 or 0.1 reported unsupported and sent no session |
| `client/CLI-9/a-client-hands-the-person-an-https-url-alone` | CLI-9: an `http` address never handed to the person |
| `client/CLI-10/a-client-never-repeats-a-code...` | CLI-10: after a 200 that failed the session, a 409, a 503 and no answer |

A client that signs no login in skips the last three: it plugs in as a `client.Login` where it does.

CLI-7, CLI-8, CLI-10's disk and log, CLI-11 and CLI-12 are not held: the suite sees what a client sends, not what it writes to a disk or a log, the client's `Client` writes no object, and which client a controller is the suite does not know. CLI-12 binds a client that serves tools, and the suite's scripted daemon serves no tool routes and `client.ReferenceClient` serves no tools: the hub, the one client that serves them, holds it in its own tests where it is built. The PC app and the `garam-bot` CLI bind their own clients to the suite where they are built.
