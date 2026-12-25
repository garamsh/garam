# ADR 0423: The menu column is as wide as a person drags it, and a screen with a menu of its own takes its place

> Status: accepted; supersedes in part ADR-0362 (the column's width,
> what its top and foot hold) and ADR-0398 (the settings as a gear
> beside the account)
> Date: 2026-12-25

## Context

The owner's decisions of 2026-12-24 (sauce). The column was 260 pixels
and fixed. Its top held a name that opened the organization's home, a
switch and a +, and its foot an account with a gear beside it. Cowork's
tree folded out under one row of the menu, with the rest of the menu
still around it, and left it little room.

## Decision

1. **The column is as wide as a person drags it.** It opens at 300
   pixels, goes from 240 to 480 by its right edge, by the arrows while
   that edge has the focus, and back to 300 by two presses on it. The
   width is kept on the device and is the same for every screen. The
   column takes half the window at most; a narrower window shows less
   of the width chosen and keeps it. An app a server draws also reads
   it from a cookie, so the page does not move when it is opened. On a
   narrow screen the menu is a sheet of 300 and is not resized.
2. **The organization's name opens the organizations and a new one,
   and nothing else.** Picking the organization already chosen opens its
   home.
3. **The settings are a row of their own above the person's name.**
   Inside the settings it is not drawn.
4. **A screen with a menu of its own puts it in the column's place**:
   a line with the way back and its title, its own search, its own
   content, with the organization above and the person below, and the
   settings' row between them on a screen that is not the settings'. The way back returns to the screen it was entered from.
   `lib/design/src/menu` holds the frame; what stands inside is the
   entered screen's.

## Consequences

- An app that draws the menu keeps no width of its own. What is laid
  out beside the column reads its width from the column's own module.
- Cowork and the settings are written into the entered menu's content.
  Until the settings are, the settings row opens what the gear opened,
  and Manage keeps its row, since its pages have nowhere else to be
  reached from.
