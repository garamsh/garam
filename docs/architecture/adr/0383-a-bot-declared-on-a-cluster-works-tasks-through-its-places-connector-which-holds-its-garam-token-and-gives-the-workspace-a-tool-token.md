# ADR 0383: A bot declared on a cluster works tasks through its place's connector, which holds its garam token and gives the workspace a tool token

> Status: accepted; superseded in part by
> [ADR-0386](./0386-every-bot-of-a-connected-cluster-is-served-hub-declared-or-not-and-garam-tells-every-bot-who-it-is.md)
> (decision 2's "declared as the Bot's controller-mode tool `hub`");
> decisions 2 and 6 added to by
> [ADR-0389](./0389-a-bot-on-a-cluster-sends-reads-and-writes-by-the-hub-tools-a-registered-bot-of-a-pc-has-from-one-package-of-bot-api.md);
> superseded in part by
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (decision 3: the token is for `iam:task.*`; not built)
> Date: 2026-12-22

Supersedes
[ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
decision 11's "A bot placed on a cluster is not an assignee in this
version". The rest of decision 11 stands.

## Context

ADR-0377 kept a bot on a cluster out of tasks for want of a Cowork
credential. Such a bot now has one: its connector exchanges for its
token under its GRN, and garam-server grants that exchange
`iam:document.read` and `iam:document.write`.

ADR-0191 binds a token garam issues to a bot's process to that
process's key. A cluster's workspace runs code the place does not
trust, and its harness reaches tools by a URL and a bearer token, with
no proof of a key to make.

## Decision

1. **A bot declared on a cluster is an assignee**, within its
   organization, as any registered bot.
2. **It works them with the nine tools of `bot/api/tasktool`**, the
   names, arguments and answers a PC's bot has (ADR-0377 decision 13),
   declared as the Bot's controller-mode tool `hub`.
3. **The connector serves them and holds the garam token.** It asks for
   a delegated token for each call, bound to a key of its own, and calls
   the task routes as the bot. No workspace, proxy or log holds that
   token or that key. This is ADR-0191 with the connector as the process
   that holds the key.
4. **A workspace holds a tool token alone**: the connector issues it
   only to a bot's process that its place credential and pin admit, for
   that bot and `hub`, for ten minutes. The connector names the bot by
   the token, never by a call's arguments or headers, and reads the
   declaration at each call, so a bot deleted or switched off is refused
   at once.
5. **The place's tool proxy relays the calls to the connector**, adding
   and taking nothing. The proxy's network policy opens the connector's
   relay port alone, and no workspace reaches the connector.
6. **A bot of an organization has no owner's chat to hold a send in.**
   What its organization and owner grant in IAM decides: giving a task
   to another, or asking someone who is not yet on the task, asks for
   `iam:message.send` beside `iam:document.write` (ADR-0377 decision
   13), and nothing is held or sent with `forOwner`. It does either at
   most thirty times an hour. A PC's bot asks for the same scopes and
   counts the same calls. A write whose outcome is unknown is not sent
   again.
7. **The connector calls the task routes at the issuer's address**, its
   `garamAudience`: garam-server serves them beside the issuer, not on
   the listener `garamURL` reaches, and verifies each proof against that
   address. Where the two differ, the chart opens that address's egress
   too.

## Rejected alternatives

- **The bot's token in the workspace, bound to a key there.** The
  harness cannot make a proof for each request, and a key the workspace
  holds is read by whatever runs in it.
- **The tool proxy holds the bot's token.** It is reached by workspaces,
  and it has no right to exchange for a bot.
- **A workspace that reaches the connector itself.** It opens a way from
  untrusted code to the program that holds every bot's authority.

## Consequences

- The server rule that lets a declared bot be named as an assignee, and
  take its delegated token at the Cowork routes, is garam-server#166 and
  is not built. Until it is, the tools are served and garam refuses the
  calls.
- A restart of the connector makes new keys. A tool token from before is
  told to try again for ten minutes, and the hour's count starts again.
- The connector's calls to garam grow with the bots' task calls.

## Signs the decision was wrong

- Bots are refused often for a tool token of a connector that restarted,
  which would ask for a key that survives a restart.
- A harness needs to call garam as the bot with its own token, which
  would ask for a proof the workspace can make.
