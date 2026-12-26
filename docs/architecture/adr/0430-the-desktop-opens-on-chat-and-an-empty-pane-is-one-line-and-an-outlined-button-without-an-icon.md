# ADR 0430: The desktop opens on Chat, and an empty pane is one line and an outlined button without an icon

> Status: accepted
> Date: 2026-12-26

The number is the PM's reservation.

## Context

- The chosen mockups of the desktop draw an empty pane as one line of
  plain text and an outlined button, with no icon over them.
  [ADR-0364](./0364-the-desktops-empty-panes-say-one-line-an-organizations-home-lists-today-or-gives-way-to-chat-screens-change-at-once-dialogs-grow-in-and-the-first-bot-is-made-from-its-name.md)
  decision 1 drew one line under one icon.
- The mockups open the app on Chat. By ADR-0364 decision 2 and
  [ADR-0362](./0362-the-desktop-shell-is-one-column-holding-the-space-a-search-and-a-tree-menu-whose-shown-menu-folds-its-list-out-and-an-organization-opens-on-its-home.md)
  the app opened on the chosen organization's home.

## Decision

1. **The app opens on Chat.** An organization's home stays, reached
   from the menu by picking the chosen organization. This supersedes
   the opening on the home in ADR-0362 and ADR-0364.
2. **An empty pane is one line and, where one action fills it, an
   outlined button, without an icon.** It is `lib/design`'s
   `empty-pane`. This supersedes the icon of ADR-0364 decision 1; the
   rest of that decision stands.

## Consequences

- What an organization has for today is one click further.
- A screen of `lib/design` draws its empty state alike in the desktop
  and in the web console.

## Signs the decision was wrong

- People open the app and go to the organization's home first, each
  time.
- People miss the line of an empty pane, or take the pane for one that
  has not loaded.
