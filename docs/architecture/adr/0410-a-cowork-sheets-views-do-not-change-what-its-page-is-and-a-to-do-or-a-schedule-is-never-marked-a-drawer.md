# ADR 0410: A Cowork sheet's views do not change what its page is, and a to-do or a schedule is never marked a drawer

> Status: accepted; supersedes in part
> [ADR-0409](./0409-a-cowork-page-has-properties-of-its-own-beside-those-its-parent-gives-kept-in-its-sealed-sheet.md)
> (decision 7's rule that a sheet's views make its page a drawer where
> a node type is read off the sheet; the rest of the decision stands)
> Date: 2026-12-23

This is the whole decision, garam-server's part included; its own change
builds its side.

## Context

Where a node type is read off a page's sheet, a sheet makes the page a
drawer unless it was made for something that says nothing of the pages
under it. ADR-0409 counted a page's views as saying something of them.
Choosing a list, a table or a board writes the views into the sheet, so
a to-do with a step under it stopped being a to-do by being looked at
another way. A page marked a drawer and turned back stayed one, and a
to-do marked a drawer left the task lists for good.

## Decision

1. **A sheet's views do not change what its page is.** A first sheet
   that gives the pages under it no field, names no template and carries
   no drawer mark does not make the page a drawer, whatever views it
   holds, and it stays so until it does one of the three.
2. **Taking a drawer's mark away turns the page back** where its sheet
   gives no field and names no template.
3. **A drawer made as a drawer stays one.** One made through the node
   operations with no field is a drawer still after its views are
   written, as is any sheet that already made its page one.
4. **A to-do or a schedule is never marked a drawer**: a page with an
   assignee, a status, someone accountable or a time. A screen offers no
   such mark on it, and the store refuses the write. A page already
   marked keeps its mark.
5. **A page in the trash is turned neither way.**

## Rationale

What a page is decides which lists it stands in, so only a choice about
the pages under it may change that. A view is a way of looking, which
someone makes without meaning anything about the page.

## Consequences

- garam-server builds its side once it pins the revision that carries
  the rule.
- A page an earlier write made a drawer by its views alone stays one.
