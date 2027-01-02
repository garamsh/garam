# ADR 0508: An organization's Bots table holds the bots of this PC that are the organization's alone

> Status: accepted, built; supersedes in part
> [ADR-0365](./0365-a-bot-is-talked-to-in-chat-alone-and-bots-lists-every-bot-of-a-space-in-one-table-whose-row-opens-the-profile-the-chat-header-opens.md)
> (decision 2, that an organization's table holds every bot of this PC,
> and decision 5, where a bot is offered from)
> Date: 2027-01-02

## Context

An organization's Bots listed every bot of this PC beside the bots the
organization has. A person's own bots read as the organization's and
were counted with them. The one way to the screen was the command
palette.

## Decision

1. **The table holds the organization's bots**: the bots of this PC
   with a seat or a registration there, the registrations whose bot is
   not on this PC, and the bots on its clusters. A bot of the person's
   own is listed in My bots alone.
2. **A seat is asked for from the bot's own page** in My bots, of the
   chosen organization, and from the head of the organization's Bots,
   where the bot is picked. A bot a registration made or holds is
   offered nowhere.
3. **A bot is listed by the name the person gave it.**
4. **The Teams screen's head leads to the table**, in its ⋯.

## Consequences

- A person with no bot in an organization sees an empty table there.
- The desktop reads the registrations on a bot's own page.

## Signs the decision was wrong

- A person looks for their own bot in an organization's Bots to ask for
  a seat and does not find the way.
