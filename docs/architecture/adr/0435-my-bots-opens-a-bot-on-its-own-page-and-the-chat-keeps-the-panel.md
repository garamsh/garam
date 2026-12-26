# ADR 0435: My bots opens a bot on its own page, and the chat keeps the panel

> Status: accepted, built; supersedes in part ADR-0365 (decision 4, the
> screen a row of the person's own Bots opens)
> Date: 2026-12-26

## Contents
- Context
- Decision
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- ADR-0365 decision 4 opens a bot's profile in a panel beside the table,
  the same panel the Chat header opens, with Work and the settings as
  sections that unfold and not as tabs.
- A bot is given skills
  ([ADR-0431](./0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)),
  a list with switches, what it received and a window to add from. A
  panel as narrow as the one beside a chat does not hold it beside the
  settings.
- `lib/design` draws a bot's own page with the tabs Doing, Skills and
  Settings, and a Skills tab for it. The pictures the screens are
  measured against draw that page.

## Decision

1. **A row of the person's own Bots opens the bot on a page of its own,**
   in place of the table: the bot's look, name and what it is for, Chat,
   and the tabs Doing, Skills and Settings. A line above the head goes
   back to the table. The page and the table are where they were left.
2. **The tabs hold what the panel held,** and nothing new. Doing has how
   the bot is, where it runs and on which AI, Check tasks now, the star,
   what waits on the person, its registration's line, its Work and its
   screen. Settings has the sections that unfold, Pause or Resume among
   them.
3. **The Skills tab lists what the bot is given by where it is from.** A
   bot of the person's own has theirs, with a switch each, and skills are
   added to it there. A bot an organization knows, in a seat or placed
   on a cluster, has that organization's alone, as ADR-0429 decision 7
   gives them, with no switch.
4. **The panel beside a chat stays as ADR-0365 has it,** with one line
   more: how many skills the bot has, which opens the Skills tab of its
   page. The panel of an organization's Bots stays too.
5. **A row's menu and the page's are one,** and Delete from a row opens
   the page, which asks.

## Consequences

- One bot has two shapes on the desktop, a page from the table and a
  panel beside its chat, built from one component that holds what both
  show.
- Choosing another bot takes a step back to the table first.

## Signs the decision was wrong

- People go back and forth between the table and pages to compare bots.
- Something is added to the panel or to the page and missed in the other.

## Options considered

- **A Skills section that unfolds in the panel.** Rejected: the list,
  its switches and the window it adds from do not read at the panel's
  width, and the pictures chosen for the screens draw a page.
- **The page beside a chat too.** Rejected: it would take the
  conversation off the screen.
- **A page for an organization's Bots too.** Rejected for now: its rows
  are also registrations with no bot on this PC, which the page has
  nothing to show of.
