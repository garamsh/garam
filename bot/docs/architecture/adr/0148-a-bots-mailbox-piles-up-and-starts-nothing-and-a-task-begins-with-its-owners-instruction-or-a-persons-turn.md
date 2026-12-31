# ADR 0148: A bot's mailbox piles up and starts nothing, and a task begins with its owner's instruction or a person's turn

> Status: accepted
> Date: 2026-12-31

Under garam ADR-0481 decision 3: the Inbox is the one source of what starts a bot, and one rule reads it. It takes the place of ADR 0102.

## Context

- What starts a bot by itself has limits, a stop, and a mark for what began outside (garam ADR-0450, ADR-0481). garam holds them, since it alone sees who sent what and how often. A process that takes work from a source of its own can hold none of them.
- A bot has tools to list its mail and to read it. What a message says reaches the bot there, as material, once it works.
- A chat turn is the instruction of a person garam allowed (ADR 0105), and the inbox is written by the bot's owner alone.

## Decision

1. **The bot's process asks garam for its chat turns and for nothing else.** It polls no mailbox. A message waits there until the bot reads it by a tool or garam deletes it.
2. **A task's input is one of two: the owner's `Instruction`, from the inbox, or a person's `Chat` turn.** `Message.Content` is sealed to the package and has no third kind, so no source can start a task with what another bot wrote.
3. **What starts a bot by a message is garam's to decide**, by its rule over the Inbox, and reaches the process as garam hands work out.
4. **An inbox file's content is the task's input as written.** Only the owner writes the inbox: the desktop daemon, from the owner's chat or an automation the owner wrote (interface 12), and `garam-bot send`, run by whoever holds the Pod.

## Rejected alternatives

- **Take the message and start a restricted task here.** The process cannot count what every other place started, and a stop pressed at garam would not reach it.
- **Poll the mailbox and hold the messages in the process.** A hand-out spends one of a message's attempts, and a process that ends would lose what it held.
- **Keep the poll behind a setting.** It would be a second way to start a bot, with none of the limits.

## Consequences

- **A message is delivered at least once.** garam deletes a message's text as it is taken, and an answer can be lost between the connector and the bot. So the connector answers with the text first and takes the message at the bot's next tool call, which shows that the bot goes on: any call but `list_inbox`, and but one that reads the same message again. A call that answers the message is not held up by it. Without a next call the message stays listed and is read again. A bot may so read one twice, and never misses one.
- A bot reads its messages by garam's tools, which reach a workspace through the place's tool proxy. On a cluster without it, `toolProxy.enabled=false`, a bot reads none, and garam deletes them after 30 days.
- A controller binding must serve the chat (`POST /bots/{source}/chat`). A bot of one that serves a mailbox alone is given nothing, and its status says `messageSourceUnavailable`.
- At the upgrade, a message a bot was at work on may be read and done a second time. After a rollback to a release that polls the mailbox, the messages that wait there start tasks (`bot/operator/README.md` §Upgrading).
- A message to a bot on a cluster is read when the bot next works and looks. Until garam's rule is built, a bot that is to act at once is asked in its chat or given a task and told of it there.
- The process verifies no message signature: it is handed no message. garam goes on signing what its mailbox hands out.
- An A2A message garam takes for a bot waits in its mailbox like any other, and is answered once the bot works on it.

## Signs the decision was wrong

- Mail to bots goes unread for days while the bots work.
- A place with no garam needs its bots started by each other's messages.
