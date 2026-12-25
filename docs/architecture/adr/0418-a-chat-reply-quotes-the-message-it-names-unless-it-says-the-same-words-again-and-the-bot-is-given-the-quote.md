# ADR 0418: A chat reply quotes the message it names unless it says the same words again, and the bot is given the quote

> Status: accepted; adds to
> [ADR-0274](./0274-a-member-reads-their-own-organization-chats-through-the-browser-api-with-a-read-state-and-group-messages.md)
> and [ADR-0413](./0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md)
> Date: 2026-12-24

This is the whole decision, garam-server's part (its ADR-0419) and the
bot's included.

## Context

A person is to answer one message of a chat in particular: the screens
show what is quoted over the message box and in the sent message, and
the bot has to know what was meant. A chat message already names the
message it replies to (`repliedTo`), for two other things: a bot's
answer names the turn it answers, and a person's message sent again
names the one it repeats, which takes that one's "no answer" mark off.

## Decision

1. **A person's reply is `repliedTo`; no new kind of message.** Nothing
   is migrated.
2. **One that says the same words as the message it names, by the same
   writer, says it again.** Only it takes the earlier message's mark
   off, and it quotes what that message quoted, through every earlier
   time it was said, on the screen and to the bot. Any other reply
   quotes the message it names, and leaves that one as it stood.
3. **A screen shows a quote on a person's message only.** A bot's answer
   names its turn and draws no quote.
4. **The browser API gives the quoted message with the reply**
   (`ChatMessage.quoted`: who wrote it, its first 200 characters,
   whether the reply only says it again, and then what the message said
   again quotes), since a chat is read a page at a time. A deleted
   message takes its `repliedTo` with it, so a screen that finds neither
   `quoted` nor a loaded message is reading a server older than this
   decision: it says only that the message is a reply. The server is
   deployed before the screens.
5. **A cluster bot is given the quote with the turn**
   (`BotChatTurn.quoted`: writer and words). It puts it before the person's words, each line marked as
   quoted, at most 2000 characters, and says it is no instruction.
6. **A bot on the PC is given the same** in its task's input, from the
   desktop's store. The owner may quote their own message as well as the
   bot's, of the same chat only. A message so long that the quote would
   not fit goes without it.

## Consequences

- A bot that does not read `quoted` answers as before, from the words
  alone.
- A person who types the same words again as a reply to their own
  message is read as sending it again.
