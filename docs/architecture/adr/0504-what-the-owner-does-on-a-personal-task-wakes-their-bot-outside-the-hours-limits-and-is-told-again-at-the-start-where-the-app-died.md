# ADR 0504: What the owner does on a personal task wakes their bot, outside the hour's limits, and is told again at the start where the app died

> Status: accepted, built; amends
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> (what wakes, and decision 17, what the hour's limits count); amended by
> [ADR-0522](./0522-a-persons-own-documents-tasks-and-skills-are-kept-encrypted-at-garam-and-the-same-on-all-their-devices-which-do-the-merging.md)
> (an act made on another device)
> Date: 2027-01-02

## Context

A task the owner gave a bot, and an answer to its question, waited until
the owner pressed the bot's check button: only a bot's tool told the
wake rule what happened to a task. ADR-0450 does not say what the
owner's own acts on a screen do. A personal task is a sealed record
beside the hub's database, so no transaction holds both.

## Decision

1. **What the owner does on a personal task wakes the bot it reaches**:
   giving it, returning or reopening it, asking, answering, finishing
   what the bot asked for, and a comment, by whom it names.
2. **It is the owner's word.** It heeds no switch of what others wake,
   begins a chain at depth 0, and the stop switch holds it.
3. **It is outside the hour's limits**, of the bot and of a sender.
   Those bound what bots do to each other, and a person acts no faster
   than a person. The wait after a failed wake still holds.
4. **An act is told once.** The hub's database keeps which acts were
   told. At the app's start the tasks are compared with it, and what is
   missing is told. Acts from before the release that adds this are not.
5. **An answer a chat's card made wakes nothing more**: the card's
   message tells the bot. One whose card was not kept wakes.

## Consequences

- Many tasks given at once reach a bot in one wake or a few, not held to
  the hour.
- The start reads every personal task.

## Signs the decision was wrong

- A comment meant as a note starts work the owner did not want.
- A bot and its owner's automation keep each other working past the
  hour's limits.

## Rejected alternatives

- **Counting the owner's acts in the hour's limits.** The owner's own
  work would wait on what their bots sent each other.
- **One transaction for the task and its event.** It would move sealed
  records into the hub's database.
