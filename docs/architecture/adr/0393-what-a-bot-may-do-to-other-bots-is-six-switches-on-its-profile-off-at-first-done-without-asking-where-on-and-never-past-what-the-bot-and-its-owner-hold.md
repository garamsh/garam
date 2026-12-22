# ADR 0393: What a bot may do to other bots is six switches on its profile, off at first, done without asking where on, and never past what the bot and its owner hold

> Status: accepted, not built
> Date: 2026-12-22

The owner's decision of 2026-12-22 (sauce), drafted before the code. It
fills the place ADR-0389 leaves open, a tool that makes a bot, and
changes where
[ADR-0321](./0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)
and
[ADR-0227](./0227-a-desktop-secret-is-a-keyring-value-with-its-sites-and-a-bot-sends-with-it-through-the-hub-or-is-given-it-as-an-unprotected-environment-variable.md)
have a bot's allows shown and set. What garam-server stores, asks and
records for an organization is garam-server ADR-0392.

## Contents
- Context
- Decision
- What a deceived bot can still do
- Rejected alternatives
- Consequences
- Signs the decision was wrong
- Open to the owner

## Context

- **No bot can make or change a bot.** Neither the PC's hub nor a
  cluster's connector serves a tool for it. The owner wants a person who
  asks for it to have full automation, and turned down a card that asks
  at each act: what a bot may do is set once, by a switch.
- **A PC and an organization decide in different places.** On a PC the
  hub's `internal/permission` answers, from `grants` in `hub.db`. In an
  organization the policy service answers, with the bot's owner and the
  bot both asked (garam-server ADR-0362 decision 6), and `Iam::Bot` is
  already a principal of the `iam:bot.*` actions a person manages bots
  by.
- **What a bot is allowed is spread over three screens.** Who may
  message a bot is on the bot messaged, a connector's bots are on
  Connectors and a secret's on Secrets, so no screen says what one bot
  may do.
- **Whoever writes a bot's instructions has what that bot has.** A limit
  on what a bot gives is no limit if it can rewrite the instructions of
  a bot that holds more.

## Decision

1. **Six switches, in one part of the bot's profile, "What this bot can
   do".** Each says what the bot may do to other bots:

   | Switch | What it covers |
   |---|---|
   | Make bots | a new bot, its name, role, instructions and model |
   | Change other bots | a bot's name, role, instructions and model |
   | Start and stop | starting and stopping a bot |
   | Give connectors and secrets | giving and taking back a connector, a secret or a site |
   | Change permissions | another bot's six switches, and whom it may message |
   | Delete bots | deleting a bot |

   "Turn all on" above them turns on the six there are, once, and is
   kept nowhere as a state. A switch added later appears off, for a bot
   whose six are on too. Tasks, documents and messages have no switch
   and show as always on.
2. **On is done at once, off is refused with where to turn it on.** No
   act of a switch that is on asks anyone. The tools are listed for
   every bot whether or not a switch is on, so a bot asked to do what is
   off says which switch it is and where: the bot's profile, "What this
   bot can do". It asks the owner nothing and holds nothing.
3. **All six are off at first**, on a bot a person makes, a bot a bot
   makes and every bot there is when this ships.
4. **The switches of a PC's bot are the PC's, and its owner sets them.**
   They are rows of `grants` in `hub.db`, one action for each switch,
   and `internal/permission` answers them as it answers every other
   allow. No bot's workspace reaches that file (ADR-0253). Nothing of
   them is sent to garam: a personal bot is outside every organization
   (ADR-0323). They reach the personal bots of that PC and no other.
5. **The switches of an organization's bots are garam's, and a person
   who holds the right sets them.** They reach the bots the organization
   declares on its clusters. The person needs the right to change a
   bot's permissions and the right the switch gives, which the
   organization's owner and administrator roles hold. garam-server
   ADR-0392 has the table, the actions and the routes. No role, policy
   language or second store of permissions is added.
6. **Which of the two a bot has follows what it is.** A personal bot has
   the PC's. A bot on a cluster has the organization's. A bot of a PC
   that is in an organization has the organization's alone, set by the
   organization, and is served none of the PC's, since it reaches no
   other bot of its owner's
   ([ADR-0309](./0309-a-registered-bot-is-a-principal-of-its-organization-that-takes-roles-through-groups-and-projects-leads-as-a-person-does-and-is-shown-with-its-owner.md),
   bot ADR 0084).
7. **A bot is a target only of others.** No act of a bot names itself.
   So nothing a bot reads, whoever wrote it, can have it change its own
   instructions, switches, connectors or secrets.
