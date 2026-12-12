# ADR 0079: A login session of Claude Code may name a Bot and sign in that Bot's workspace through the daemon

> Status: accepted; amends ADR 0077 decision 7
> Date: 2026-12-12

Decided for garamsh/garam#2748, part of #2733; the decision is the lead's comment on #2748 (sauce, 2026-12-12).

## Context

- ADR 0077 decision 5 has a container or mvmd Bot sign in to Claude Code inside its workspace, with no credential in the daemon's hands. The mechanism, `claude auth login` detached in the workspace with the code written to it, is `internal/daemon/workspacelogin`; no route of the daemon reached it.
- Interface 12's login session is the place's: `harness` and, since 0.11.0, `account` name what is signed in. A sign-in of one Bot's workspace is of one Bot, so the session needs the Bot's name. ADR 0077 decision 7 kept interface 12 as it was because a Claude account's session said nothing of what the daemon runs; a Bot's does.
- The person who makes a container or mvmd Bot is in the app, which can show an address and take a code, and has no terminal in the Bot's workspace.

## Decision

1. **The login session takes an optional `bot`.** The body of `POST /daemon/v1alpha1/logins/claude-code/session` may be `{"bot": <name>}` (interface 12 release 0.15.0, LOGIN-11), and the session repeats it. Each Bot has a session slot of its own, so a second session of the same Bot is 409 `login_in_progress` while Bots, and the place's own and its accounts' sessions, wait for none of each other. The `session` of the login shows the place's own session where one runs, else a Bot's running one, else the latest ended; the answers to the start and to the code carry the session they are about, and a cancel with no place session running ends the Bots'. A new resource was rejected: the session's states, code, expiry and cancel are the ones of LOGIN-3 to LOGIN-8, and a second resource would repeat each rule.
2. **`bot` and `account` are never given together,** and `bot` is served for `claude-code` alone. A Bot the place does not hold is 404 `not_found`, one of another harness is 400 `invalid_request`, one with no workspace made yet is 404 `no_home` and one whose workspace does not run 409 `workspace_stopped`, each answered at the start so that no session is made for it.
3. **The daemon signs in through the Bot's workspace provider.** It finds the workspace as a Bot's memory is found (MEM-1) and runs `workspacelogin` through the provider's Exec: the address is read with a short Exec, the code written with another, and `claude auth status` says whether the workspace is signed in. The session is `waitingForCode` with the address, takes the code (LOGIN-6) and is `succeeded` once Claude Code reports the workspace signed in, `failed` where it does not within 45 seconds. The daemon keeps the code in memory alone (LOGIN-7), reads no file of the login, and changes neither the place's own login, nor its accounts, nor a Bot's auth kind.
4. **The daemon adds no login entry for it.** A place that keeps no `claude-code` login has no PC account, its Bots are not on a subscription (OBJ-9, ADR 0058) and the session is refused as any Claude sign-in there is. Only a place that keeps the login serves the sessions, and the four Anthropic hosts (ADR 0077, garamsh/garam#2733) go to the Bots whose auth kind is `subscription` alone, as ADR 0077 decides. The wait for the address and for the code takes no lock of the place's logins and ends when the session is cancelled.
5. **The app shows the step once a Bot of such a workspace is made,** when its workspace runs: the address, a field for the code and the result. The person may skip it and sign in later from the Bot's page.

## Consequences

- A container or mvmd Bot's login lives in its workspace volume, outside the daemon, and a workspace made again is signed in again.
- At a place that keeps the `claude-code` login, the auth kind is still the place's, so an API-key Bot of it is also `subscription`; that is the existing rule of OBJ-9 and this decision changes none of it. A Bot declaration that says which login it uses would settle it and is for a later decision.
- When two Bots sign in at once, the login's one `session` shows one of them; a client follows its own by the answers it is given.

## Rejected

- **A new resource for a Bot's sign-in.** Rejected as decision 1 says.
- **Signing in through the host-side `claude auth login` and copying the folder into the workspace.** Rejected by ADR 0077: the daemon never reads or copies a login.

## Signs the decision was wrong

People run both login kinds in one place and the place-wide auth kind gives an API-key Bot hosts it should not have; or two Bots must be signed in at once and the login showing one session gets in the way.
