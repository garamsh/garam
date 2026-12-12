# ADR 0084: A registered bot's chat, mail and wake stay on its organization's channel, and the PC asks no organization for them

> Status: accepted; completes ADR 0080 for chat, mail and wake
> Date: 2026-12-13

Decided for garamsh/garam#2764. Only the bot registered with an
organization is bound (ADR 0082), and the rule is the local rule table
of ADR-0258 decision 5 carried to the sends.

## Context

- ADR 0080 left a bot's chat, mail and wake alone: the platform's three
  actions cover tools, sites and secrets, and `iam:message.send` decides
  a send between two bots of an organization on the platform.
- The owner's decision (garamsh/garam#2481, comments 7654545498 and
  7654670161) is that organization data is always checked by the
  organization's server, that what is local to this PC is a plain rule
  table, and that a registered bot is a principal of its own which
  reaches only its own.
- Mail between an organization's members and a registered bot already
  crosses garam: the member's send is decided by the organization's
  server when it is made (ADR-0255), and the carrier moves it into the
  bot's inbox as the participant `org:<org>`.

## Decision

1. **The PC asks no organization about a chat, mail or wake.** There is
   no second bot of the organization on this PC for `iam:message.send`
   to decide between: by decision 2 a registered bot reaches nothing but
   its organization's channel, so what the organization could decide
   about a send between its bots is made where their mail crosses, at
   its server. No platform action is added, and the three of platform
   ADR-0248 stand.
2. **A registered bot sends only to its organization's channel.**
   `permission.Check` refuses, for chat, mail and wake alike, a send
   from a bot whose registration is active to any participant but the
   one standing for its organization's members. The owner, a personal
   bot, another registered bot and another organization's channel are
   refused, and so is a grant the owner has given, since the refusal is
   a deny and not one the owner can lift. This is the table's one
   direction: nothing registered writes into the owner's side.
3. **A registered bot is sent to only by the owner and its channel.** A
   send to an active registered bot is refused unless it is the owner's
   (the owner's rule lets the owner send to any bot) or its
   organization's channel's. A personal bot is refused: opening a
   registered bot is the owner's and a personal bot's act in the table
   (ADR-0258), and a send is the PC's switch for bots chatting each
   other, which here has nothing to allow. The table is the ceiling and
   the PC's other rules still apply under it.
4. **A bot whose registration ended sends and is sent nothing.** Its
   standing is not one of the owner's personal bots, so every send
   from or to it is refused. A registration still waiting has no bot.
5. **A standing the PC cannot read refuses.** The check fails with the
   error rather than treating the bot as a personal bot.
6. **No organization decision is cached or shown for a send.** The
   Permissions tab lists no organization decision for chat, mail or
   wake, because none exists; the grants it lists still show what the
   owner has allowed to a personal bot.

## Consequences

- A registered bot cannot be woken or mailed by the owner's personal
  bots, nor mail the owner. The owner reaches it directly, and the
  organization reaches it through its mail route.
- Two registered bots of one organization on one PC do not talk to
  each other through the PC.
- Nothing new is fetched, so there is no offline rule to add.

## Signs the decision was wrong

- Organizations ask for two of their bots on one PC to work together,
  which would need `iam:message.send` asked of the platform as ADR 0080
  anticipated and a row in the table.
- Owners need a personal bot to hand a registered bot work, which would
  be an owner's grant on a row of the table.

## Rejected

- **Asking the platform for `iam:message.send` for every send of a
  registered bot.** The only recipient it may reach is its
  organization's channel, a participant that is no bot, so the question
  has no second bot to put and a person's chat has no bot principal.
- **Letting a personal bot send to a registered bot under the owner's
  switch.** It makes the owner's switch the only thing between an
  organization's bot and another organization's data in the owner's
  bots.
