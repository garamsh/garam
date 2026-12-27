# ADR 0453: A letter between the owner's bots on one PC goes with no allow

> Status: accepted; supersedes the hold of
> [ADR-0321](./0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)
> (decision 4) for letters, builds part of
> [ADR-0393](./0393-what-a-bot-may-do-to-other-bots-is-switches-on-its-profile-off-at-first-done-without-asking-where-on-and-never-past-what-the-bot-and-its-owner-hold.md)
> (decision 17), and amends
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> (decision 6, its sentence on the hold)
> Date: 2026-12-27

## Context

- A message from one bot to another waits for the owner until they allow
  that direction (ADR-0321 decision 4). The owner's bots are one
  person's, and the owner wants their letters on from the start.
- ADR-0393 decision 17 decided to remove the hold for every act of a
  message, with its grant rows and the Permissions section. Its switches
  are not built.
- A bot reads what others wrote, and quoting it as material lowers the
  chance that it obeys and is no boundary (ADR-0393). The hold is one of
  the things between a deceived bot and another bot.

## Decision

1. **A message a bot sends another bot of the owner's on this PC goes
   with no allow.** Neither is registered with an organization. It is
   counted to the sender's hourly limit of mail and wakes nothing.
2. **It still waits for the owner where** any of these holds:
   - its work began outside: the chain it is in holds a webhook's
     request. The marks of ADR-0450 add to this when they are built.
   - the recipient does not run isolated: the PC is in developer mode,
     or the daemon does not say. ADR-0451, when built, says who may ask
     such a bot.
   - the owner once refused a message in that direction.

   A standing allow the owner gave that direction still lets a message
   go whatever of these holds, as before: it is the owner's answer.
3. **What already waits stays waiting.** Nothing held is sent by this
   change; the owner answers it.
4. **A task given and a comment's mention keep the hold.** They give
   work and not only words, and the standing allow of `mail.send` still
   decides them. No grant row is deleted and the Permissions section
   stays, until ADR-0393's switches are built.
5. **No switch stops one bot's letters to another.** Taking a standing
   allow back does not bring the hold back for letters; refusing a held
   one keeps that direction held.

## Consequences

- A deceived bot can put words in another bot's Inbox without the owner
  seeing them first. They are read as material, wake nothing, and are
  bounded by the hourly limit.
- Two bots cannot keep each other going by letters: a letter wakes
  nothing. ADR-0450's waking brings its own limits.
- Only a webhook's request is known to have begun outside. What a bot
  read by its own web access or a connector leaves no mark.

## Signs the decision was wrong

- A bot acts on another's letter in a way the owner did not want, where
  the hold would have shown it first.
- Owners ask for a way to stop one bot's letters to another.
