# ADR 0404: the desktop shows one screen at a time, with no tab bar, and holds where a person was on each

> Status: accepted
> Date: 2026-12-23

## Context

- **What the owner decided** (2026-12-23, sauce): the desktop follows
  the mockup, which has no tabs, and a menu that needs tabs may have its
  own inside it. This replaces the decision of 2026-12-20 to have tabs
  only where a person asks for one.
- **What the tab bar did.** It kept each screen opened, by its space and
  menu, so a person could go back to one. It did not keep what was
  chosen, typed or scrolled on a screen, which went with the screen.
- **What already outlived a screen.** The text of an answer, a reply or
  a comment is held by `cowork/window/unsent.ts`, and the Cowork holds
  the page it had open.

## Decision

1. **The desktop shows one screen at a time.** There is no tab bar, no
   command that opens or closes a tab, and no Ctrl+T or Ctrl+W.
2. **A screen left holds where the person was:** what they chose, what
   they wrote and how far they scrolled. It is held by
   `lib/design/src/hooks/use-held.ts`, by account, organization, screen
   and what on it, so the web holds it the same way.
3. **It is held in memory alone,** never on disk or in a log. What was
   written is dropped as it is sent or thrown away, and all of it as the
   person signs out. Chosen files are not held, since the box that
   chose them comes back empty. An act on its way is held, so a screen
   come back to does not send it twice. A question to confirm is not
   held. A form that changes something already kept holds only the
   fields the person changed, so it saves nothing over what changed
   meanwhile.
4. **No screen is kept up for it.** A screen is taken down with the menu
   that showed it, so what the app holds does not grow with the screens
   visited.
5. **Tabs that divide one screen's views stay.**

This supersedes decision 4 of ADR-0261, decision 6 of ADR-0362 where it
keeps the tabs, decisions 5 and 6 of ADR-0264 where they are of tabs,
and the desktop tab of ADR-0398 decision 1.

## Consequences

- Two screens cannot be held open and gone between by one press; the
  menu is the way to each.
- Each screen says what it holds. A screen that does not forgets it when
  left. Chat and the Inbox take this up after this change.
- The new-tab entry of a page's menu in the web console stays: the
  browser has tabs of its own.

## Signs the decision was wrong

People ask to keep two screens open at once, or lose text they typed by
going to another menu.
