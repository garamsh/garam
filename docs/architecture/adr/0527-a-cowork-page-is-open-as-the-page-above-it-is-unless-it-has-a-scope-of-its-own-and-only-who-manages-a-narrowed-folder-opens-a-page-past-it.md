# ADR 0527: A Cowork page is open as the page above it is unless it has a scope of its own, and only who manages a narrowed folder opens a page past it

> Status: accepted, not built; supersedes in part
> [ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)
> (decision 9's "Inheritance", "Sharing and publishing need manage" and
> "A move can change access"),
> [ADR-0436](./0436-a-cowork-template-is-a-page-whose-sealed-sheet-says-so-saved-from-any-page-a-person-reads-and-listed-only-where-a-page-is-started.md)
> (decision 2's "any page the person reads" and decision 3's "owners and
> admins reach it as they reach every page") and
> [ADR-0439](./0439-a-cowork-drawer-is-called-a-folder-a-folder-may-be-at-any-depth-and-the-top-folders-are-the-menus-sections.md)
> (decision 12, which a change of scope now takes too)
> Date: 2027-01-02

## Contents

- [Context](#context)
- [Decision](#decision)
- [What the screens say](#what-the-screens-say)
- [Rejected alternatives](#rejected-alternatives)
- [Consequences](#consequences)
- [Signs the decision was wrong](#signs-the-decision-was-wrong)

## Context

- A person who opens a page wants to know one thing of its sharing: who
  can see it. Today's Share answers with what was added to the page and
  a switch, and leaves the reader to put that together with every page
  above.
- People keep pages in folders and expect a folder's choice to hold for
  what they put in it.
- sauce decided (2027-01-02): a folder's scope is the default and a page
  can change its own, the button at the top of a page and a folder says
  the scope that holds, a new page follows its folder, and a folder's
  change takes the pages that follow it along and leaves those set
  apart.
- "Folder" below is any page with pages under it, marked one or not.
  garam-server's part is its ADR-0507.

## Decision

### Who a page is open to

1. **The nearest scope decides, alone.** A page has a scope of its own
   or follows the page above it. What holds for a page is its own scope,
   or that of the nearest page above that has one, or, where none has,
   everyone in the organization. Nothing farther up adds a reader or
   takes one away, and no role is put together from two scopes.
2. **There are three.**
   - `one`: a list with one person on it, who manages the page.
   - `listed`: a list of at most 50 people, bots and teams, each with a
     role of ADR-0363 decision 9. At least one person or team on it
     manages. A bot never manages. Only who is on the list reaches the
     page, and that holds the organization's owners and admins as it
     holds anyone.
   - `everyone`: the organization's members by `coworkDefaultRole`, its
     active bots, and beside them a list of who has another role.

   `one` is a list and not a kind of its own: adding somebody makes it
   `listed`.
3. **Setting a page's scope replaces what held for it.** Adding a person
   to a page that follows its folder gives the page a scope of its own,
   which is the folder's with that person. `follow` takes the page's own
   scope away. Pages, canvases and files take a scope. A chat room, a
   page in the trash, the bots' memory and what is under it, and the
   page of the skills take none; a page under the page of the skills
   does.
4. **A share is no longer made for one page without those under it.** A
   page under it that should differ takes a scope of its own. A
   `pageOnly` share made before stays until the page's scope is next
   set.

### Who may change it

5. **Who manages the page, or who made it.** Who made it is its author,
   or for a bot's page the member who answers for the bot, and they must
   still be able to read it. A bot changes no scope. A rule of the
   organization's own that refuses `document.manage` holds who made the
   page too. Everyone who can read the page can read its scope.
6. **A narrowed folder holds the pages in it.** A folder with a list
   holds who the list names and who is in a team it names; a team is
   held only by its own name, and everyone by no list. A folder set to
   everyone holds everyone. Where a change would let somebody read who
   could not before, the page's folders that have a scope are gone
   through from the nearest up, to the first that holds them. The caller
   must manage every listed folder passed on the way (403
   `cowork.folder_holds`). Narrowing asks for nothing more than decision
   5.
7. **The same holds for a move and a public link.** A move is judged
   from where the page was: whoever could read it in its new place, by
   its own scope or by the folders it then stands in, is gone through as
   in 6. So moving a page out of a narrowed folder to a wider one is the
   folder manager's, and a page that has a scope of its own is no way
   round it. A public link is open to anyone, whom no folder holds, so
   publishing takes the management of every listed folder above the
   page. Who may change the scope of a page that no such folder holds
   may publish it.
8. **A copy keeps what it copies.** A page duplicated names its source
   (`copyOf`), stands beside it and is open to the same people. A
   template is made to be given on, so saving one from a page in a
   narrowed folder is that folder's manager's. A person who reads a page
   can still write its words into another by hand, and nothing here
   pretends to prevent that.

### Being asked before it opens

9. **A change that opens a page is shown first.** The preview says how
   many people and bots could then read what they cannot now, how many
   pages, and how many stay as they are for having a scope of their own.
   The change names that preview's stamp, and the server works out the
   answer again when it makes the change: with no stamp it is refused
   (409 `cowork.unconfirmed`), and so is one whose stamp no longer holds
   (409 `cowork.scope_changed`, for a move `cowork.move_changed`). A
   change over another person's newer one is refused the same way.
   Narrowing asks nothing. The counts leave out every page the caller
   cannot read and do not say that there is one.

### Where else a page is met

10. **The trash and people who leave.**
    - A page restored to its place has what it had: its own scope, or
      that of the folder it follows. Where its folder is itself in the
      trash the page comes back at the top with a scope of its own, the
      one that held for it, and where a narrowed folder held it only the
      folder's manager restores it.
    - Where somebody who leaves the organization was the last to manage
      a page's list, the page goes to who manages the nearest narrowed
      folder above it, and where there is none to the owner who has been
      one longest. No list is left without a manager by it.
11. **Two lists say what would be refused, and no more.** The people,
    bots and teams that can be added, and the places a page can be moved
    to, mark what decision 6 would refuse the caller. A folder the
    caller cannot read is not in the list of places. Where the page is
    in a folder the caller cannot read, the answer is the same whatever
    that folder holds: everyone who does not read the page is marked,
    and so is every place.
12. **A page is found where its folder is not.** A page open to somebody
    who cannot read the folder it is in is answered with `apart` and
    without `parent`. The apps list it under "Shared with you" and say
    neither the folder's name nor that there is one. A page's path, the
    answers of decision 9 and the scope itself do the same.
13. **Everything that shows a page asks the same scope:** search,
    backlinks, lists, notices, the public link, an open page's stream, a
    bot's tools and a task's line, whose name shows to who may read the
    page and to nobody else. A person who loses a page that is open
    stops receiving it. A public link ends where a change takes the page
    from somebody, and so do the links of the pages that follow it; a
    page set apart keeps its own.
14. **A page for one person is still the organization's.** An owner who
    downloads the organization's data gets every page of it, and
    decision 10 says who gets the pages of somebody who leaves. The
    window says so in those words where a page is open to its maker
    alone. "Not even owners and admins can see it" is said of a person's
    own My documents and of nothing else.

### Pages already there

15. **No page opens by itself.** A page that was narrowed keeps its list
    as a scope of its own, and so does a page open to everyone that
    somebody was added to with more than everyone's role. Any other
    follows. The list of a narrowed page within a narrowed one becomes
    those whom both let read it, each by the lesser role.
16. **A rule the organization wrote that names a page** holds for that
    page and the pages that follow it. A page under it is refused a
    scope of its own (409 `cowork.page_rule`), because its scope would
    take the page out of the rule.

### The API

17. `getCoworkPageScope`, `setCoworkPageScope`,
    `previewCoworkPageScope`, `listCoworkPageScopeRecipients` and
    `listCoworkPageMovePlaces` carry the above, and `CoworkPage.access`
    has the label a button or a mark shows. `getCoworkSharing` and
    `setCoworkShares` are deprecated and answer for at least ninety days
    (ADR-0327): a set is made by the rules here, and one that would open
    a page is refused, since it cannot name a preview.

## What the screens say

- The button at the top right of a page and a folder is the scope: "Only
  me", "3 people", "Everyone at Seum", a team's name where the list is
  one team, "Selected people" where it cannot be counted, and "Anyone
  with the link" while there is a public link. It is drawn for who may
  not change the scope too; the window then shows the choices and none
  can be pressed.
- The window says what decides: "Follows the Hiring folder.", or "Set
  for this page alone. Same as the folder", whose second half is the way
  back. A folder's says "Pages in it change too. Pages set on their own
  stay as they are." Where the caller cannot open the page wider it adds
  "Only who manages the folder can open it to more people."
- A list marks a page only where its scope differs from that of the
  folder the list is of, and at the top only where it is narrower than
  everyone.
- Opening a page asks, with the counts of decision 9 and a button that
  says what it does ("Show to everyone at Seum"). A move that opens it
  asks "More people will be able to see it".

## Rejected alternatives

- **Scopes that add up along the way.** A page would be open to whoever
  any page above names, and no button could say it in one line.
- **A folder's list as a limit on what is in it.** A page could not be
  given to one person from outside its folder, which is the ordinary
  case, and a folder narrowed later would silently cut people off pages
  that were given to them.
- **A folder's change that resets every page in it.** A page set to one
  person would open with its folder.
- **Only managers change a scope.** A person could not narrow the page
  they have just written.
- **Letting who made a page open it past a narrowed folder.** The folder
  would promise its manager something any writer in it could undo.
- **Asking at every change.** People stop reading a question asked
  before each narrowing, and the one that matters is then passed over.
- **Saying that the folder cannot be read.** "In a folder you cannot
  see" tells of the folder.

## Consequences

- Who made a page can put it on a public link, where no narrowed folder
  holds it, which took the management of the page before.
- Narrowing a folder leaves the pages set apart open as they were. The
  window counts those the caller can read.
- A page's list can name somebody its folder does not, put there by the
  folder's manager. Narrowing the folder later does not take them off.
- The folder's manager may be unable to read a page in it that its maker
  narrowed.
- garam-server serves none of this until it pins the revision that
  carries the specification and has moved its pages (its ADR-0507).

## Signs the decision was wrong

- People give a page to one person and are surprised that the folder's
  later changes no longer reach it.
- Folders fill with pages set apart, so that a folder's scope says
  little about what is in it.
- People ask their folder's manager to open pages so often that the
  manager is made of everyone.
