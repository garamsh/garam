# ADR 0434: The desktop lists every organization of the signed-in account, and a person neither joins nor takes one off on a PC

> Status: accepted; supersedes in part ADR-0225 (decisions 2 and 5,
> and joining as an act of a person) and ADR-0270 (leaving an
> organization on this PC only)
> Date: 2026-12-26

## Context

- ADR-0225 made a PC join an organization apart from the account's
  membership. The desktop kept only the joined ones, so a member who
  signed in saw no organization, no Teams and no Cowork until they
  found "Join or create an organization".
- The menu of organizations was since made to switch and to make one,
  and no more.
- An organization sees a bot only by a seat its owner accepted
  ([ADR-0394](./0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)).
  Keeping an organization on a PC sends garam nothing: it is a row of
  the hub. So listing every organization of an account shows none of
  them anything.
- A PC on an earlier release could take an organization off itself and
  stay a member. That ended the registrations of its bots here. The
  owner did that on purpose.

## Decision

1. **The list follows the account.** After a sign-in, when the app
   starts, and whenever the list is read again, every organization of
   the signed-in account is in the PC's list, under its present name.
2. **One organization is chosen.** Where the list holds one and none is
   current, the one chosen last is taken, else the first by name. A
   person's choice is not changed.
3. **An organization leaves the list only on a whole answer.** It is
   taken out when the account's list was read whole and does not hold
   it. A list that failed, or was read in part, takes nothing out. Its
   bots are cut off as for an end the organization made (ADR-0251):
   no file, memory or chat is deleted. A session that cannot be renewed
   now is not a sign-out: the list kept stays, said to be unread.
4. **Nobody joins an organization on a PC, or takes one off it.** The
   menu switches and makes a new one. Only a person in no organization
   is offered "Join or create an organization". Leaving an organization
   is leaving its membership.
5. **Another account's organizations are not shown.** Signed out, none
   is listed. After a sign-in or a sign-out, none is listed until the
   account's list has been read, and a read the account changed during
   is dropped. A sign-out that left the session held changes neither.
6. **A bot the owner cut off stays cut off.** At the update to this
   release, each registration the owner ended by taking an organization
   off this PC is marked held, and a choice kept for a seat of that
   organization is dropped. The organization is listed again, but
   nothing is told of a held bot and it is not connected. It shows as a
   stopped bot; starting it, or accepting its seat, or bringing it
   here, connects it. The mark is set once, by the migration: no later
   release can end a registration this way.

   The reason: an update must not undo, without a word, what an owner
   cut themselves, and send garam something about it.

## Consequences

- A person who does not want an organization on this PC can no longer
  take it off. They leave the organization.
- A change of account takes the first account's organizations out of
  the list and cuts their bots off here. When that account signs in
  again, a seat still filled connects the same bot again, stopped, with
  its memory. So does a registration with no seat that an organization
  leaving the list ended, once garam answers it active with its SOUL,
  which it answers to the owner alone; one garam answers ended stays so.
- A held bot its owner had already started again, as a bot of their
  own, before the update is not connected by that start. Stopping and
  starting it connects it.
- An app of an earlier release run on the same data does not know the
  mark.

## Signs the decision was wrong

- People ask to hide an organization on one PC while staying a member.
- Owners do not find why a bot they cut off earlier is not connected.

## Options considered

- **Keep joining and join all automatically once.** A later membership
  would again be unseen until joined.
- **Connect every bot again at the update.** It undoes what an owner
  did and tells garam of it unasked.
- **A screen that asks about each held bot.** Rejected: starting the
  bot already says it.
