# ADR 0422: The panel beside a chat says what the bot made in it, opens its pages and settings in the same place and keeps the width it was dragged to

> Status: accepted; adds to
> [ADR-0365](./0365-a-bot-is-talked-to-in-chat-alone-and-bots-lists-every-bot-of-a-space-in-one-table-whose-row-opens-the-profile-the-chat-header-opens.md)
> Date: 2026-12-25

## Context

The panel beside a chat held the bot's profile alone, at a fixed width.
What a bot made in a chat, a page it links or a file it attaches, was
found only by reading back through the chat.

## Decision

1. **A chat with a bot has a panel button in its head**, on a phone as
   well. The panel says what the bot made in the chat and leads to the
   bot's settings, which are the profile of ADR-0365. The bot's name in
   the head still opens the settings.
2. **What was made is read from the chat's messages**: the pages the
   bot's words link and the files it attached, among the messages the
   screen holds. Nothing new is recorded and no contract changes.
3. **What is chosen in the panel opens in its place**, with a way back,
   and the width stays. A page is read there and goes on to Cowork, or
   to My documents. A file is named only.
4. **The width is the person's**: 400 until the edge is dragged or moved
   with the arrow keys, between 320 and 800, kept in the browser's or
   the app's own storage. A phone's panel is the whole screen.
5. **A phone stars a chat from its row's menu**, its head having the
   panel button in the star's place.
6. **The frame is `lib/design`'s** (`chat/panel.tsx`), and the profile
   panel stands in the same frame.

## Consequences

- A page linked only in a message not loaded is not listed.
- The record of the bot's work, which the same panel is to hold, is not
  part of this decision.
