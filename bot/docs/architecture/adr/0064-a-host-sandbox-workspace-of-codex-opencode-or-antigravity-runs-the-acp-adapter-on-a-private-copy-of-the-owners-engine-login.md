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
2. **Each engine's login is a folder of the place's store, one per harness, and never bound into a workspace.** `--engine-login-dir` names the store, and `<dir>/<harness>/` holds what the engine keeps in its own login folder: `.codex` for Codex, `.local/share/opencode` for opencode, and `.gemini` for Antigravity (not yet read from a real run; verify-on-pc). The owner fills it with `garam-bot engine-login import HARNESS` from the folder the engine's own command made. The import copies regular files and folders only, refuses a link, a device or a folder past 64 files or 4 MiB, writes modes 0600 and 0700 and prints no content.
3. **A workspace has a private copy.** At each start the provider copies its harness's folder, and no other's, into the workspace's own `HOME` at the engine's path, replacing what was there, so the engine reads and refreshes its login in the copy. The Claude login folder is bound into `claude-code` workspaces alone, and no engine store is bound into any.
4. **The daemon writes a refreshed login back, after a check.** When the workspace's process ends, the provider stages a copy of the workspace's folder beside the store under the same rules as the import, reads the account of the staged copy and of the store, and replaces the store with the staged copy only where they are the same account. Another account, no login, a link, a file of another kind or a folder past the limits is refused, logged without any content, and leaves the store as it was. The account is the account id of Codex's `auth.json`, and for opencode the providers of its `auth.json` with each OAuth login's account id and a digest of each API key. Antigravity has no account reader yet, so its copy is never written back: its store is the login, and each start copies it again.
5. **The sign-in routes are not in this ADR.** The daemon running each engine's own login (interface 12 `logins/{harness}`) is a follow-up issue; until then the owner signs in with the engine's own command and imports it.

Rejected:

- **A read-only bind of the store, as Claude's.** The refresh the engine writes fails, so the login stops working when its access token expires, after hours.
- **A writable bind of the store.** A process of the Bot could overwrite the owner's login with another account's, or read what another harness's refresh wrote, and there would be no point at which the daemon checks it.
- **The owner's home bound into the workspace.** Every file of the home would be open to the Bot, which ADR-0220 allows in developer mode alone.
- **One adapter entrypoint that picks the harness from the Bot.** The provider already has the harness at Create through the label, so the choice stays in the provider and the adapter takes its harness as an argument, as ADR 0048 has it.

## Consequences

- A refresh survives a workspace's stop, and a bot cannot alter the store while it runs: it changes its copy alone, and the daemon takes the copy back only for the same account.
- Two workspaces of one harness that refresh at once write back in turn, the later one winning. Both hold the same account, and each start copies the store again.
- A login that is wrong or replaced in the store reaches every workspace of that harness at its next start.
- The hosts each engine reaches its model at are not read from a run yet; the daemon's workspace network gives a Bot that declares no egress the public network. A Bot that declares egress must name them.
- The login is a long-lived secret in the daemon's account's store and in each workspace's folder, readable by whatever runs in that workspace, as Claude's token is (security.md).

## Signs the decision was wrong

- An engine keeps its login anywhere but the folder the table names, so the owner's login is imported and no workspace finds it.
- Refresh tokens rotate so often that the write-back, taken only when a workspace ends, leaves the store holding a token an engine has already spent.
- Owners want to sign in from the app, which this decision leaves to the sign-in routes.
