# ADR 0077: A Claude account is a Claude Code configuration folder the person signs in to, and the daemon never reads or copies a token

> Status: accepted; supersedes ADR 0073 and ADR 0076 in part; what an account's folder holds and the default account changed by [ADR 0109](./0109-an-engine-account-has-one-login-folder-on-the-pc-and-each-bot-an-engine-folder-of-its-own.md), once a daemon turns it on
> Date: 2026-12-12

Decided for #2734, part of #2343; the decision is the latest one on #2715 (sauce, 2026-12-12). Decision 6 records the #2715 decision on secret labels for both trees; platform ADR 0247 carries the same status line.

## Context

- Anthropic's terms forbid another product from keeping or brokering a user's claude.ai credentials (https://code.claude.com/docs/en/legal-and-compliance). ADR 0073 and ADR 0076 had the daemon run `claude setup-token`, keep each long-lived token in its own folder, copy one into every workspace and rename a new one over it at a switch. That is keeping and passing a subscription token.
- Several accounts that a person switches between at a usage limit stay a wanted feature (ADR 0070). Claude Code takes its whole login from one configuration folder, `CLAUDE_CONFIG_DIR`, which is how Orca keeps a profile per account.

## Decision

1. **An account is a folder.** `--claude-accounts-dir` holds one Claude Code configuration folder for each further account, named by a random id (no dot). The default account is the PC's own Claude Code configuration folder; `--user-login-dir` now names that folder and no longer a store the daemon writes (ADR 0058 decisions 1 and 2 are replaced: the daemon keeps no token store and does not sign the default account in).
2. **The person signs in inside the folder, with Claude Code's own login.** Adding an account makes its folder (mode 0700) and starts `claude auth login` there with `CLAUDE_CONFIG_DIR` set to it; the person completes the browser login. The daemon does not read what the login wrote, so the account's label is the person's, and whether an account is signed in is Claude Code's own answer to `claude auth status` in its folder; one the provider refuses shows as expired, until a sign-in through the daemon succeeds or a task runs on it.
3. **garam only chooses which folder a run uses.** A claude-code workspace is given the chosen account's folder, read-write, at `/claude-account` (`AccountPath`) with `CLAUDE_CONFIG_DIR` pointing at it and no other folder of the place. This replaces ADR 0058 decisions 3 and 4 for Claude (the read-only token store mount, the Bot's own configuration folder and `CLAUDE_CODE_OAUTH_TOKEN`). The Bot's code on the PC can read the folder's credentials, which are Claude Code's own; that is the "on this PC as it is" label of decision 6. No daemon or adapter path opens, reads, stages, copies or renames a credential file; the folder's contents are Claude Code's.
4. **Order, on/off and switching stay, per folder.** The order, the Bot's list, rest at a usage limit and expiry on a refusal are the store's, as ADR 0070 decides, over folders. A switch changes the folder the Bot's next workspace is started with (the `bot.garam.sh/engine-account` label); a workspace that is running keeps the folder it started with, because an environment variable and a bind are fixed at start. When that account is exhausted the daemon ends the run, and the next start uses the next enabled folder in the Bot's order, so a Bot is not left on an exhausted account while another is ready.
5. **Container and mvmd bots get no token from the daemon, and sign in inside the bot.** The decision covers both alike: the container provider has no token folder, no `ClaudeAccounts` and no `SwitchAccount` for Claude, and the person signs in to Claude Code inside the bot. #2733 is being widened from mvmd bots to container workspaces to carry that sign-in step; until it lands, a container workspace has no Claude login.
6. **Where a secret lives is shown by three labels, not "not protected" (amends ADR 0247).** "Kept outside the bot": an mvmd bot's API key (LLM gateway) and HTTP secrets (egress gateway); the bot holds a dummy value. "Inside the isolated bot": an mvmd bot's subscription login and secrets that are not HTTP, such as a database or SSH key; they are not visible outside the microVM. "On this PC as it is": ordinary desktop mode without mvmd, shown with "turn mvmd on to isolate it". Only "kept outside the bot" protects against a bot that is tricked into sending a value out. The screen is #2731.
7. **No change to interface 12 or to the Bot declaration**, because interface 12 names accounts by id and label and a sign-in session by `{"account": "new"}` without saying what the daemon runs or stores, so only the login session's command (ADR 0070 decision 8) and what it keeps change, not its shape.

## Consequences

- garam holds no Claude subscription token anywhere: the daemon's `oauth-token` files, the token folders of workspaces and the token scraping of the sign-in are removed.
- A person who had accounts under ADR 0073 signs each in again; their old token folders are not read and can be deleted.
- A Bot's running workspace does not move at a limit; the next one does.
- The mvmd gateway does not take, hold or substitute a subscription token; Anthropic is asked about this before the first `0.1.0-rc`.

## Rejected

- **Keeping the token and copying it.** Rejected: it is what the terms forbid.
- **Switching a running workspace by changing a link inside it.** Rejected: it needs the workspace to see more than one account's folder.
