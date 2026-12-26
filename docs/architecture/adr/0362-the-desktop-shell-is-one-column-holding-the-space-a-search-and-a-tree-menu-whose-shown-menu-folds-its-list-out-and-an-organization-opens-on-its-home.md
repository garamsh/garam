# ADR 0362: The desktop shell is one column holding the space, a search and a tree menu whose shown menu folds its list out, and an organization opens on its home

> Status: accepted; decision 4 and the marking of decision 3
> superseded by
> [ADR-0364](./0364-the-desktops-empty-panes-say-one-line-an-organizations-home-lists-today-or-gives-way-to-chat-screens-change-at-once-dialogs-grow-in-and-the-first-bot-is-made-from-its-name.md);
> superseded in part by
> [ADR-0398](./0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
> (decision 2's menu for each space, not built); decision 6 in part
> superseded by
> [ADR-0404](./0404-the-desktop-shows-one-screen-at-a-time-with-no-tab-bar-and-holds-where-a-person-was-on-each.md);
> the column's width, top and foot superseded in part by
> [ADR-0423](./0423-the-menu-column-is-as-wide-as-a-person-drags-it-and-a-screen-with-a-menu-of-its-own-takes-its-place.md)
> Date: 2026-12-21

Drafted for the desktop's menu A and density B (garam#3189's design
round, after #3204). The number is the PM's reservation, after #3205
(0360) and the AppArmor decision (0361).

## Context

- **What was decided.** Of three menu mockups the owner's delegate
  (Cupa) chose A: one column at the left, the space at its top, a
  search that Ctrl+K also opens, and the space's menu as one tree. Of
  three densities, B: today's tokens (14-pixel text, 32-pixel menu
  rows) with the spacing put in order. Three refinements came with it:
  a row's chevron shows on hover or on the row folded out, and turns
  down there; a row with no list has none; folded, the menu shown keeps
  a faint mark; and an organization's home leaves out a part with
  nothing in it, with making a bot and inviting people in the bots'
  place where it has none.
- **What the shell was.**
  [ADR-0261](./0261-the-desktop-shell-is-a-rail-of-spaces-a-drill-down-list-column-a-tab-bar-and-a-floating-chat-dock.md)
  put the spaces on a 64-pixel rail and turned the column into a
  menu's list, under a back arrow, once the menu was picked. A person
  saw either the menu or the list, never where the list sat in the
  menu, and the rail and the column each marked a place: two marks
  for one location, which is mockup B, not the A chosen.
- **What the menus were.**
  [ADR-0292](./0292-a-spaces-menu-is-chat-inbox-cowork-and-bots-for-the-person-and-cowork-products-bots-and-people-for-an-organization-with-icons-from-one-lucide-set.md)
  gave an organization Cowork, Products, Bots and People and opened it
  on Cowork; #3204 put Chat back first, as the one way to the chats,
  with the dock of ADR-0261 decision 5 removed. The desktop has no
  organization home to open on.

## Decision

1. **One column of 260 pixels holds everything but the screen.** At its
   top the space's badge and name, which opens an organization's home,
   a switch (⇅) listing the person's space and each organization with
   the one shown checked, and the + that joins or creates one; under
   them a search field that opens the palette of decision 5; then the
   menu; at its foot the account, the Store and Settings. The rail is
   removed. A space is still the core's current organization (ADR-0261
   decision 2).
2. **Every space's menu starts with the desktop's four,** Chat, Inbox,
   Cowork and Bots, in that order. An organization adds, under a rule,
   Products and People, and Admin for an owner or administrator
   (`menuOf` and `DESKTOP` in
   `garam-desktop/frontend/src/shellMenu.ts`).
3. **The menu shown folds its screen's list out under its own row.**
   Chat, Cowork, Bots, People and Admin keep a list (`NESTS`); a click
   on another row opens it with its list folded out, a click on the row
   shown folds the list in or out, and the fold grows and shrinks in
   200 ms. Inbox and Products keep no list in the menu: Inbox shows its
   list as a pane of its screen, as the Store does. The chevron shows on
   hover or focus and on the row folded out, turned down; a row without
   a list has none. The row shown is marked full where it has no list,
   faintly where its list is folded in, and by its list's own selection
   where it is folded out. Up and Down walk the rows, Right folds out or
   opens, Left folds in. The screen's own action (a new chat, a new
   message, a new bot) sits on the row shown.
4. **An organization opens on its home,** the organization's name with
   its count of bots and people; what needs the person (the bots
   members asked to register, for an administrator); its bots as cards
   with how each is doing; and the five items changed last, drawers
   aside. A part with
   nothing in it is left out whole. With no bot, a New bot button, and
   Invite people for an administrator, take the bots' place. The
   person's own space opens on Chat as before.
5. **Ctrl+K and the search field open one palette** that finds, by
   name, the space's pages, the person's bots, an organization's people
   and the settings (Settings' sections, and Admin's for an
   administrator), and lists the menus to go to and the tab commands
   with their keys; before a word is typed it lists only the latter
   two. Up and Down choose, Enter opens, Esc closes. A page opens in
   Cowork with its tree folded out to it, a person on People, a setting
   on its section.
6. **The back navigation, the tabs and the addresses are unchanged**
   (ADR-0261 decision 4).

This supersedes decisions 1, 3 and 5 of ADR-0261 and decisions 2 and 4
of ADR-0292.

## Consequences

- Where a person is shows in one place, the menu, whatever is folded;
  a list no longer hides the menu it belongs to.
- A screen still places its list through the shell's slot; the slot is
  now the fold under the row, and a screen whose menu keeps no list
  draws it in a pane of its own (`InColumn` in `ListColumn.tsx`).
- The organization's home reads the members, the registrations and the
  Cowork tree when it opens; the palette reads the tree and the members
  when it opens, so a page made a moment ago is found the next time.
- The web console keeps ADR-0260's rail until its own change brings it
  to the same shape.

## Signs the decision was wrong

- People cannot find another organization once the rail is gone, or
  ask for the switch to stay open: the spaces would then belong back
  in sight, as a list at the column's top.
- A long list folded out pushes the menus under it out of the column
  often enough that people fold it in to reach them: the list would
  then belong in a column of its own again.
