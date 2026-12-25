# ADR 0390: The Cowork's column holds its pins and pages alone, and the rest is reached from its row, the palette and a page's command menu

> Status: accepted; superseded in part by
> [ADR-0415](./0415-cowork-opens-on-what-changed-last-drawn-once-and-the-server-lists-it-with-a-bounded-question.md)
> (decision 1, and the home of schedules and to-dos in decision 2; the
> rest stands)
> Date: 2026-12-22

Supersedes, in part,
[ADR-0291](./0291-the-desktop-cowork-is-a-node-tree-in-the-column-with-pins-on-top-and-the-memory-and-trash-below-and-a-drawer-shown-as-cards-a-table-a-board-or-a-calendar.md):
what its column holds besides the pins and the tree, and its decision 9.

## Context

The owner judged the Cowork against its prototype: the column under the
Cowork row carried the space's name, a label of where the space keeps
it, a search, two ways to make a node, the bots' memory and the trash,
beside pages nested in an already narrow column. The prototype's column
is the pages. Keeping those lines and making them smaller was the
alternative, and it left the column unlike the one decided on.

## Decision

1. **Under its row the Cowork lists the pinned pages and the tree,
   nothing else.** A row's `+` and `⋯` take no width until the row is
   pointed at or holds the focus.
2. **The Cowork row's `+` makes a page, and its `⋯` goes to the home of
   schedule and to-dos or to the trash.** The palette offers the same,
   and a new page, chat room, schedule or canvas, from any screen.
3. **A page's command menu (`/`) makes a chat room, a schedule or a
   canvas and asks a bot about the page.** A page draws no button of its
   own for the ask. A page one may only read opens no command menu, so
   its `⋯` holds the ask.
4. **A bot's memory is read in that bot's settings,** and the memory is
   no row of the tree. Its memory section holds the lines of the
   workspace's memory index and the pages of `.memory/<bot>`, which open
   there as text: the store takes no writing in the memory from the app,
   so the editor is not their place.
5. **No line says where a space keeps its Cowork.** Sharing says it
   where it bears on what is done: a page of this PC is shared as a
   copy.
6. **A sheet or a dialog of the shared screens, and the desktop's
   palette, dim the page behind them by a tenth of black without
   blurring it, in either theme.** Other dialogs keep the deeper shade
   of dark.

## Consequences

- A person who has not met `/` or Ctrl+K finds no button for a chat
  room, a schedule, a canvas or an ask.
- The home and the trash are two presses from a page, where each was
  one.
- The trash and the bots' memory are not seen until looked for.

## Signs the decision was wrong

- People ask where the trash, a bot's memory or a new chat room is.
- People keep a page open as a way back to what the column listed.
