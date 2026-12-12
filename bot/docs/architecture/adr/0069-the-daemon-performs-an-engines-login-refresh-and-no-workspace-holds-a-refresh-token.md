# ADR 0069: The daemon performs an engine's login refresh and no workspace holds a refresh token

> Status: accepted
> Date: 2026-12-12

## Context

- ADR 0064 gave each Codex and opencode workspace a private copy of the owner's login and took the copy back when the workspace ended, where the account its tokens named was the recorded one. Its decision 4 states what that does not prove: a bot can keep the owner's real, signed `id_token` and access token and swap in a refresh token of its own account. The claims still name the recorded account, so the check passes, and the store then holds a refresh token that belongs to another account. Verifying the tokens' signatures would not close it, since the tokens the bot keeps are genuine (garam#2587).
- The refresh token is the only part of a login that mints new access tokens. A copy that carries one lets whatever runs in the workspace read it and use it elsewhere, and lets it write another into the store.
- Codex's `auth.json` and opencode's export hold, for OpenAI, a refresh token and an access token that is a JWT. The id token (Codex) or the access token (opencode) names the account and the OAuth client it was issued to (its `aud` or `client_id` claim). The issuer answers a refresh with new tokens that name the account the refresh token belongs to.
- The lead decided that the daemon performs the refresh, with no broker, and that opencode OAuth providers whose access token is no JWT stay refused (ADR 0064 decision 4).

## Decision

1. **The daemon alone holds a refresh token.** A workspace's copy of an engine's login has every refresh token emptied: Codex's `tokens.refresh_token`, and the `refresh` of each opencode `oauth` value. The member stays, with an empty string, because Codex's file is not read without it; an engine that finds no refresh token cannot renew the login and says so. An API key is untouched. The copy is made in one function for each engine (`tokensOf[harness].strip`, applied by `seedLogin`), which every copy the daemon makes goes through: a workspace's, and the daemon's own verification's (`hostworkspace.NewLoginCopy`).
2. **Nothing a workspace holds is written back.** The write-back of ADR 0064 decision 4 is removed, with `LoginCopy.WriteBack`. The store changes in three ways only: an import, a sign-in the daemon ran and verified (ADR 0068), and the renewal below.
3. **The daemon renews the store.** `hostworkspace.RefreshLogin` and the provider's renewal call the issuer with the store's refresh token (`POST https://auth.openai.com/oauth/token`, `grant_type=refresh_token`, with the `client_id` the login's own token names) where an access token ends within thirty minutes, or, where no token says an end, the end the file records (Codex's `last_refresh` plus eight days, opencode's `expires`) is that near or unknown. It does so before each workspace starts and before each verification, and on a timer every ten minutes while the provider runs. The address is a constant of the daemon: no login file and no token names where a refresh token is sent, and a redirect is refused. A token the issuer answers is read with a limit of 1 MiB, and what the daemon logs or answers carries neither a token nor the issuer's words.
4. **The answer must name the recorded account.** The renewed files are staged, and the account reader of ADR 0064 reads them: Codex's new `id_token`, opencode's new `access` token. Only where that account equals the one the import recorded in `.account`, the store is replaced from the staging folder. Where it does not, because the store's refresh token belongs to another account, nothing is written, the store is as it was and the renewal is logged without a token. The issuer is asked without `storeMu` held, under a lock of the store's own, and the store is swapped only if its files are still the ones that were renewed, so an import made meanwhile wins. The issuer may retire the refresh token it accepts: a renewed login that cannot be installed stays beside the store (`.renew`), the next renewal installs it where it names the recorded account, and the failure is logged as an error. The check is no longer against a copy a bot can shape: the claims it reads come from the issuer's answer to a refresh token the daemon holds.
5. **A running workspace's copy follows the store.** The provider notes the copy of each running workspace and, after a renewal that changed a store, writes the new files, still without a refresh token, over each copy of that harness through `placeLogin`, which opens each folder from the data folder down relative to the descriptor of the one before it with `O_NOFOLLOW`, so a path the workspace swaps for a link between two steps is never followed: a link or file in a folder's place is removed as itself, and each file is written under a new name and renamed over the old one. A workspace that runs for days therefore holds a valid access token, and a copy is forgotten when its workspace's process ends or fails to start.
6. **Where a renewal fails the workspace starts anyway.** An unreachable issuer or a refused refresh token leaves the store as it was, is logged, and the workspace starts with the access token the store holds; the engine's own call then reports the refusal as it does for any login the provider no longer accepts, and the app's `logins` check (LOGIN-2) shows it.

Rejected:

- **A refresh broker.** A second process holding the refresh token outside every workspace gives the same guarantee as the daemon doing it, and adds a process, a socket and a protocol between it and each engine. The engines do not offer a hook for it: the refresh is inside them.
- **Verifying the tokens' signatures.** The tokens the bot keeps are genuine, so the check passes for the attack.
- **Keeping the write-back for access tokens.** The copy holds the access token the daemon wrote; nothing the engine could write there is a login the daemon lacks.
- **Reading the endpoint from the token's `iss`.** A login file would then name where a refresh token is sent.

## Consequences

- A bot cannot swap a refresh token into the store, because it has none and nothing is read back from it.
- A refresh token the bot never held cannot leave the workspace, so a leaked workspace copy ends with its access token, at most the length of the token's life.
- The daemon makes a network call as its own account, outside any sandbox, to `auth.openai.com`. The host sandbox's proxy hosts are those of the engine runs (ADR 0068), not of this call.
- A workspace's engine cannot renew its login: one that runs while the daemon is down stops working when its access token ends, and one started with a store whose renewal failed carries the access token the store holds.
- A refresh token rotates at each renewal, so a store must not be shared by two daemons; the stores belong to one daemon (ADR 0064).
- The request's shape (a JSON body with `client_id`, `grant_type`, `refresh_token` and `scope`), the endpoint, and the client id read from the tokens' claims were written from the engines' own behaviour as documented, not from a live OpenAI account; the final verify-on-pc run checks them with a real sign-in.
- An opencode `oauth` entry of an integration other than OpenAI is kept in the store as it is and in a workspace's copy without its refresh token. The daemon renews no integration but OpenAI, because the address a refresh token goes to is a constant of the daemon and OpenAI's is the one that has been checked: the endpoint answers a JSON refresh request with a JSON error for an unknown client, no redirect. Such an entry works in a workspace until its access token ends.
- opencode's `expires` is kept in the unit the stored value used, milliseconds or seconds, and is set from the new access token's `exp`.

## Signs the decision was wrong

- Codex or opencode reject a login whose refresh token is empty at start, so no workspace of an engine starts with it.
- An engine does not read the renewed access token the daemon writes into a running workspace's copy until it restarts, so a long run fails at its first access token's end.
- The issuer rejects the daemon's refresh (another request shape, or a client id the claims do not name), so every store ages out; the renewal log names it without a token.
- An engine's OAuth login names no `client_id` or `aud` in its tokens.
