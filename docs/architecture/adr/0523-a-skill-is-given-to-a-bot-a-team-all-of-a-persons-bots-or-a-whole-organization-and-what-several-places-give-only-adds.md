# ADR 0523: A skill is given to a bot, a team, all of a person's bots or a whole organization, and what several places give only adds

> Status: accepted, not built; supersedes ADR-0429 and ADR-0431 in part
> Date: 2027-01-02

This is the whole decision, garam-server's part included. It replaces
the sentence "No bot is named by itself" and the count of teams in
decision 4 of
[ADR-0429](./0429-an-organizations-skill-is-a-cowork-page-whose-text-reaches-its-bots-only-as-an-administrator-applied-it-and-a-seats-bot-only-as-its-owner-accepted-it.md),
whose decision 15 put a single bot off, and decision 5 of
[ADR-0431](./0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md).

## Contents
- Context
- Decision
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **sauce decided the shape** (2027-01-02): a skill is given to a bot, a
  team, all of one's bots or a whole organization, and every bot in the
  place it was given to uses it.
- An organization could not give one bot a skill. It had to make a team
  of that one bot.
- A person's bot could have a skill switched off for itself while all
  the others kept it, and where two skills disagreed an order of places
  said which won. Both make "who uses this skill" a question with
  exceptions.
- A list that says one origin for each skill does not say where to go to
  take the skill away.

## Decision

1. **A skill is given to places, and several may be chosen.**

   | Skill | Places | Who chooses them |
   |---|---|---|
   | a person's own | chosen bots of theirs, or all of them | the person |
   | an organization's | bots and teams of it, or the whole of it | who may apply it, as now |

   An organization names at most 50 bots and teams together, and may
   name none: the skill stays on, no bot of the organization's is given
   it, and what members added to their own bots goes on. That holds for
   the first application too. The whole organization is not given
   together with a list, which would add nothing.
2. **Every bot in a place has the skill**, and who is in the place is
   read at each call.
   - The whole organization is the bots declared on its clusters and
     those in its seats. A member's personal bot is none of them.
   - All of a person's bots are their personal bots. One of theirs in an
     organization's seat is none of them.
3. **Places only add.** A bot that receives one skill from several
   places has it once. No place comes before another, and no bot is
   excepted from a place it is in: a skill is taken away where it was
   given. A skill's whole switch stays, for the organization's and for
   a person's own.
   - What the bot's own instructions and its owner say comes before a
     skill, as before. That is no order among skills.
4. **An organization names a bot that is its own**: one declared on a
   cluster of it, or one in a seat of it.
   - A seat's bot is given a version only after its owner accepted it,
     however it was given (ADR-0429 decision 8).
   - **What was given to a bot by name ends with the bot**: when its
     declaration is deleted, and when it leaves its seat. It does not
     come back with a bot of the same identifier, or with the same bot
     seated again.
   - A bot the reader may not read is not named to them. It is counted
     among the others, as an unreadable team is, and a change they make
     leaves it as it is.
   - The record of changes and the download of an organization carry the
     bots as they carry the teams.
5. **A bot's list says every place each skill was given to it**, beside
   whose text it is.
   - The places are the bot itself, a team, all of its owner's bots and
     the whole organization.
   - A team is named where the bot that asks may read it, and is
     otherwise "another team" (ADR-0429 decision 4).
   - A skill of an organization that a member added to a personal bot
     says where the member gave it, and stays the organization's text.
   - Whose text a skill is decides how a turn that read it is treated.
     The place decides nothing of that.
6. **No permission grows.** An organization's places are chosen by who
   holds the right to apply its skills, and a person's by the person. A
   changed text still reaches nobody until it is applied again.
7. **One window gives a skill**, and a person's bots, an organization's
   teams and bots and its whole are chosen in it together. Where the
   text then lives follows from what is chosen.
   - Any place of an organization makes the skill that organization's.
     Its text is kept by the organization, and the person's own bots get
     it by reference (ADR-0431 decision 4). The window says in one line
     that administrators can see and change the text, **as soon as such
     a place is chosen** and before anything is given.
   - A person's bots alone leave it the person's own. An organization's
     place added later makes it the organization's, and what the person
     kept becomes the reference. No second copy of the text stays.
   - For a person who may not give in the organization, its places are
     shown, cannot be chosen, and say why.
   - Taking a place away takes that place away and nothing else. Where
     none is left the skill is shown as given to nobody yet, and is not
     switched off, since other members may use it on bots of their own.
   - The whole switch is kept apart, under the skill's further actions,
     and says before the press that what members use on their own bots
     stops with it.
   - Where one part succeeds and another fails, as the organization's
     and not a bot of the person's, the window says which did and which
     did not, and offers the press again.
   - The count of bots a press would give to is of those the person may
     see.

## Consequences

- One bot can be given an organization's skill without a team made for
  it.
- A skill a person had switched off for one bot reaches that bot again.
  To keep it from that bot, they give it to the other bots by name, and
  a bot made later is then not given it.
- Two skills that disagree reach a bot with nothing said about which to
  follow. The bot is told what its instructions and its owner say, and
  asks where that does not settle it.
- A person's skill given to an organization's place is no longer theirs
  alone: administrators read and change it, and their own bots read it
  only while garam answers.
- A list of one skill can name several places, and removing the skill
  from a bot can take more than one of them.

## Signs the decision was wrong

- Bots follow the wrong one of two skills that disagree, seen in work
  done again.
- People ask to keep one bot out of a team's skill, or make teams only
  to leave a bot out.
- Organizations reach the 50 by naming bots one by one.

## Options considered

- **Keeping the order, with a bot given by name first.** Rejected: a
  person would have to know the order to know what a bot does, and the
  screens that give a skill do not show it.
- **Keeping the switch for one bot.** Rejected: it is an exception kept
  away from where the skill was given, so the place says a bot has a
  skill that it has not.
- **Bringing a bot's gift back when it is seated again.** Rejected: the
  one who gave it saw it end with the bot's leaving, and nobody would be
  asked about the return.
