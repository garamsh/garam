# ADR 0414: The Inbox's lists are one drawing in both apps, and a row offers one menu and no drag

> Status: accepted; adds to
> [ADR-0402](./0402-a-screen-the-desktop-and-the-web-both-have-is-drawn-once-in-lib-design-and-each-app-gives-it-a-port-and-its-words.md)
> Date: 2026-12-23

## Context

The desktop and the web each drew the Inbox's lists, and the two had
drifted apart. ADR-0402 has a screen both apps have drawn once, with a
port and words. The Inbox's rows come from different reads in each app:
the desktop lists what its PC holds beside what the server does, and
the web lists the server's alone. No single port names both.

A row has things that can be asked of it. The lists have no order a
person sets and no folder to move a row to.

## Decision

1. **The Inbox's lists are drawn by `lib/design/src/inbox/`**: the
   heading and its tabs, the organization filter, the task list, the
   notice list and the row. They take what was read and what a row can
   be asked as props, rather than a port.
2. **A row has one list of actions.** The ⋯, a right click and a long
   press open it, and the keyboard reaches it through the ⋯.
3. **A pointer over a row shows at most two of them as buttons** beside
   the ⋯.
4. **A row is not dragged.** There is no place to move it to.

## Consequences

- A change to how a list looks or behaves is made once, and each app
  keeps its reads and its words.
- Each app decides which actions a row has, so the apps can differ
  there where one holds what the other does not.
- The pane that reads what a row opens is not part of this decision.

## Signs the decision was wrong

- An app copies one of these components to change how it draws.
- A row needs a third button under a pointer to be usable.
- The lists gain an order or a folder a person sets.
