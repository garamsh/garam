# ADR 0365: A bot is talked to in Chat alone, and Bots lists every bot of a space in one table whose row opens the profile the Chat header opens

> Status: accepted; the profile's Permissions section replaced by
> [ADR-0393](./0393-what-a-bot-may-do-to-other-bots-is-switches-on-its-profile-off-at-first-done-without-asking-where-on-and-never-past-what-the-bot-and-its-owner-hold.md);
> superseded in part by
> [ADR-0398](./0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
> (Bots as an organization's menu, not built); superseded in part by
> [ADR-0435](./0435-my-bots-opens-a-bot-on-its-own-page-and-the-chat-keeps-the-panel.md)
> (the screen a row of the person's own Bots opens); superseded in
> part by
> [ADR-0508](./0508-an-organizations-bots-table-holds-the-bots-of-this-pc-that-are-the-organizations-alone.md)
> (which bots of this PC an organization's table holds)
> Date: 2026-12-21

Drafted for the desktop's side of plan C of the Chat and Bots review.
The number is the PM's reservation. The web console's side follows
once this lands.

## Context

- **Two places to talk.** A bot of this PC was talked to in Chat and
  again on its own screen in Bots, which held its chat in the centre
  beside a Work and a Settings tab
  ([ADR-0265](./0265-a-bot-has-one-chat-and-its-screen-shows-the-chat-beside-its-work-and-settings.md)
  decisions 3 and 6). A bot the organization placed on a cluster
  opened, from Bots, on its chat too. The same chat had two
  homes, and Bots was a second chat screen rather than the place to
  look after many bots.
- **Two lists of an organization's bots.** An organization's Bots
  listed its registrations on this PC and, under On clusters, the
  bots on its clusters, apart; a registration's detail embedded the
  bot's screen
  ([ADR-0273](./0273-the-desktops-admin-reads-and-decides-an-organizations-bot-requests-access-log-and-invitations-and-its-bots-detail-embeds-the-registered-bots-screen.md)).
- **What was chosen.** Of three mockups, the owner's delegate (Cupa)
  took plan C, with the owner's point that talking and managing are
  two jobs: Chat talks, Bots manages many bots at once, and a bot's
  details are one profile both open.
- **What the APIs give.** The desktop core starts, pauses and reads a
  bot of this PC, and reads only the list and the availability of a
  cluster bot (`MessageService.ChatBots`, `ChatBotAvailability`).

## Decision

1. **A bot is talked to in Chat alone.** Bots holds no chat. A bot's
   name in the Chat header is a button that opens its profile beside
   the conversation and closes it; the header's "What it is doing"
   button is removed, its Work being in the profile. This supersedes
   decisions 3 and 6 of ADR-0265, and of its decision 4 that a quoted
   item takes the box's focus; a cluster bot's row in Bots opens
   its profile, not its chat.
2. **Bots lists every bot of the space in one table,** with a checkbox,
   the name, the state in `BOT_STATUS`'s words and colours, and where
   it runs as a small tag: This PC or Org cluster. A bot of this PC and
   a bot on a cluster are not listed apart. In an organization the
   table holds this PC's bots, the registrations whose bot is not on
   this PC, and the bots on its clusters; the menu's fold lists the
   same rows. The row whose profile is open is marked by one shade in
   the table and in the fold. The table's name is a row's one stop in
   the tab order, the fold's row being for the pointer. A bot picked
   and then gone from the list is picked no more, and another
   organization opens with nothing picked or open.
3. **The chosen bots start or pause together** from a toolbar over the
   table, which says how many are chosen; a pause waits for the task in
   hand, and a bot that could not be changed is named with the reason.
   Only a bot of this PC can be chosen, since nothing starts or pauses
   a cluster bot (#3226).
4. **A row opens the bot's profile beside the table,** the same panel
   the Chat header opens: the bot's look, name, state and where it
   runs; Chat, which opens its chat in Chat; Pause or Resume; its
   registration with the organization, in an organization's Bots; its
   Work; and its settings (instructions, memory, model, workspace,
   connectors, who may reach it, restart and delete) as sections that
   unfold. Work and the settings are no longer tabs. The panel takes
   focus as it opens; Escape outside a field closes it, and focus
   returns to what opened it. A cluster bot's
   profile shows its name, place and state alone until the core reads
   more of it (#3227). This supersedes decision 7 of ADR-0273: an
   active registration shows in the bot's profile, not the bot's
   screen in the registration's detail.
5. **A bot of this PC is registered with the organization from its
   profile** in that organization's Bots: Register with the
   organization opens the offer for that bot, and an offer or a
   registration shows there in its place. A bot made by a registration
   offers none.
6. **The menu stays at four, and the shell is unchanged.** Bots' New
   bot and Offer a bot stay the action on its menu row (ADR-0362
   decision 3); empty panes stay one line (ADR-0364 decision 1).
   Neither ADR-0362 nor ADR-0364 is changed.
7. **People lists the people and the bots of the organization
   together,** the bots on its clusters with this PC's registered
   bots, each marked Bot; a cluster bot's detail says where it runs
   and offers Chat.

## Consequences

- A person reaches a bot's chat by one path, Chat, and a bot's details
  by one panel, from either screen; a quote from Work goes into the
  chat's box and no longer takes focus.
- `BotScreen.tsx` and `BotChat.tsx` are removed; `BotProfile.tsx`,
  `BotTable.tsx` and `BotRegistration.tsx` take their parts.
- A cluster bot in Bots can be opened and chatted with but neither
  chosen nor paused, and its profile is thin, until #3226 and #3227.
- People's detail of a bot stays its own short card rather than the
  profile: People is the organization's members, and a bot's profile
  is one click away in Bots.

## Signs the decision was wrong

- People look for a bot's chat in Bots, or open the profile from Bots
  only to press Chat: Bots would then need the conversation back.
- The bulk toolbar goes unused while the profile's Pause is used one
  bot at a time: the checkboxes would then be weight for nothing.
- People cannot tell where a bot runs from the tag and ask why a bot
  cannot be chosen: the place would then need to be its own column or
  its own list again.
