# ADR 0073: A claude-code workspace reads its Claude token from a folder of its own, so the daemon can keep more than one

> Status: accepted; follows ADR 0070 and ADR 0058
> Date: 2026-12-12

## Context

- ADR 0070 keeps accounts for the engines whose login the daemon copies into a workspace (codex, opencode). The place's Claude login is a long-lived token, `oauth-token`, in the login folder the daemon writes (ADR 0058), with no refresh token and no `.account` record.
- A claude-code workspace gets that whole folder read-only at `/claude-login` (`hostworkspace.LoginPath`). A further account's token kept in or beside that folder would be visible to every workspace, whichever account the daemon chose for it.

## Decision

1. **Further Claude accounts are kept outside the login folder.** `hostworkspace.Config.ClaudeAccounts` is a folder of the daemon's, a clean absolute path outside `LoginDir`, holding one folder per further account with the token as `oauth-token` (mode 0600). The login folder's own token is the account `default`. The provider refuses a `ClaudeAccounts` that is inside `LoginDir`, is `LoginDir`, or is set with no `LoginDir`.
2. **A workspace sees a folder of its own.** Where `ClaudeAccounts` is set, a claude-code workspace is not given `/claude-login`. The provider makes `<workspace folder>/token/` outside the workspace's data folder, binds it read-only at `/claude-token` (`TokenPath`), and points `CLAUDE_CODE_OAUTH_TOKEN_FILE` at `/claude-token/oauth-token`. It holds the token of the account the label `bot.garam.sh/engine-account` names, and nothing else.
3. **The copy is read as a login file is and replaced whole.** The token is read without following a link, as a regular file of bounded size, and written to a file beside the final name that is renamed over it, so a reader sees the old token or the new. An id that is no base name, has a dot, or names no folder is refused rather than seed another account's token. The token folder is made one level deep with mode 0700 (a folder already there is tightened, a link is refused), so a switch that races `Delete` finds no workspace folder and makes none. An account's folder is the daemon's own (`ClaudeAccounts` is outside every workspace), so it is taken as a folder as `LoginDir` is.
4. **A switch changes the file.** `SwitchAccount` (ADR 0070 decision 4) places the chosen account's token in the token folder of each running workspace of the Bot. Claude re-reads the file, so the Bot's next task runs on that account. A workspace that ended is not switched. The switch is per workspace, not all or nothing: it stops at the first that fails and answers how many it changed. The token file is removed when the workspace's process ends and when it is deleted, so no token stays on the host for a workspace that does not run. Developer mode (`Unsandboxed`) runs on the host and reads `TokenPath` as it read `LoginPath`.
5. **No change to interface 12 or to the Bot declaration.**
6. **Claude accounts are kept by the accounts store, by token digest.** `accounts.Store.WithClaude(login, dir)` makes the store keep `claude-code`: the default account is the token in `--user-login-dir`, and each further account is a folder of `dir` holding `oauth-token` (0600, folder 0700) and no refresh token and no `.account` record, replaced whole. `dir` is the folder the provider's `ClaudeAccounts` names, so the store and the provider read one place. A token proves no account (it names no email), so the account is a digest of the token (`hostworkspace.ClaudeAccount`, `claude/<sha256>`), and the id is a digest of that as for an engine: the same token is the same account whichever folder holds it, and the login folder's token is `default`. A token must be of the shape `claude setup-token` prints. The daemon never renews it (there is no refresh token). `hostworkspace.EnginePath` still names the engines the daemon copies and renews; `hostworkspace.AccountHarness` names the harnesses kept as accounts, Claude included.
7. **A further Claude account is signed in with the harness's own sign-in.** `loginrun`'s Claude harness implements `LoginAccountHarness` (ACCT-5): `SignInAccount` runs `claude setup-token` as the place's own sign-in does, verifies the token with the authenticated call, and instead of writing the login store hands it to the store's keep in a private folder (0700, token 0600) the daemon removes after, answering no digest, so the place's own login's verified state is not changed. A token the place already holds is refused with no part of it shown.
8. **The daemon option is `--claude-accounts-dir`.** It sets `ClaudeAccounts` and the store's folder, next to `--user-login-dir`, and is refused unless the host sandbox signs the login in at a pc: a container workspace is given the whole login folder and runs as the image's uid (ADR 0062), so a per-workspace token folder does not apply to it.

## Consequences

- With `ClaudeAccounts` unset, a place binds `LoginDir` whole as before.
- A place that sets `--claude-accounts-dir` keeps Claude accounts as it keeps an engine's: the Bot's list, the order, rest at a limit and expiry on a refusal (`accounts.Classify` already reads Claude's words), and a switch of the running workspaces' token file.
- Without `--claude-accounts-dir` nothing changes.
- Containers (`containerworkspace`) are unchanged and refused the option; accounts for container Claude workspaces would need a token folder the image's uid can read and a `SwitchAccount` there, which is its own decision.

## Rejected

- **Account folders under `LoginDir`.** Rejected: the whole-folder bind shows them to every workspace.
- **The token in the workspace's data folder.** Rejected: the workspace could rewrite it (ADR 0058 decision 4).
