# ADR 0138: A bot is given no engine folder of the person's, and opencode runs on a model key alone

> Status: accepted
> Date: 2026-12-27

It changes [ADR 0109](./0109-an-engine-account-has-one-login-folder-on-the-pc-and-each-bot-an-engine-folder-of-its-own.md) decisions 9, 13 and 21, and [ADR 0099](./0099-a-desktop-bots-engine-runs-unmodified-on-the-pcs-own-login-with-the-whole-process-in-an-os-sandbox.md) in opencode's profile.

## Context

- An engine's folder is the person's: their conversations, their settings and their login are in it. ADR 0109 gives a bot of Claude Code or Codex the login alone, in a folder that holds nothing else.
- opencode 2.6.6 keeps its login in the database of its conversations. Its login cannot be given to a bot without the rest, and garam reads and copies no login (ADR 0097), so it cannot take the login out either.
- opencode takes a model key of a provider, and has models that need no key: its makers' own free ones, and those that run on the computer.

## Decision

1. **A sandboxed bot is given no engine folder of the person's, for reading or for writing,** whichever engine it runs on. A login is given only where the engine can keep it in a folder with nothing else in it (ADR 0109 decision 1). An engine that cannot runs on a model key alone (`hostworkspace.Profile.KeyOnly`), and a provider that is given a folder of the person's for such an engine does not start.
2. **An opencode bot runs on a model key of its model's provider, or on a model that needs none.** Its model says which, as `provider/model`. The providers known to have models that need no key are `opencode`, `ollama` and `lmstudio`. A bot on any other model with no key waits, and so does one that names no model or declares that it runs on a login: which model it would run on is opencode's to choose.
3. **A bot that waits so is kept as it is.** Its workspace is not started, its messages stay, and each says why (interface 12 MSG-12 `noModelKey`). It goes on once it has a model and that model's key. A workspace that was given a login its engine no longer takes is ended when the daemon takes it over, since its mounts are those of its start.
4. **garam leaves the person's opencode folder alone.** It reads, changes, moves and removes nothing there. What a bot's conversations left there stays there, and the bot begins its engine's conversation anew in its own folder; the chat's own record is the hub's, and stays whole.

## Consequences

- An opencode subscription is of no use to a bot.
- The desktop offers the models of `opencode/` that opencode itself lists when it is given no key. It offers none that runs on the computer, since a Bot in a sandbox reaches no port of the PC.
- A model of `opencode/` that is not free is not told apart from one that is. A bot on it starts, and fails with what opencode says of it.
- Developer mode has no sandbox, and shows a bot the files of the person's account (ADR 0109 decision 20 keeps a bot out of it where its declaration says so).
- Keys are given for Anthropic's and OpenAI's models alone, so a bot on another provider's model waits.

## Rejected

- **opencode's database alone, without the folder around it.** It is the part that is the person's.
- **A copy of the database for each bot.** It holds the person's conversations, and a login that two hold signs one of them out (ADR 0109, Context).
- **A sign-in to opencode for each bot, in a sandbox and a folder of its own.** It would keep a subscription of use and give a bot nothing of the person's. It is work for after the release.

## Signs the decision was wrong

- opencode keeps its login in a file apart from its conversations, so that a login folder could hold it.
- People who choose opencode have a subscription and no key, and their bots stay waiting.
