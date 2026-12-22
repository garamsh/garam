# ADR 0391: The desktop's Chat is marked unread with a dot, from read state the core keeps, and a chat starts in a dialog

> Status: accepted; amends ADR-0264, ADR-0292, ADR-0362 and ADR-0365
> Date: 2026-12-23

## Context

The owner chose the mockup of plan C for Chat, and the desktop and the
console are to read alike. The desktop's Chat list drew
two lines a chat, the second the last message and its time, with a green
dot on a bot at work, and nothing told an unread chat apart: the core
kept what was read of mail alone.

## Decision

1. **A chat's row is one line: the face, the name and, where something
   in it is unread, a 7 pixel dot.** The open chat has none. The Chat
   row of the menu carries the same dot while its list is folded in or
   away. A dot says its count to a screen reader.
2. **The core keeps which chats to the owner were read.** A chat a bot
   sent is unread until the page shows that chat, which marks all of it
   read (`MessageService.MarkChatRead`), and `Conversations` answers
   each chat's unread count. What was kept before this counts as read
   (desktop migration 0061). A chat with a bot on a cluster is the
   platform's and is not counted.
3. **A chat is started from a dialog:** the bots found by name or place,
   one chosen, then Start chat.
4. **A chat's header is one 64 pixel row,** its second line how the bot
   stands and where it runs, a cluster bot's as its availability says. A
   bot's message carries its face, name and time, the owner's its time
   under the bubble, and each day opens with its date. The composer
   names no engine.

## Consequences

- The list no longer previews a message or says who is at work; the
  chat's header and the Bots list do.
- What was read is this PC's, as the chats of its bots are.
- A cluster bot's chat shows no dot until the core reads the platform's
  unread count, which it does not.

## Signs the decision was wrong

- The owner opens chats one by one to find what was said, since the row
  previews nothing.
- A dot stays on a chat that was read, or a reply arrives with none.
