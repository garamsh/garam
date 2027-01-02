# ADR 0436: A Cowork template is a page whose sealed sheet says so, saved from any page a person reads and listed only where a new page is started

> Status: accepted; superseded in part by
> [ADR-0527](./0527-a-cowork-page-is-open-as-the-page-above-it-is-unless-it-has-a-scope-of-its-own-and-only-who-manages-a-narrowed-folder-opens-a-page-past-it.md)
> (decision 2's "any page the person reads" and decision 3's owners and
> admins reaching a template)
> Date: 2026-12-26

## Context

- A page's sheet holds `template`, the body a new child starts with. It
  exists only under that parent, a top page cannot be saved as one, and
  the person cannot say who else gets it.
- Titles, bodies and sheets are sealed. A column saying what a page is
  would be a new plaintext fact, and a table of templates would be a
  second place for bodies, history and access.
- Released desktop 0.1.4 reads and writes sheets and draws every page
  the tree answers.

## Decision

1. **A template is a Cowork page whose sheet says `asTemplate`.** It is
   sealed with the sheet, like the folder mark. No table and no column.
   A sheet written without it keeps it. No sheet write turns it on or
   off. The personal Cowork keeps the same field.
2. **It is saved from any page the person reads,** top pages and pages
   they cannot write among them. `createCoworkPage` takes
   `templateOf: <page>` and makes a top page with that page's title,
   body and property definitions (its children's and its own), and
   nothing else: no values, no assignee, no comments, no pages inside,
   no history, no views. A comment's mark in the body is left out. A
   file page, the bots' memory and the skills' page cannot be saved, and
   a folder saved is not marked a folder. In this release only a person
   saves a template; a bot's call is refused.
3. **It starts as its maker's.** It is narrowed to the maker, who
   manages it; owners and admins reach it as they reach every page.
   Who uses it is who it is shared with, by Share: the person, teams,
   the organization. A card says which of the three.
4. **It is a page of the list of templates alone.** The server leaves
   it and its lines out of the tree, page lists, recent, search, files
   and the bot's find tools, whether or not the client asks, so a
   released app does not show it either. It is read by its ID, listed
   by `listCoworkTemplates` to whoever may read it, and found in the
   trash. It holds no pages and is moved under none
   (400 `cowork.template`). Making, changing and deleting one sends no
   live notice and enters no list of changes that would show it in a
   released app's tree.
5. **Starting from one makes an ordinary page.** `createCoworkPage`
   takes `fromTemplate: <template>`, needs read on it, and writes its
   title, body and definitions without the mark, in one write. A line
   naming a file or a page shows to whoever may read that file or page,
   and no file is copied. A person named in the body is not told,
   neither on saving a template nor on starting from one.
6. **`sheet.template` stays.** Nothing is migrated. The one under a
   parent is still offered first under that parent, and a released app
   still writes it. "Save as template" no longer writes it.

## Rejected alternatives

- **A templates table or a plaintext kind.** A second store of sealed
  bodies with its own access, or a new fact in the clear.
- **Keeping templates as children of a hidden page.** Their access
  would follow that page instead of each one's own sharing.
- **Leaving them out only when the client asks.** 0.1.4 would draw
  every template as a page.

## Consequences

- Listing templates opens every page's sheet, as the tree does today.
- A person can save a narrowed page's words as a template and share
  it. They could already copy those words by hand.
- A maker manages a template although they manage no other page they
  make at the top.
- A server put back to an earlier release does not know the mark and
  draws templates as top pages, and a sheet it writes drops the mark.

## Signs the decision was wrong

- Listing templates is slow enough that the new-page screen waits.
- People look for a template in search or the tree and report it lost.
- Templates pile up that only their maker ever saw.
