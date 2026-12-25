# ADR 0415: Cowork opens on what changed last, drawn once, and the server lists it with a bounded number of questions

> Status: accepted; adds to
> [ADR-0402](./0402-a-screen-the-desktop-and-the-web-both-have-is-drawn-once-in-lib-design-and-each-app-gives-it-a-port-and-its-words.md)
> Date: 2026-12-24

Supersedes, in part,
[ADR-0390](./0390-the-coworks-column-holds-its-pins-and-pages-alone-and-the-rest-is-reached-from-the-row-the-palette-and-the-pages-command-menu.md)
(decision 1, the menu that folds out under the Cowork row, and in
decision 2 the home of schedules and to-dos) and
[ADR-0294](./0294-a-schedule-and-a-to-do-are-nodes-with-fixed-fields-a-bot-assigned-a-to-do-records-its-runs-on-it-and-each-cowork-home-lists-the-persons-own.md)
(the home listing the person's own).

## Context

The web opened an organization's Cowork on its pages at the top, and the
desktop opened it on two cards of the person's schedules and to-dos. The
owner's drawing of the Cowork opens it on one list, "Recent": the pages
and files that changed last under the day they changed, each with where
it is, who changed it and when. It draws no card, and it turns the menu
into the Cowork's own on entering it.

The desktop reads every page of a space, so it has those rows. The web
reads the children of one page at a time. A list of what changed last
across an organization must show no page its reader may not read, and
must not ask the policy service about every page to find a few.

## Decision

1. **The screen is `lib/design/src/cowork/home/`,** and a person's own
   documents open on the same rows. It takes its rows, its words and how
   a row opens as props. Each app reads them its own way. A day with no
   page is not named, and with no page the screen says one line. In the
   bar of a narrow screen a `+` makes a page. The rows are read again as
   the reader returns to the window, and the times said move on.
2. **Entering the Cowork turns the menu into its own**: an arrow back,
   its name and one `+` that makes a page; a search; Recent, files,
   favourites and the pages. A row's `+` and `⋯` show as it is pointed
   at, and on a phone as it is held.
3. **The screen draws no card and no button of its own.** The palette
   (Ctrl+K) lists the person's schedules and to-dos under those two
   names, each row opening its page. To-dos assigned as tasks are in the
   inbox as before.
4. **The trash stays where the menu was**: the `⋯` of the Cowork row in
   the upper menu, and the palette.
5. **The platform lists what changed last** as `recent` on the list of
   Cowork's pages: no drawer, task, file under a page that is no drawer
   or page in the trash, at most 50.
6. **The title of the page above is answered only where the caller may
   read that page.** It is asked in one batch for the rows answered.
7. **The list asks about a bounded number of pages**, however many the
   organization holds. A caller who may read few of the latest is
   answered fewer rows rather than asked about every page, and the
   answer says `partial`. A list so marked offers the way to find a
   page, at its end, or in place of saying there is none.

## Consequences

- Someone who may read only old pages may find the list short, or empty
  with a way to find a page, while their pages are still in the tree.
- Schedules and to-dos are seen together only by asking the palette for
  them.
- The web's home no longer lists the pages at the top nor offers their
  menu; the tree beside it does both.

## Signs the decision was wrong

- People with a narrow reach open an empty list and take it that they
  have no page.
- People look for their schedule on the Cowork and do not find it.
