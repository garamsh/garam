# ADR 0393: What a bot may do to other bots is switches on its profile, off at first, done without asking where on, and never past what the bot and its owner hold

> Status: accepted, not built; decision 8 amended by
> [ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)
> (no bot changes one that runs without isolation); decision 17 built in
> part by
> [ADR-0453](./0453-a-letter-between-the-owners-bots-on-one-pc-goes-with-no-allow.md);
> superseded in part by
> [ADR-0476](./0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
> (decision 2: a switch that is on no longer does without asking; not
> built)
> Date: 2026-12-22

The owner's decision of 2026-12-22 (sauce), with its answers of the same
day and the findings of two security reviews, drafted before the code.
It fills the place ADR-0389 leaves open, a tool that makes a bot, and
changes where
[ADR-0321](./0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)
and
[ADR-0227](./0227-a-desktop-secret-is-a-keyring-value-with-its-sites-and-a-bot-sends-with-it-through-the-hub-or-is-given-it-as-an-unprotected-environment-variable.md)
have a bot's allows given. What garam-server stores, asks and records
for an organization is garam-server ADR-0392.

## Contents
- Context
- Decision
- What a deceived bot can still do
- Rejected alternatives
- Consequences
- Signs the decision was wrong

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

1. **Six switches for what a bot does to others and one for which
   others, in one part of the bot's profile, "What this bot can do".**

   | Switch | What it covers |
   |---|---|
   | Make bots | a new bot, its name, role, instructions and model |
   | Change other bots | a bot's name, role, instructions and model |
   | Start and stop | starting and stopping a bot |
   | Give connectors and secrets | giving and taking back a connector or a secret |
   | Change permissions | another bot's switches |
   | Delete bots | deleting a bot |
   | Manage bots with more rights than this one | those above on a bot decision 8 would refuse |

   "Turn all on" above them turns on the seven there are, once, and is
   kept nowhere as a state. A switch added later appears off, for a bot
   whose others are on too. Tasks, documents and messages have no switch
   and show as always on.
2. **On is done at once, off is refused with where to turn it on.** No
   act of a switch that is on asks anyone. The tools are listed for
   every bot whether or not a switch is on, so a bot asked to do what is
   off says which switch it is and where: the bot's profile, "What this
   bot can do". It asks the owner nothing and holds nothing.

   Before the first switch is turned on, the part says in one line each
   that the bot can be deceived by what it reads, that only people who
   could do the same may chat with it or give it a task, and whether its
   conversations start anew (decision 9). The seventh adds that the bot
   can then use the connectors of the bots it manages, and pages shared
   with them that the person may not open. Where a bot has changed this
   one, turning on "Change permissions" or the seventh shows it first
   (decision 8).
3. **All are off at first**, on a bot a person makes, a bot a bot makes
   and every bot there is when this ships.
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
   instructions, switches, connectors or secrets. The rule table by
   which a personal bot may open another bot's chat and mailbox
   (ADR-0258) is no way round: it changes nothing, no switch is read
   from it, and no tool serves a bot another's chat or mailbox. A tool
   that came to would be held to decision 8.
8. **A bot gives no more than it holds, and changes no bot that holds
   more.** Both are read at the act, under one lock with the write and
   with every other write that gives a bot something, a person's too.
   - A switch is turned on for another only by a bot whose own is on. So
     "Change permissions" alone turns on nothing but itself.
   - A connector or a secret is given only where the giver holds the
     same one, which is the same thing at the same place and not one of
     the same name. A secret is named and never read.
   - A bot changes, gives to or sets the switches of only a bot that
     holds nothing the changer does not. What can be compared as a whole
     is: switches, connectors, secrets, sites, services, engine account
     and kind of workspace. What cannot be is not weighed: a bot that
     was given any role, team, project, lead, shared page, plugin,
     screen or folder of the PC is refused, whatever the changer has.
     One page does not count: that of a task the changer made and gave
     it, which is still its and not done, and which the changer may read
     now. Otherwise a bot would act through another with what it was not
     given.
   - Taking back, stopping and deleting give nothing and are not held to
     this.

   **The seventh switch lifts the third rule and no other.** With it on
   a bot may also manage one that holds more. It never reaches a bot
   that has "Change permissions" or the seventh switch itself on: by
   that bot's instructions it could turn on its own. It gives no more
   than it holds still. The person who turns it on holds the rights to
   manage bots and permissions, which are not all that such bots may
   hold: a page shared with one may be closed to that person. Each use
   asks the owner's rights and the organization's policy again.

   **What a bot wrote into another is shown before that other is given
   more.** The rules above read the moment. A bot could change one that
   is weak now, and a person could then give that one "Change
   permissions". So a person who turns that or the seventh on for a bot
   that a bot has changed is shown who changed what and when, and its
   role and instructions as they are now, and confirms them. A change
   after that asks again. It holds on a PC and in an organization.
9. **A bot does no more than its owner may, and takes orders only from
   who could do the same.** On a PC the owner is the one person of the
   PC. In an organization every act asks the policy service about the
   owner and the bot, and both must be permitted. A bot the organization
   owns has the organization as owner, which bounds little: what bounds
   it is its own permits, the organization's policies, and decision 8.
   - **A bot with a switch on takes a chat only from a person who holds
     every right its switches use**, the right to change permissions
     always among them, asked when they post and again when the turn is
     handed out. What a person writes to a cluster's bot is an
     instruction (bot ADR 0105), and every member may chat with one.
   - **A task is given to it by the same people alone.** A task given
     before is held, unread, unless its giver is one of them.
   - **A task stays theirs.** Where anybody else changes the title,
     text, values or files of its page, answers a question on it or
     moves it with a note, the task stops for that bot: it is listed as
     held and its page is not served to the bot, until a person with the
     right reads what changed and confirms it. A comment is material and
     stops nothing.
   - **A message, a comment and what else is written in Cowork still
     reach it, as material.** None is a permission or an approval,
     whoever sent it.
   - **Turning the first switch on starts its conversations anew**, so
     that what others said before is not in them. Its memory is kept. It
     holds for Claude Code, Codex and OpenCode on a cluster whose
     adapter keeps the bot's home (interface 2, release 0.9.0), where
     each turn is a conversation of its own. An adapter of before keeps
     one conversation for all turns until the bot is stopped and
     started, and there the part says so before the switch is turned on.
     A bot of a PC talks with its owner alone, so nothing of others' is
     in its conversations but as material.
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
    on or off, started, stopped, deleted. A change of instructions keeps
    the text it replaced, which who may change the bot reads, so that it
    can be put back. A bot's change names whose turns it had in hand
    then: a hint of who asked and not a proof, since which turn a call
    came from is the bot's own word. No secret's value is in a record. A
    record outlives both bots. On a PC it is a table of `hub.db` the
    profile shows. In an organization it is read on `iam:audit.read`.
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
14. **Stopped means nothing of the bot runs, and a bot does not start
    what a person stopped.** A stop ends the bot's process, its
    workspace, its turns and its use of a model, and not its token
    alone. On a PC the hub does so now. On a cluster it is one word in
    the Bot's declaration that its place applies, which is what #3246
    asks for and garam-server#138 and #3226 wait on: it is built once,
    for a person's button and a bot's tool. garam holds the stop, and
    the trash, itself and writes the word from it, so that no client's
    write of a declaration takes either away. Until a cluster's place
    applies it, "Start and stop" is shown there as not available.
    Stopping by hand is how a person ends what a bot does, so another
    bot starts only what a bot stopped or a place stopped by itself.
15. **Thirty changes an hour, counted for a line of bots.** A bot's
    changes to others count together with those of every bot it made or
    turned a switch on for, and of theirs, against the first of them. So
    neither making a bot nor giving it a switch adds to the bound. Over
    it, a change is refused with when to try again. Thirty is the hour's
    bound messages already have.
16. **The tools are the hub's, one package for both places.** They join
    `bot/api/hubtool` (ADR-0389): `list_bots`, `create_bot`,
    `change_bot`, `start_bot`, `stop_bot`, `give_to_bot`,
    `take_from_bot`, `set_bot_switches`, `delete_bot`. Each is one
    switch. The PC's hub answers them from `internal/permission` and the
    place; a cluster's connector calls garam with a token for the one
    action. No bot image changes. What garam tells a bot about itself
    (ADR-0386) stops saying that no tool makes a bot.
17. **A PC's bots message each other with no allow, and the allows of
    connectors and secrets are shown here.**
    - A bot messages every bot of the same owner on the PC, and whom an
      organization's policy lets it. The hold ADR-0321 decision 4 puts
      on such a message until the owner allows it goes, and a migration
      deletes the rows of `mail.send`. What is received is material,
      wakes nothing, and keeps its hourly bound.
    - "Connectors" and "Secrets" are listed under the switches with a
      switch for each, read by the bot that holds them, from the rows
      `tool.call` and `secret.use` as they stand. No row is changed or
      lost. A connector still asks once, and allowing it writes the same
      row.
    - The Permissions section goes. Its hourly limits, which are the
      PC's, go to Settings, and a bot's sites stay a setting of the bot
      that a person changes.
    - Connectors and Secrets go on saying which bots have one, and lead
      to that bot's profile to change it. Giving one while it is being
      added stays there.
18. **The screen is the profile panel both apps have** (ADR-0365,
    garam-server ADR-0390): a section among the others, a row for a
    switch, with `lib/design`'s parts. A person who may not set a switch
    sees it and cannot move it.
19. **A deleted bot stays in the trash for seven days, whoever deleted
    it.** It is built after the rest. Until then the switch and its tool
    say that a deleted bot cannot be brought back.
    - In the trash a bot is stopped as decision 14 has it, and may use
      no connector, secret or token. Its switches, what it was given,
      its place on every allow list, and its roles, teams and shares are
      taken away when it goes in.
    - Its name and its identifier stay its own for the seven days, so no
      other bot is made under either.
    - A person brings it back, with its instructions, memory and
      workspace, every switch off and nothing given.
    - After seven days it is deleted. Its workspace and that workspace's
      volume go then and not before, by the rule there is for the
      workspace of a bot that is gone (garam-bot-operator ADR-0099). A
      place that keeps a workspace in no volume (#3319) may lose its
      files when the bot is stopped, and the trash says so there.
20. **None of this reaches a member's own bot.** A bot of a PC that is
    in an organization is stopped, changed or deleted by its owner. The
    organization switches it off or takes it out. No bot's switch does
    either.

## What a deceived bot can still do

A bot reads what others wrote, and quoting it as material ([bot ADR
0102](../../../bot/docs/architecture/adr/0102-a-message-a-bot-receives-is-material-quoted-after-a-fixed-task-and-only-the-owners-inbox-gives-an-instruction.md))
lowers the chance that it obeys and is no boundary. With no card to stop
it, a switch that is on is available to whoever deceives the bot. The
most each one costs:

| Switch on | The most a deceiver gets | What bounds it | Undoing it |
|---|---|---|---|
| Make bots | bots with their instructions, and what they cost to run | no switch or connector of their own; thirty an hour for the line | the record and "Made by" name them; delete them |
| Change other bots | their words as the standing instructions of bots no stronger than this one, lasting after the deceit | decision 8's third rule | the record has the text that was replaced |
| Start and stop | work stopped until someone looks; a bot started that spends | decision 14 | start or stop again |
| Give connectors and secrets | another bot using what this one could already use | names alone, and only its own | take it back |
| Change permissions | this bot's own switches spread to others | only switches it holds; one bound for the line | turn them off on each bot the record names |
| Delete bots | up to thirty bots an hour, with memory and workspace | the hour's bound alone | none until the trash is built, then seven days |
| Manage bots with more rights | every connector, secret and role of the bots it may reach, used through their instructions | never a bot that can change permissions; the organization's policy | put the text back; what was done meanwhile stays |

- **What stays open.** A message, a task's page, a document or a web
  page can deceive the bot, and everything above can follow. So can what
  others wrote before the first switch was turned on, where it stayed in
  the bot's memory, its files, a document or a task: a later turn of
  someone with the right, or an automation, may act on it. Starting the
  conversations anew does not clear those. People are told so where they
  turn a switch on.
- **A PC in developer mode holds none of this, and that is a risk left
  open.** Its bots run in no sandbox and can write `hub.db` (ADR-0253),
  so any of them can turn on its own switches and those of the others,
  and take the record away. The switches there say what the owner means
  and are no boundary. The part says it above the switches for as long
  as the mode is on: "In developer mode a bot can go past these
  switches".
- Never within reach: a secret's value, a connector or switch the bot
  does not hold, its own settings, another PC, another organization, a
  personal bot from an organization or the reverse, and anything past
  its owner's rights.
- "Make bots" with "Change permissions" makes the deceit last: a bot
  made has the maker's switches and goes on after the maker is turned
  off. Turning the maker off is not enough then, which is why the
  profile lists what it made.

## Rejected alternatives

- **Letting anyone chat with a bot that manages, and holding its
  management tools to the rights of who spoke in that turn.** The owner
  preferred it, and it is not safe. The server knows who wrote each turn
  and not which turn a tool call belongs to: a cluster's connector
  proves the bot alone, and the tool token is in the workspace. A turn's
  lease is 30 seconds and is not extended, and a process the bot left
  running outlives it. Other people's words stay in memory, files and
  the running conversation. A turn that nobody spoke in, an automation,
  would have the widest rights of all.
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
- **Hiding the tools of a switch that is off.** The bot could not say
  what is off, and the owner asked that it does.
- **A garam command for these in the bot's image.** ADR-0389 rejects it
  for every tool.

## Consequences

- A bot with all of them on can run the rest without its owner. It is
  also the bot whose deceit costs most, and the section says so where
  the last two switches are.
- Turning a switch on for a bot members chat with ends those chats and
  the tasks they give it, their history kept, until the switches are
  off. A bot that manages is best a bot of its own.
- Somebody who edits the page of a task a manager bot is on stops it
  there until a person with the right confirms the page.
- A manager bot changes the bots it made, and is refused a bot a person
  gave more, or put in a team. The owner turns
  the last switch on, or changes that bot themselves.
- A change to a running bot waits for its current task on a PC. On a
  cluster it is the declaration's next generation, and the place applies
  it as it does a person's.
- A bot's name on a cluster is its object's name, and changing that is
  another object. garam keeps a shown name beside it (garam-server
  ADR-0392 decision 9).
- An organization's bot that a person stopped stays stopped until a
  person starts it, however many bots hold "Start and stop".

## Signs the decision was wrong

- People turn all on for a bot to have one of them, which would say they
  are cut wrong.
- A manager bot is refused often for a bot that holds more, and owners
  give it everything to get past that.
- Bots made by bots gather that nobody can name the use of.
- A bot is deceived into deleting, and what was lost cannot be had back.
- The seventh switch is on for most manager bots.
