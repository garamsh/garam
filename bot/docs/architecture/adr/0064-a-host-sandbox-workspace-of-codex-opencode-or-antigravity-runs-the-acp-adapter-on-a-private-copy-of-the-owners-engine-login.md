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
3. **A workspace has a private copy.** At each start, the provider renews the store where its access token ends soon (decision 4; the issuer is asked without the daemon's login lock held), then, under that lock, writes its harness's login files with every refresh token emptied into the engine's folder below the workspace's own `HOME`, over the workspace's own, 0600 in a 0700 folder. The rest of that folder, the engine's configuration and history, is the workspace's own and stays across starts. The path is walked from the workspace's data folder by descriptors, each folder opened relative to the one before it with `O_NOFOLLOW`, so a link the workspace swaps in at any step, also while the daemon writes, is never followed: a link or file in the place of a folder or of a login file is removed as itself, and nothing it points at is touched. The Claude login folder is bound into `claude-code` workspaces alone, and no engine store is bound into any.
4. **The daemon alone holds a refresh token, and a workspace's copy is never written back.** The copy a workspace gets has every refresh token emptied (ADR 0069), so there is nothing in it the daemon could take back that it did not give. The daemon renews the store itself, through the issuer, before each start and on a timer, and writes the answer only where the account its tokens name is the account the import recorded in `<store>/.account` (a file no workspace sees and no copy carries). The account is read from the claims of the tokens (the issuer, subject and ChatGPT account of Codex's `id_token`; the same of each opencode OAuth entry's `access` token; a digest of each opencode API key), never from an `account_id` or `accountId` field, which the process that writes the file sets as it likes. An opencode entry that is neither an API key nor an OAuth entry with a JWT access token that has a subject names no account, so the folder is refused at import and at renewal. The store is replaced from a staging folder of its own, the old store kept until the new is in place and put back at the next use if a crash left only it. This replaces the compare-and-swap write-back this decision first made, which could not prove that the refresh token a bot returned was the owner's (garam#2587): a bot could keep the owner's real, signed tokens and swap in a refresh token of its own account, and its claims would still name the recorded account. Antigravity gives no account, and has no login copied at all (decision 5).

5. **Antigravity's login is not copied.** Antigravity's documentation (antigravity.google/docs/cli) does not name where `agy` keeps its credentials, so no path is guessed. Its workspace runs the adapter and has no login of the owner's; a follow-up issue settles the location from the CLI itself (garam#2574).
6. **The sign-in routes are ADR 0068's.** The daemon runs Codex's and opencode's own login through interface 12 `logins/{harness}` (garam#2552); the owner may still sign in with the engine's own command and import it.

Rejected:

- **A read-only bind of the store, as Claude's.** The refresh the engine writes fails, so the login stops working when its access token expires, after hours.
- **A writable bind of the store.** A process of the Bot could overwrite the owner's login with another account's, or read what another harness's refresh wrote, and there would be no point at which the daemon checks it.
- **The owner's home bound into the workspace.** Every file of the home would be open to the Bot, which ADR-0220 allows in developer mode alone.
- **One adapter entrypoint that picks the harness from the Bot.** The provider already has the harness at Create through the label, so the choice stays in the provider and the adapter takes its harness as an argument, as ADR 0048 has it.

## Consequences

- A bot cannot alter the store while it runs, and cannot put a refresh token of its own into it: its copy has no refresh token and is never read back (decision 4, ADR 0069). A workspace that runs past its access token's end holds the renewed access token the daemon writes into its copy.
- A login that is wrong or replaced in the store reaches every workspace of that harness at its next start.
- The hosts each engine reaches its model at are not read from a run yet; the daemon's workspace network gives a Bot that declares no egress the public network. A Bot that declares egress must name them.
- The login is a long-lived secret in the daemon's account's store and in each workspace's folder, readable by whatever runs in that workspace, as Claude's token is (security.md).

## Signs the decision was wrong

- An engine keeps its login anywhere but the file the table names, so the owner's login is imported and no workspace finds it.
- An engine does not read a login whose refresh token is empty, or does not pick up the renewed tokens the daemon writes into a running workspace's copy, so a workspace fails where the owner's own engine would not (ADR 0069 names the signs).