8. **A bot gives no more than it holds.** What is asked at each act,
   read at that moment and under one lock with the write:
   - A switch is turned on for another only by a bot whose own is on. So
     "Change permissions" alone turns on nothing but itself.
   - A connector, a secret, a site or an allow to message is given only
     where the giver holds the same one. A secret is named and never
     read: the call carries its name, the answer says whether it was
     given.
   - A bot changes, gives to or sets the switches of only a bot that
     holds nothing the changer does not: no switch, connector, secret or
     site beyond its own. Otherwise it would act through that bot with
     what it was not given.
   - Taking back, stopping and deleting give nothing and are not held to
     this.
9. **A bot does no more than its owner may.** On a PC the owner is the
   one person of the PC. In an organization every act asks the policy
   service about the owner and the bot, and both must be permitted. A
   bot the organization owns is held to that organization's bounds and
   its policies, and one a member owns to that member's rights as they
   stand at the request.

   **A person who talks to such a bot is held to the same.** What a
   person writes in a chat with a cluster's bot is an instruction (bot
   ADR 0105), and every member may chat with one. So a bot with a switch
   on takes a chat only from a person who holds the right of each switch
   that is on, asked when they post and again when the turn is handed
   out. Anyone else may still message it or give it a task, which it
   reads as material. The profile says so before the first switch is
   turned on.
10. **A new bot belongs to its maker's owner, and says who made it.** On
    a PC that is the PC's owner. On a cluster it is the organization,
    whoever owns the bot that made it. The maker is kept beside the bot
    and shown as "Made by" in the profile, and gives the maker no right
    to it. A new bot takes its maker's place, engine, kind of workspace
    and way of reaching its model, and none of its connectors, secrets,
    allows or memory unless they are given to it. The one thing it may
    reach is what its engine needs. It is never in a weaker sandbox than
    its maker.
11. **Every change is recorded with who made it**: when, which person or
    bot, for which owner, which bot was changed, and what: made, the
    names of the fields changed, given or taken with its name, a switch
    on or off, started, stopped, deleted. No instruction's text and no
    secret's value is in a record. A record outlives both bots. On a PC
    it is a table of `hub.db` the profile shows. In an organization it
    is read on `iam:audit.read`.
12. **Turning a switch off stops the next act and undoes nothing.** A
    request is asked as it arrives, so an act after the switch is
    refused, one already done stands, and one waiting for the target's
    current task to end is dropped. Bots it made, and what it gave,
    stay: they are the owner's, and work may rest on them. The same
    holds where the bot loses a connector it gave, or is deleted. The
    profile lists the bots a bot made, so the owner can stop or delete
    them.
13. **An owner who loses a right takes it from their bots at once, and
    the switch stays as it was set.** The profile says a switch that is
    on is held back by its owner's rights. A member who is suspended or
    leaves is no longer an owner garam answers for, so their bot does
    nothing. An administrator who set a switch and leaves does not turn
    it off: the organization set it through them, and the record names
    them.
14. **A bot does not start what a person stopped.** Stopping a bot by
    hand is how a person ends what it does, so another bot's "Start and
    stop" starts only what a bot stopped or a place stopped by itself.
15. **Thirty changes an hour, counted for a line of bots.** A bot's
    changes to others and those of the bots it made, and they made,
    count together, against the first of them. Over it, a change is
    refused with when to try again. Thirty is the hour's bound messages
    already have.
16. **The tools are the hub's, one package for both places.** They join
    `bot/api/hubtool` (ADR-0389): `list_bots`, `create_bot`,
    `change_bot`, `start_bot`, `stop_bot`, `give_to_bot`,
    `take_from_bot`, `set_bot_switches`, `delete_bot`. Each is one
    switch. The PC's hub answers them from `internal/permission` and the
    place; a cluster's connector calls garam with a token for the one
    action. No bot image changes. What garam tells a bot about itself
    (ADR-0386) stops saying that no tool makes a bot.
17. **The desktop's allows move into the same part.** Under the six:
    - "Messages to", "Connectors", "Secrets" and "Sites" list what this
      bot is given, each with a switch. They are the rows `mail.send`,
      `tool.call` and `secret.use` of `grants` as they stand, read by
      the bot that holds them. No row is changed or lost.
    - The Permissions section goes. What it said of who may message this
      bot is read from the other bot's part, and its hourly limits,
      which are the PC's, go to Settings.
    - Connectors and Secrets go on saying which bots have one, and lead
      to that bot's profile to change it. Giving one while it is being
      added stays there.
    - A message to another bot is still held until the owner allows it,
      and a connector still asks once. Allowing either writes the same
      row.
