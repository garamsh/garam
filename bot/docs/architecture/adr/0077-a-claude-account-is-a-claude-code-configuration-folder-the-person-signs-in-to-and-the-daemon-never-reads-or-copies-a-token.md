# ADR 0077: A Claude account is a Claude Code configuration folder the person signs in to, and the daemon never reads or copies a token

> Status: accepted; supersedes ADR 0073 and ADR 0076 in part
> Date: 2026-12-12

Decided for #2734, part of #2343; the decision is the latest one on #2715 (sauce, 2026-12-12).

## Context

- Anthropic's terms forbid another product from keeping or brokering a user's claude.ai credentials (https://code.claude.com/docs/en/legal-and-compliance). ADR 0073 and ADR 0076 had the daemon run `claude setup-token`, keep each long-lived token in its own folder, copy one into every workspace and rename a new one over it at a switch. That is keeping and passing a subscription token.
- Several accounts that a person switches between at a usage limit stay a wanted feature (ADR 0070). Claude Code takes its whole login from one configuration folder, `CLAUDE_CONFIG_DIR`, which is how Orca keeps a profile per account.

## Decision

1. **An account is a folder.** `--claude-accounts-dir` holds one Claude Code configuration folder for each further account, named by a random id (no dot). The default account is the PC's own Claude Code configuration folder, the one `--user-login-dir` names; garam does not sign it in.
2. **The person signs in inside the folder, with Claude Code's own login.** Adding an account makes its folder (mode 0700) and starts `claude auth login` there with `CLAUDE_CONFIG_DIR` set to it; the person completes the browser login. The daemon does not read what the login wrote, so the account's label is the person's, and an account that is not signed in shows when Claude Code refuses it, as expired.
3. **garam only chooses which folder a run uses.** A claude-code workspace is given the chosen account's folder, read-write, at `/claude-config` (`ConfigPath`) with `CLAUDE_CONFIG_DIR` pointing at it and no other folder of the place. No daemon or adapter path opens, reads, stages, copies or renames a credential file; the folder's contents are Claude Code's.
4. **Order, on/off and switching stay, per folder.** The order, the Bot's list, rest at a usage limit and expiry on a refusal are the store's, as ADR 0070 decides, over folders. A switch changes the folder the Bot's next workspace is started with (the `bot.garam.sh/engine-account` label); a workspace that is running keeps the folder it started with, because an environment variable and a bind are fixed at start.
5. **Containers and mvmd bots get no token from the daemon.** The container provider has no token folder, no `ClaudeAccounts` and no `SwitchAccount` for Claude; a container workspace runs without a Claude login from the daemon and the person signs in inside the bot (#2733).
6. **Where a secret lives is shown by three labels, not "not protected" (amends ADR 0247).** "Kept outside the bot": an mvmd bot's API key (LLM gateway) and HTTP secrets (egress gateway); the bot holds a dummy value. "Inside the isolated bot": an mvmd bot's subscription login and secrets that are not HTTP, such as a database or SSH key; they are not visible outside the microVM. "On this PC as it is": ordinary desktop mode without mvmd, shown with "turn mvmd on to isolate it". Only "kept outside the bot" protects against a bot that is tricked into sending a value out. The screen is #2731.
7. **No change to interface 12 or to the Bot declaration.**

## Consequences

- garam holds no Claude subscription token anywhere: the daemon's `oauth-token` files, the token folders of workspaces and the token scraping of the sign-in are removed.
- A person who had accounts under ADR 0073 signs each in again; their old token folders are not read and can be deleted.
- A Bot's running workspace does not move at a limit; the next one does.
- The mvmd gateway does not take, hold or substitute a subscription token; Anthropic is asked about this before the first `0.1.0-rc`.

## Rejected

- **Keeping the token and copying it.** Rejected: it is what the terms forbid.
- **Switching a running workspace by changing a link inside it.** Rejected: it needs the workspace to see more than one account's folder.
