# ADR 0440: A folder opens as cards that draw what is in them on the screen that shows them

> Status: accepted
> Date: 2026-12-26

## Context

- ADR-0388 decision 5 opens a folder on the page's four views, its list
  first, and decision 8 gives a row a small picture the sender made.
- A person looking into a folder of files and pages tells them apart by
  what is in them, which a name and an icon do not show.

## Decision

1. **A folder opens as cards.** A card is what it holds, drawn, over its
   name and what it is. The list is the other way, chosen beside it, and
   the table, the board and the calendar stay under "Other views". This
   supersedes ADR-0388 decision 5's list as a new folder's first view;
   what a sheet stores is unchanged.
2. **Cards or a list is each person's, for each folder,** kept on their
   device. It is not written in the sheet.
3. **The kinds narrow the cards:** All, and of Page, Folder, Document,
   Picture and Web page those the folder holds. It is over the rows
   read, and no row is dragged while some are left out.
4. **A card reads what it draws when it comes on the screen,** six at
   once at most: a picture, a PDF's first page and count of pages, a web
   page from its isolated origin (ADR-0387), the first lines of a page.
   A file past 10 MiB, and any other kind, is its icon. The server
   makes and keeps no preview for it, sealed or not.
5. **Upload, New page and a place to drop files** stand on the folder
   itself, the buttons beside its title and the place after the last
   card.

## Rejected alternatives

- **Drawing from the small picture of ADR-0388 decision 8.** It is 160
  pixels a side, too small for a card, and only pictures have one.
- **Previews made by the server.** It would open files and keep what it
  drew from them.
- **The choice in the sheet.** One person's way of looking would change
  everyone's.

## Consequences

- Opening a folder of large pictures reads their bytes, six at a time.
- A page's card asks for its body, one request for each page seen.
- A console shows no page's words on a card until it passes a way to
  read them.

## Signs the decision was wrong

- A folder of a few hundred files is slow to look through.
- People switch to the list and stay there.
