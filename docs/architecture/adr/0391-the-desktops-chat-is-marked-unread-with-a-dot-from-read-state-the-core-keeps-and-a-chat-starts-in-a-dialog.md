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
   sent is unread until the page shows that chat in a window in use,
   one shown and focused, which marks all of it read
   (`MessageService.MarkChatRead`), and `Conversations` answers
   each chat's unread count. What was kept before this counts as read
   (desktop migration 0062). A chat with a bot on a cluster is the
   platform's and is not counted.
3. **A chat is started from a dialog:** the bots found by name or place,
   one chosen, then Start chat.
4. **A chat's header is one 64 pixel row,** its second line how the bot
   stands and where it runs, a cluster bot's as its availability says. A
   bot's message carries its face, name and time, the owner's its time
   under the bubble, and each day opens with its date. The composer
   names no engine.
5. **What a bot did for a message is drawn with the message, and no
   list of activity stands under the chat.** While the message is in
   hand, one line under it says whether the bot works, is behind an
   earlier message or has not started, how long, and the last thing it
   did. It says the bot works only while the bot has a task in hand by
   its own report: a task stays given while its bot is stopped or cannot
   be reached. Where the bot's report is not read, a started task draws
   no line. Once it is answered, a folded line above the answer says how
   long it took and, opened, lists the steps; with no answer the line
   stays under the message. The time is from the worker's start to the
   answer.
6. **The starred come first.** Chat lists the starred chats above the
   others, each once, and the Bots list and table group the starred bots
   above the rest. A bot is starred from its profile.

## Consequences

- The list no longer previews a message or says who is at work; the
  chat's header and the Bots list do.
- What was read is this PC's, as the chats of its bots are.
- A cluster bot's chat shows no dot until the core reads the platform's
  unread count, which it does not.

- The lines say only what the hub keeps: the tools of the hub and of
  connectors and what other bots answered, not the harness's own tools,
  and no more events than the hub holds. A cluster bot's chat has none.

## Signs the decision was wrong

- The owner opens chats one by one to find what was said, since the row
  previews nothing.
- A dot stays on a chat that was read, or a reply arrives with none.
