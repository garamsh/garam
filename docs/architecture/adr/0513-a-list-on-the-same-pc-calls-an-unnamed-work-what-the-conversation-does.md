# ADR 0513: A list on the same PC calls an unnamed work what the conversation does

> Status: accepted; supersedes in part
> [ADR-0417](./0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
> (decision 1: "A list shows \"Working\"", for the lists of the PC that
> holds the conversation)
> Date: 2027-01-02

## Context

ADR-0417 decision 1 has a work its bot did not name called by the first
line of the person's message in the conversation, and "Working" in a
list. A bot often names no work, a worker's start and news among them, so
the rows under a bot in a list of the app read alike, each only how it
ended and when, while the panel beside them tells them apart.

## Decision

1. **A list of the app on the PC that holds the conversation**, the chat
   list and the Bots table, calls a work what the conversation's own
   screen calls it: the bot's name for it; else what the app says in
   place of a wake's line; else the first line of the owner's message.
2. **That name stays on the PC.** Neither the message's line nor a wake's
   line is sent to garam or to another device as a work's name.
3. **Where that line is not known**, as for a work another device tells
   of, the list says what ADR-0417 has it say.

## Rationale

The list and the panel are read by the same person on the same PC, which
holds the message already. The chat list names a chat by its first
message there too. What ADR-0417 keeps back is what leaves the PC.

## Consequences

The reads of works for a list carry the start of the owner's message and
the counts of a wake. They are no open of a conversation, as the names of
chats are none.
