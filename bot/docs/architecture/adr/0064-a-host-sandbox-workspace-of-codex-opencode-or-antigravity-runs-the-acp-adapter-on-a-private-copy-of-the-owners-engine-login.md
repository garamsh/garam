# ADR 0064: A host sandbox workspace of Codex, opencode or Antigravity runs the ACP adapter on a private copy of the owner's engine login

> Status: accepted
> Date: 2026-12-12

## Context

- garam#2518 follows ADR 0048's ACP bridge (`cmd/acp-adapter <harness>`): a Bot whose `spec.agent.harness` is `codex`, `opencode` or `antigravity` must run at a PC through `garam-bot daemon`, on the owner's own account for that engine (discussion 9, ADR-0226).
- The host sandbox ran one entrypoint, the `claude-code` adapter, and `hostImages()` named one harness, so any other harness was answered "the provider has no image for the harness".
- The owner makes each engine's login with the engine's own command (`codex login`, `opencode auth login`, `agy`), which leaves it in the owner's home. The packaged daemon is the system account `garam-bot` with `ProtectHome`, and a workspace's home is a folder of its own, so that login is reached from neither.
- Codex and opencode rotate a refresh token inside the file they read. A login the engine cannot write is a login that stops working when its access token expires.
- ADR 0058 binds Claude's store read-only because the token is long-lived and never rotated; that does not carry over.

## Decision

1. **The host sandbox runs one entrypoint per harness.** `claude-code` keeps `claude-adapter`; `codex`, `opencode` and `antigravity` run `/usr/lib/garam-bot/acp-adapter <harness>` (`--sandbox-acp-entrypoint`). `hostImages()` names all four, each with no image. The daemon passes the harness to the provider in the workspace's label `bot.garam.sh/harness`, set for every harness but `claude-code`, so a workspace made before this ADR keeps its spec. A label that names a harness the provider has no adapter for is refused as unsupported.
2. **Each engine's login is its login file, kept in a folder of the place's store, one per harness, and never bound into a workspace.** `--engine-login-dir` names the store, and `<dir>/<harness>/` holds the engine's login file or files alone: `auth.json` of `.codex` for Codex, and for opencode the file `opencode auth export` prints, kept as `auth.json` (ADR 0068, which supersedes this record's `.local/share/opencode` database file for it). Nothing else of the engine's folder is copied in either direction, so one bot's configuration and session history never reach another's. The owner fills it with `garam-bot engine-login import HARNESS` from the folder the engine's own command made; the import reads the login files alone, refuses a link, a file past 1 MiB or a folder the account reader finds no provable account in, and prints no content.
3. **A workspace has a private copy.** At each start, under the daemon's login lock, the provider writes its harness's login files into the engine's folder below the workspace's own `HOME`, over the workspace's own, 0600 in a 0700 folder, and notes a digest of what it wrote. The rest of that folder, the engine's configuration and history, is the workspace's own and stays across starts. The path is walked without following a link: a link or file a bot planted in the place of a folder or of a login file is removed as itself, and nothing it points at is touched. The Claude login folder is bound into `claude-code` workspaces alone, and no engine store is bound into any.
4. **The daemon writes a refreshed login back only as a compare-and-swap, after a check.** When the workspace's process ends, under the same lock, the provider reads the login files of the copy with links refused at every step, and writes nothing where
   - the store's digest is no longer the one the copy was seeded from (another workspace refreshed first: the newer login is kept and the skip is logged without a value);
   - the copy is unchanged from its seed;
   - the account the copy's tokens name is not the account recorded for the store.

   Otherwise the store is replaced from a staging folder of its own, the old store kept until the new is in place and put back at the next use if a crash left only it.

   **What the account check proves.** The import records whose login the store holds in `<store>/.account`, read from the owner's own login, in a file no workspace sees and the copy never carries. A write-back derives the account from the claims of the tokens in the copy (the issuer, subject and ChatGPT account of Codex's `id_token`; the same of each opencode OAuth entry's `access` token; a digest of each opencode API key) and compares it with the record. It never reads an `account_id` or `accountId` field, which the process that writes the file sets as it likes. An opencode entry that is neither an API key nor an OAuth entry with a JWT access token that has a subject names no account, so the folder is refused at import and at write-back. **What it does not prove:** that the refresh token in the copy is the owner's. A bot can keep the owner's real, signed `id_token` and access token, which it can read in its copy, and swap in a refresh token of its own account. Its claims still name the recorded account, so the check passes and the store holds a login whose refresh token belongs to another account; the engine then refreshes into that account at its next use. No forging is needed, and verifying the tokens' signatures would not close it, since the tokens the bot keeps are genuine. The check guards against a swap that changes the tokens' claims, not against one that changes the refresh token alone. Closing it needs the daemon to perform the refresh itself and verify the `id_token` the issuer returns, or a refresh broker that holds the refresh token outside every workspace, so that no copy carries one (garam#2587). Antigravity gives no account, and has no login copied at all (decision 5).
5. **Antigravity's login is not copied.** Antigravity's documentation (antigravity.google/docs/cli) does not name where `agy` keeps its credentials, so no path is guessed. Its workspace runs the adapter and has no login of the owner's; a follow-up issue settles the location from the CLI itself (garam#2574).
6. **The sign-in routes are ADR 0068's.** The daemon runs Codex's and opencode's own login through interface 12 `logins/{harness}` (garam#2552); the owner may still sign in with the engine's own command and import it.

Rejected:

- **A read-only bind of the store, as Claude's.** The refresh the engine writes fails, so the login stops working when its access token expires, after hours.
- **A writable bind of the store.** A process of the Bot could overwrite the owner's login with another account's, or read what another harness's refresh wrote, and there would be no point at which the daemon checks it.
- **The owner's home bound into the workspace.** Every file of the home would be open to the Bot, which ADR-0220 allows in developer mode alone.
- **One adapter entrypoint that picks the harness from the Bot.** The provider already has the harness at Create through the label, so the choice stays in the provider and the adapter takes its harness as an argument, as ADR 0048 has it.

## Consequences

- A refresh survives a workspace's stop, and a bot cannot alter the store while it runs: it changes its copy alone, and the daemon takes the copy back only where its tokens name the recorded account, as far as decision 4 says.
- Two workspaces of one harness that refresh at once: the first to end writes back and the other is skipped, since the store moved; its next start copies the store again, so the newer token is the one kept.
- A login that is wrong or replaced in the store reaches every workspace of that harness at its next start.
- The hosts each engine reaches its model at are not read from a run yet; the daemon's workspace network gives a Bot that declares no egress the public network. A Bot that declares egress must name them.
- The login is a long-lived secret in the daemon's account's store and in each workspace's folder, readable by whatever runs in that workspace, as Claude's token is (security.md).

## Signs the decision was wrong

- An engine keeps its login anywhere but the file the table names, so the owner's login is imported and no workspace finds it.
- Refresh tokens rotate so often that the write-back, taken only when a workspace ends, leaves the store holding a token an engine has already spent.
