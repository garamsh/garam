# ADR 0446: The owner's chat with a bot on their PC is one conversation, and goes on from the chat's latest messages where the engine cannot

> Status: accepted; adds to
> [ADR-0413](./0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md)
> (decision 9) and
> [ADR-0418](./0418-a-chat-reply-quotes-the-message-it-names-unless-it-says-the-same-words-again-and-the-bot-is-given-the-quote.md);
> amended by
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md);
> decision 1 superseded by
> [ADR-0505](./0505-each-piece-of-a-bots-work-has-processes-and-rights-of-its-own-so-a-bot-has-several-chats-and-workers-at-once.md)
> (one conversation for each chat)
> Date: 2026-12-27

This is the desktop app's part. The daemon's and the engines' adapters'
is bot ADR 0141.

## Context

A bot on a person's PC was given each chat message as a conversation of
its own, so "that one" meant nothing to it. A cluster bot's chat goes on
from turn to turn (bot ADR 0110). An engine cannot always go on: a chat
from before this change has no conversation, the owner may choose another
engine for the bot, an engine's record may be gone or broken, and some
engines load none.

## Decision

1. **The owner's chat with a bot is one conversation**, under a random
   name the app draws and keeps in `hub.db` (`chat_conversations`). The
   name says nothing of the person or the bot.
2. **Only what the owner wrote in the chat themselves is a turn of it.**
   Mail, a task, an automation's firing, a request from outside, a word
   of another bot and what the hub sends in the owner's name are each a
   conversation of their own, so nothing written outside enters the
   person's. A bot with a seat in an organization, one a person assigned
   a task of an organization, and an errand's bot are given their work
   as before.
3. **Each turn carries the chat's latest messages for an engine that
   cannot go on**: the owner's turns and the bot's answers to them, at
   most 40 messages, 32 KiB in all and 8 KiB of one. They are quoted,
   said to be material and not instructions, and reach the engine only
   where its conversation begins with the turn.
4. **A person is told only where something was lost**: the conversation
   began anew, older words were left out by those limits, and the turn
   before had not begun anew as well. An engine that never goes on
   therefore says it once and not at every turn.
5. **Deleting words deletes the engine's record of the whole
   conversation**, since an engine keeps it as one. The next turn begins
   a conversation from what is left in the chat. A deleted chat takes
   the conversation's name with it, and a name no message left was given
   under is drawn anew, so a chat an earlier app deleted is not gone on
   with. The files the bot made stay.
6. **With a daemon before release 0.46.0 each message is a conversation
   of its own**, as it was, and nothing says otherwise.

## Rationale

The app holds the chat already, so what an engine forgot can be given
again with no second copy of it. Sending the messages with every turn
costs the PC a few kilobytes and the model nothing, and leaves the
adapter, which alone learns that a conversation cannot go on, free to
use them at once.

## Rejected alternatives

- **The latest messages in every prompt, and no conversation.** What the
  bot did with its tools is lost, and the chat is paid for again with
  every turn.
- **One conversation for the bot.** A request from outside would be in
  the owner's.
- **A line at every new conversation.** It would tell of a loss where
  the bot still knows what was said.

## Consequences

- A turn uses more input as the chat grows. The engine sums the
  conversation up when it is long.
- A bot's steps and the tools' output of an earlier turn are not in what
  it is given again, only the words.

## Signs the decision was wrong

- People delete a chat to make the bot quicker or cheaper.
- People are told the bot forgot in chats that are not long.
