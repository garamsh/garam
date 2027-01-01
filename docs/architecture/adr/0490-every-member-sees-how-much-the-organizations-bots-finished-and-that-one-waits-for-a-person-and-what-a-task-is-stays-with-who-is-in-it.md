# ADR 0490: every member sees how much the organization's bots finished and that one waits for a person, and what a task is stays with who is in it

> Status: accepted, not built; qualifies
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (decision 5: that a task of an organization's bot is there is told to
> every member, and what it is still to nobody but who is in it)
> Date: 2027-01-01

What this says of garam as it is was read at garam
`d2e80b451a635695e69b1e0a2e4f5ca7177f4dca`.

## Context

- ADR-0475 decision 5 has who is in a task read it, and nobody else. An
  administrator is in no task by their role.
- So nobody can see what the organization's bots did together. Who
  looks after them asks each person who gave them work.
- A bot that waits for a person stands still. Where that person is away,
  no colleague sees it.
- `listBots` and `listChatBots` tell every member which bots there are
  and their state.

## Decision

1. **Every member reads, of each bot of the organization's own, its state
   and how many tasks it finished in the last 30 days.** These are the
   bots `listBots` answers and those declared on the organization's
   clusters, where the member may read the bot. The number is garam's
   count, and it names no task.
2. **Every member reads that a task of such a bot waits for a person**:
   which bot, and since when. The same holds for each task a bot
   finished in those 30 days: which bot, and when.
3. **What a task is stays ADR-0475 decision 5's.** Its title, what was
   said, its people and its ID are answered only to who is in it. An
   owner and an administrator are readers like any other. The server
   decides it, and the row for everybody else has no member that says
   why.
4. **A task of a bot of a member's PC is in none of these reads.** It is
   its owner's, who reads it with their own tasks.
5. **A bot's token reads them as who asked in its run may**, by ADR-0481
   decision 7. What bears the mark of outside words is left out and
   counted, as in every list.
6. The desktop app does not have the screen. The console has it, at the
   top of Bots.

## Consequences

- A member learns that a colleague gave a bot work, and when, and not
  who did or what it is.
- In an organization of a few people the time alone can tell who gave
  the work.
- Whoever looks after the bots sees which of them stands still, and asks
  around, since garam does not say for whom it waits.
- The count and the list agree, since both are of 30 days.

## Signs the decision was wrong

- People stop giving a bot work since others see when they did.
- Rows that say "Not shared with you" are most of the list, and nobody
  acts on them.
- Members ask an administrator for the title of a task they see there.

## Options considered

| Option | Why not |
|---|---|
| Titles for owners and administrators | ADR-0475 decision 5 has them in no task by their role, and people write in a task what they would not write to their employer |
| Only the tasks the reader is in | it is what their own list is, and a bot that stands still for somebody else stays unseen |
| The name of who a task waits for | it tells who works with which bot on what day |
| A log of all time | the count would say a bot's age and not how it does |
