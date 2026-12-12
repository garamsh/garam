# ADR 0068: The daemon runs Codex's and opencode's own device sign-in and keeps the login they make in the engine login store

> Status: accepted
> Date: 2026-12-12

## Context

- ADR 0064 decision 6 left the owner to sign in with the engine's own command and import the result. garam#2552 has the app sign Codex, opencode and Antigravity in through interface 12's `logins/{harness}`, which today runs `claude setup-token` alone: it prints an address, the person pastes a code back, and the daemon takes one token (LOGIN-4, LOGIN-6).
- Codex's `codex login --device-auth` and opencode's `opencode auth login openai --method chatgpt-headless` print an address and a one-time code the person types in the browser, and end by themselves with the login written. No code comes back to the daemon, so LOGIN-6's pasted code does not fit.
- The opencode on this host, 2.4.6, keeps its credentials in a database (`opencode.db`), not in the `auth.json` ADR 0064 names. `opencode auth export` prints them as a JSON array, one entry for each credential (`id`, `integrationID`, `label`, `active`, `value`), and `opencode auth import` reads that back. `auth import` skips an entry whose `id` it already holds. Its Anthropic provider offers a key as its one method, so there is no subscription sign-in for it.
- `agy` documents a remote sign-in that pastes a code, keeps its session in the operating system's keyring, and names no headless command (garam#2635).

## Decision

1. **Interface 12 release 0.9.0 adds a device sign-in (LOGIN-10).** A session of a harness whose login is a device sign-in carries `userCode` beside `url` while it is `waitingForCode`. The person types the code at the address; the daemon takes the end of the run as the answer, so `POST …/session/code` answers 409 `login_not_waiting` for such a session. The session goes `verifying` once the engine holds a login, and `succeeded` once the daemon has verified and written it. Every other rule of LOGIN-3 to LOGIN-9 holds. The addition is optional and a client that ignores `userCode` shows the address alone.
2. **Codex and opencode are signed in on the host, in a sandbox of the daemon's own, as ADR 0062 does for Claude.** The run's `HOME` is a private folder of the daemon's for that run, which the sandbox binds writable at `/home/login`; the engine's program is found on the daemon's `PATH` at each run; the run reaches OpenAI's hosts (`openai.com`, `chatgpt.com` and their subdomains) on port 443 alone. The hosts are not yet read from a real run (garam#2552 asks for it, and neither engine is installed on the host this was written on); they are the ones the sign-in and a model call are known to need, and the final verify-on-pc run reads the rest. Codex runs `codex login --device-auth`; opencode runs `opencode auth login openai --method chatgpt-headless --standalone`, OpenAI alone, because `anthropic` has no subscription method (an API key is garam#2490's).
3. **What a sign-in writes follows ADR 0064.** The engine's login files of the run's folder are imported by `hostworkspace.ImportLogin` only after the engine's own authenticated one-turn call (`codex exec …`, `opencode run …`) with that login answers, so a login the provider refuses never reaches the store; a refusal ends the session `failed`, the text carrying no part of the engine's output (LOGIN-7). The import's checks are ADR 0064's: a link, a file past 1 MiB and a folder with no provable account are refused, and the account is recorded in `.account`.
4. **opencode's login is its export.** The store's `opencode/auth.json` is the output of `opencode auth export`, and the account reader reads that array: for an `oauth` value the claims of its `access` token, for a `key` value a digest of the key, and nothing else (an entry of another kind, or an `oauth` access token that proves no account, refuses the folder). Only opencode's own `auth export`, `auth import` and `auth logout` commands touch its database; no file of it is read. A workspace's private copy is seeded with that file at `.local/share/opencode/auth.json` as before, and the adapter, before it starts `opencode acp`, removes each seeded credential from the workspace's own database with `auth logout` and imports the file, because `auth import` would otherwise skip a credential the workspace already holds and a refreshed login would never replace the old one. This supersedes ADR 0064's `auth.json` of opencode's data folder as opencode's own file. opencode 1.x, which reads that file, is not supported. `garam-bot engine-login import opencode` runs `opencode auth export` itself unless `--from` names a folder.
5. **The daemon's own runs work on a private copy, as a workspace does.** A verification seeds a copy of the store's login in a folder of its own, runs the call, and writes the copy back under ADR 0064 decision 4 (the store unchanged since the seed, the account unchanged), under the same lock the workspaces' seeds and write-backs take. Each engine's copy step is one function (`hostworkspace.NewLoginCopy` and `LoginCopy.WriteBack`, with opencode's import and export as `install` and `harvest` in `internal/daemon/loginrun/engine.go`), so a later decision that changes what a copy carries (garam#2587) changes one place for each engine.
6. **Antigravity is not signed in from the app.** Its login is in the operating system's keyring and no headless sign-in is known (garam#2635); `logins` lists Codex and opencode alone, and the daemon refuses nothing else.

Rejected:

- **Pasting a code for Codex.** The device flow shows the code to the person and returns nothing, so there is nothing to paste; the browser-callback flow needs a local port the sandbox does not give.
- **Reading `opencode.db`.** The database's shape is opencode's own and changes with its versions; its export is the interface it offers.
- **Naming `anthropic` for opencode.** It offers no sign-in to run.

## Consequences

- A person signs Codex or opencode (OpenAI) in from the app at the address and code the session shows, and the daemon's store holds the login the engine made once the provider answered it.
- A refresh opencode makes inside a workspace stays in that workspace's database: opencode refreshes in its database, and the file the daemon writes back from is the seed, which it does not change, so the store keeps the refresh token the workspace has since spent. garam#2587 closes this by having the daemon perform the refresh and give workspaces no refresh token. Until then an opencode login lasts as long as its access token the first time it is spent, and signing in again renews it.
- The export's shape was read from `opencode auth import`'s own validation and a round trip of a made-up credential, not from a live OpenAI account; the final verify-on-pc run checks it with a real sign-in.
- Antigravity's workspace still has no login of the owner's.

## Signs the decision was wrong

- opencode changes the export's shape or `auth import`'s handling of an `id` it holds, and a seeded login stops replacing the old one.
- Codex's device flow stops printing its code on a line of its own, and sessions fail with "showed no address and code".
