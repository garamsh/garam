# ADR 0415: Cowork opens on what changed last, drawn once, and the server lists it with a bounded number of questions

> Status: accepted; adds to
> [ADR-0402](./0402-a-screen-the-desktop-and-the-web-both-have-is-drawn-once-in-lib-design-and-each-app-gives-it-a-port-and-its-words.md)
> Date: 2026-12-24

## Context

The web opened an organization's Cowork on its pages at the top, and the
desktop opened it on two cards of the person's schedules and to-dos. The
decided drawing opens it, and a person's own documents, on one screen:
those cards where there is something in them, and the pages that changed
last, each with the page above it, who changed it and when.

The desktop reads every page of a space, so it has those rows. The web
reads the children of one page at a time. A list of what changed last
across an organization must show no page its reader may not read, and
must not ask the policy service about every page to find a few.

## Decision

1. **The screen is `lib/design/src/cowork/home/`.** It takes its rows,
   its two cards, its words and how a row opens as props. Each app reads
   them its own way.
2. **A card with nothing in it is not drawn**, and with no page and
   nothing in either card the screen says one line and offers a new page.
3. **The platform lists what changed last** as `recent` on the list of
   Cowork's pages: no drawer, task, file under a page or page in the
   trash, at most 50.
4. **The title of the page above is answered only where the caller may
   read that page.** It is asked in one batch for the rows answered.
5. **The list asks about a bounded number of pages**, however many the
   organization holds. A caller who may read few of the latest is
   answered fewer rows rather than asked about every page.

## Consequences

- Someone who may read only old pages may find the list short or empty
  while their pages are still in the tree.
- The web's home no longer lists the pages at the top nor offers their
  menu; the tree beside it does both.

## Signs the decision was wrong

- People with a narrow reach open an empty home and take it that they
  have no page.
- A third place needs the latest pages and asks for more than 50.
