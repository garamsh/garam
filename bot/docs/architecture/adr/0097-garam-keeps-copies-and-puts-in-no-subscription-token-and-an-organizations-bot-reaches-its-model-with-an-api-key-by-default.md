# ADR 0097: garam keeps, copies and puts in no subscription token, and an organization's Bot reaches its model with an API key by default

> Status: accepted; replaces ADR 0062, 0069, 0073 and 0076, and the parts of ADR 0058, 0079 and 0081 in which the daemon holds, renews or puts in a subscription token; ADR 0099 decides how a desktop engine uses the PC's login
> Date: 2026-12-16

Decided for garam#2994 on 2026-12-16; the organization default was added the same day.

## Context

- ADR 0062 signed the place's Claude login in with `claude setup-token` on the host, in a sandbox of its own, and the daemon kept the token it printed. ADR 0058 kept that token in a store of the place and verified it, ADR 0069 had the daemon renew an engine's login, and ADR 0073 and 0076 gave each workspace a token folder the daemon wrote.
- An engine's subscription is the person's, on terms that allow the person's own use of the engine's own program. A second holder of the login, which copies, keeps, renews or substitutes it, is what those terms object to, and every copy goes stale when the engine renews the original.
- ADR 0099 already runs a desktop Bot's engine unmodified on the PC's own login, and an organization's Bot runs in a microVM of the organization's cluster, where the cluster refuses a host path and so cannot see any PC's login (mvmd ADR 0118).

## Decision

1. **garam keeps, copies, renews and puts in no subscription token**, on any place. The daemon, the desktop app, the gateway and the server never hold one; no `setup-token` is run, no token file is written, no token is set in an environment.
2. **On a PC the engine uses the person's own login folder** (ADR 0099). The default Claude account is the PC's own folder; a further account is a Claude Code folder of its own that the person signs in to with Claude Code's own command, and the daemon reads no file in it (ADR 0077, which stands with its order and its on and off).
3. **On an organization's cluster the person who wants a subscription signs in inside the workspace**, from the workspace's terminal, with the engine's own command (`claude login`). The login lives on that workspace's volume alone and nothing of garam reads it.
4. **An organization's Bot reaches its model with an API key by default.** The key and the model path are registered in the organization's cluster; the Bot names the path, and the egress gateway puts the key in (garam#2715, garam#2993, mvmd#1147). garam knows the name and the state, never the value. A new organization Bot is made with `auth: apiKey`; where the cluster has no path the Bot can use, the screen that makes it says to register a model path and its key in the cluster first, and no Bot is made with an empty one. The rule of 2026-12-08 that a new Bot keeps a paid API key off does not hold for an organization's Bot.
5. **The API key path of ADR 0081 stays.** A key is a secret the person or the organization granted, and the gateway puts it in; decision 1 is about subscriptions alone.

## Consequences

- The daemon has no command, store or call that takes a subscription token. A test runs every account step of a Bot's life with named pipes where the engines keep their credential files and fails if any is opened (`TestDaemon_OpensNoEnginesCredentialFile_ADR0097`).
- The desktop no longer hands the daemon a Codex or opencode login through `pkexec garam-bot engine-login import` (garam ADR-0306); its new Bot card says the Bot uses the PC's own login and names the engine's command for a PC not signed in yet.
- interface 12 still serves the place's Claude sign-in sessions (LOGIN-1 to LOGIN-12), which run Claude Code's own `claude auth login` in an account's folder and read nothing it writes, and the sign-in of a container or mvmd Bot's workspace (ADR 0079). Whether they stay, and where a further account is signed in, is open on garam#2994.
- An organization's Bot that the person signs in inside its workspace declares `auth: subscription` and is given the engine's sign-in and model hosts.

## Rejected

- **A token from `claude setup-token` in the PC's keychain, put in as `CLAUDE_CODE_OAUTH_TOKEN` at a workspace's start.** It is the second holder of decision 1, and connectors that need the interactive login do not work with it.
- **The PC's login folder mounted read-only into a microVM.** The refresh token changes at each use, so the host and the machine would sign each other out.