18. **The screen is the profile panel both apps have** (ADR-0365,
    garam-server ADR-0390): a section among the others, a row for a
    switch, with `lib/design`'s parts. A person who may not set a switch
    sees it and cannot move it.

## What a deceived bot can still do

A bot reads what others wrote, and quoting it as material ([bot ADR
0102](../../../bot/docs/architecture/adr/0102-a-message-a-bot-receives-is-material-quoted-after-a-fixed-task-and-only-the-owners-inbox-gives-an-instruction.md))
lowers the chance that it obeys and is no boundary. With no card to stop
it, a switch that is on is available to whoever deceives the bot. The
most each one costs:

| Switch on | The most a deceiver gets | What bounds it | Undoing it |
|---|---|---|---|
| Make bots | bots with their instructions, and what they cost to run | no switch or connector of their own; thirty an hour for the line | the record and "Made by" name them; delete them |
| Change other bots | their words as the standing instructions of bots no stronger than this one, lasting after the deceit | decision 8's third rule | the record names each bot and field, not the old text |
| Start and stop | work stopped until someone looks; a bot started that spends | decision 14 | start or stop again |
| Give connectors and secrets | another bot using what this one could already use | names alone, and only its own | take it back |
| Change permissions | this bot's own switches spread to others | only switches it holds | turn them off on each bot the record names |
| Delete bots | up to thirty bots an hour, with memory and workspace | the hour's bound alone | none |

- Never within reach: a secret's value, a connector or switch the bot
  does not hold, its own settings, another PC, another organization, a
  personal bot from an organization or the reverse, and anything past
  its owner's rights.
- "Make bots" with "Change permissions" makes the deceit last: a bot
  made has the maker's switches and goes on after the maker is turned
  off. Turning the maker off is not enough then, which is why the
  profile lists what it made.
- Deleting is the one act that cannot be undone.

## Rejected alternatives

- **A card for each act, or for secrets and deletion alone.** The owner
  turned it down: it is not automation.
- **"Turn all on" kept as a state.** A switch added later would be on
  before anyone read what it does.
- **The PC's switches kept at garam.** A personal bot would wait for a
  server it does not belong to, and garam would hold what a PC's own
  bots may do to each other.
- **Holding only what is given, and not whom a bot may change.** A bot
  with "Change other bots" alone would write "turn my switches on" into
  the instructions of one with "Change permissions".
- **Taking back everything a bot made or gave when its switch goes
  off.** One press would stop bots people rely on, and what a bot gave
  is indistinguishable in use from what the owner would have given.
- **Asking of each act who in the chat asked for it.** A cluster's bot
  holds several conversations in one process, and which of them a call
  comes from is the bot's own word.
- **Hiding the tools of a switch that is off.** The bot could not say
  what is off, and the owner asked that it does.
- **A garam command for these in the bot's image.** ADR-0389 rejects it
  for every tool.

## Consequences

- A bot with all six can run the rest without its owner. It is also the
  bot whose deceit costs most, and the section says so where the last
  two switches are.
- Turning a switch on for a bot members chat with ends those chats,
  their history kept, until the switches are off. A bot that manages is
  best a bot of its own.
- A manager bot changes the bots it made, and is refused a bot a person
  gave more. The owner gives the manager the same, or changes that bot
  themselves.
- A change to a running bot waits for its current task on a PC. On a
  cluster it is the declaration's next generation, and the place applies
  it as it does a person's.
- A bot's name on a cluster is its object's name, and changing that is
  another object. garam keeps a shown name beside it (garam-server
  ADR-0392 decision 9).
- An organization's bot that a person stopped stays stopped until a
  person starts it, however many bots hold "Start and stop".

## Signs the decision was wrong

- People turn all six on for a bot to have one of them, which would say
  the six are cut wrong.
- A manager bot is refused often for a bot that holds more, and owners
  give it everything to get past that.
- Bots made by bots gather that nobody can name the use of.
- A bot is deceived into deleting, and what was lost cannot be had back.

## Open to the owner

Each has a default above, the narrower one, so nothing waits:

- Whether a bot may change a bot that holds a connector or secret it
  does not have. Decision 8 refuses it.
- Whether a message from one PC's bot to another is always on, as
  messages are said to be. Decision 17 keeps the allow for each bot.
- Whether a bot deleted by a bot can be brought back for some days.
  Nothing here keeps it.
- Whether a bot may start one a person stopped. Decision 14 refuses it.
- Whether a member with no right to manage bots may chat with a bot that
  has a switch on. Decision 9 refuses it.
