# ADR 0409: A Cowork page has properties of its own beside those its parent gives, kept in its sealed sheet

> Status: accepted; superseded in part by
> [ADR-0410](./0410-a-cowork-sheets-views-do-not-change-what-its-page-is-and-a-to-do-or-a-schedule-is-never-marked-a-drawer.md)
> (decision 7's rule that views make a page a drawer where a node type
> is read off its sheet; the rest stands); adds to
> [ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)
> Date: 2026-12-23

This is the whole decision, garam-server's part included; its own change
builds its side.

## Context

A page's sheet says what its children have (garam-server ADR-0356 decision 2), and a
page's values name a built-in property or one its parent defines. A page
at the top has no parent, so a person can give it none of their own
kinds. Giving it one through its own sheet's `properties` would give it
to its children and not to itself.

## Decision

1. **A sheet holds `ownProperties`** beside `properties`: definitions of
   the page itself, which its children do not take. It lives in the
   page's sealed sheet, so it is written by whoever may write the page,
   versioned with it, and needs no table.
2. **A definition of a page's own follows the rules of a child's**: the
   same kinds, at most 30, a property keeps its ID and its kind.
3. **A write that leaves `ownProperties` out keeps them**, and an empty
   list takes them away. A sheet written before the field reads as
   having none.
4. **A page's values name a built-in property, one its parent defines or
   one of its own.** Where both define one ID the parent's holds.
5. **Own definitions and their values go where the page goes**: moved
   under a page, they are kept and shown after the parent's. A version
   put back and a copy of the page carry both.
6. **A screen adds a property to the page's own only where the page has
   no parent**; under a parent it adds to the parent's, as before. A
   page's sheet is always answered with `ownProperties`, empty where it
   has none, and a screen offers a page at the top none where the answer
   leaves it out.
7. **A sheet made for properties of the page's own does not make it a
   drawer** where a page's node type is read off its sheet. The page is
   marked so when its first sheet is that, and the mark goes once the
   sheet gives the pages under it fields, views, a template or the drawer
   mark. It is never read off what a sheet holds, so a drawer with no
   field stays one.

## Rationale

A second list in the sheet the page already seals keeps one place to
check, version and copy. Reusing `properties` would mix what a page has
with what it gives. A table of definitions would hold in the clear what
the sheet holds sealed.

## Consequences

- garam-server checks a page's values against both lists wherever it
  checks or fits them, once it pins the revision that carries the field.
  Until then it keeps no `ownProperties`,
  and no property is offered to a page at the top there.
