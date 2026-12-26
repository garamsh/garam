# ADR 0388: A Cowork drawer is a top page whose sealed sheet says so, it opens on the list of what it holds, and a file under a page is no row of the tree

> Status: accepted; superseded in part by
> [ADR-0439](./0439-a-cowork-drawer-is-called-a-folder-a-folder-may-be-at-any-depth-and-the-top-folders-are-the-menus-sections.md);
> supersedes
> [ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)
> in part (decision 9, Undo after every move that changes access) and
> extends it (decision 8, how a page is made and its views);
> supersedes
> [ADR-0387](./0387-a-cowork-page-keeps-a-file-of-any-kind-sent-in-parts-one-registry-of-renderers-shows-it-and-what-runs-code-is-shown-from-another-origin.md)
> in part (decision 1, the link line of a file dropped on a drawer) and
> extends it (decisions 2, 3 and 5)
> Date: 2026-12-22

sauce asked for drawers: places a person makes and tells apart, which
hold pages and files. This is the whole decision, garam-server's part
included; its own ADR records what it builds of it.

## Context

- **Everything is a page.** ADR-0363 has one "New page" and no choice of
  a type. A page's children are its list, table, board and calendar, and
  a page takes the access of the page above it.
- **"Drawer" already names something else.** The deprecated node
  operations answer a page as a `drawer` wherever a sheet was ever
  written on it
  ([ADR-0300](./0300-documents-become-cowork-pages-canvases-and-drawers-keeping-their-ids-and-history-and-the-documents-screens-go.md),
  garam-server's `legacyType`, the desktop's `typeOf`). Adding one
  property to a page makes it one, so it does not say what a person
  meant.
- **A page's sheet is sealed**, is part of each version, and is kept in
  one shape by the platform and by the PC (`lib/cowork`). The tree is
  read by opening each page's title and sheet.
- **The tree holds files.** `getCoworkPageTree` answers at most 2,000
  pages, files among them, so a drawer of photographs would fill it.
- **Whoever makes a page does not manage it.** A page made at the top
  has no access of its own. A member holds the organization's default
  role there, `edit` at most, and `manage` belongs to owners and admins.
  A move that raises anybody's role is refused to whoever does not
  manage the page (`cowork.move_gains`, garam-server's ADR 0373).

## Decision

1. **A drawer is a top page of kind `page` whose sheet says `drawer`.**
   - **The mark is a field of the sheet,** sealed with it. There is no
     column, no kind and no table for it. The personal Cowork keeps it
     in the same field of the same type, sealed under the PC's key.
   - `createCoworkPage` takes `drawer` and makes the page and its mark
     in one write. `changeCoworkPageSheet` sets and clears it on a page
     that stands. Making a standing page a drawer adds a `list` view as
     its first where its sheet has none. Both ask what they ask today:
     `document.write` on the organization, or on the page.
   - **A sheet written without the field leaves the mark as it is,** so
     a released desktop that does not know it cannot clear it. `false`
     clears it.
   - The mark is one entry of the sheet to a version, a revert and
     `takeBackCoworkPageChanges`.
   - Turning it on is refused with 400 `cowork.drawer` for a page under
     another, for another kind, and for the page that holds the bots'
     memory. A page that has it keeps it wherever it is moved.
   - **An old `drawer` node is not a drawer.** It stays the page it
     became, unmarked, since nothing tells the ones a person meant from
     a page given a property. The person marks theirs. The node
     operations go on answering `drawer` as they do until their sunset,
     and a marked page is one there too, having a sheet.
2. **A drawer is at the top alone.** Inside one, pages hold pages at any
   depth, as everywhere.
   - A drawer moved under a page keeps its mark and is drawn as a page
     there. Moved back to the top it is a drawer again, so taking the
     move back needs nothing more. The notice of the move says so.
   - **In the tree, drawers and pages at the top stand in one order,**
     the one people drag them into. A drawer has a drawer's icon and is
     otherwise a row like any: it folds, opens, takes a page dropped on
     it and has a `+`.
3. **A drawer is made by one button beside the tree's heading,** shown
   on hover and focus and always on a touch screen. It makes the drawer
   and puts the caret in its title.
   - A top page's `⋯` in the tree has "Make it a drawer", and a drawer's
     "Make it a page". The palette runs both, which is the path always
     in sight. The page's own `⋯` is at its seven entries and gains
     none.
   - Neither changes what is inside, nor who reaches it.
4. **A file under a page is no row of the tree.**
   - `getCoworkPageTree` and `listCoworkPages` take `withoutFiles`,
     which leaves out each file under a page and what is under it, as
     `withoutTasks` does for tasks. The bound of 2,000 counts what is
     left. A file at the top has no page to be found in and stays a row.
   - An open page reads its own children and not the tree's.
   - A page that is no drawer lists below its text only the files no
     line of its body names, so a picture dropped in the text is not
     shown twice, and one whose line was deleted is still found.
5. **A drawer opens on what it holds.** It is the same page screen.
   - Under the title stand the drawer's own words, then the list. A
     drawer made as one has no words: one faint line offers to write
     some, and a reader sees none, so the list comes first. A page with
     words that is made a drawer keeps them where they were.
   - **The views are the page's four,** and `list` becomes a layout a
     sheet holds. The sorts by `.changed`, `.size` and `.type`
     (decision 7) are for looking only and no sheet stores one. A new
     drawer opens on its list. A row shows an icon or a small picture,
     the title, up to three values, and for a file its size.
   - **An empty drawer says "Empty drawer"** in one line. "New page" and
     "Add files" end the list whether or not it is empty; the second
     opens the file chooser, for whoever does not drag.
   - A row's `⋯` holds "Move…", "Download" for a file, and "Move to
     trash". Since a file has no row in the tree, "Move…" is how it goes
     to another drawer.
6. **Files dropped anywhere on a drawer, or on its row in the tree,
   become its last children,** one page each, in the order they were
   dropped. No line is written in its words: on a drawer this
   supersedes ADR-0387 decision 1's link line for a dropped file.
   - Three are sent at once and the rest wait in line. Each has a row
     with its progress, Cancel and Try again. One that fails stops no
     other.
   - A folder is not taken, and one line says so. Two of one name are
     both kept.
7. **The server orders a drawer in memory, after opening it.** A name, a
   file's type and every value are sealed, so no SQL orders or finds by
   them. Size, time and place are in plaintext and take the same path,
   so that a cursor means one thing.
   - A sort may name three facts of a page beside its properties:
     `.changed`, `.size` and `.type`. No property's ID holds a dot. They
     are read alone: a filter and a write that name one are refused.
   - The list offers Order, Name, Changed, Type and Size. The choice is
     the person's, kept on their device, and is not written in the
     sheet. Rows are dragged only under Order.
   - 200 rows are read at a time, and the next as the person asks. A
     page holds at most 5,000 children, a drawer too, which is past the
     2,000 a revert with the pages under it takes (decision 11).
   - **Finding inside a drawer** is the palette narrowed to it, over
     `searchCoworkPages` with `under`. It finds titles and words of
     pages, and of a file its name alone. `under` reads what is below a
     page from its parent IDs and not from the tree's first 2,000.
8. **A small picture is made by whoever sends the file.**
   - An entry of the renderers' registry may say how it draws one.
     Pictures do so first. The client draws at most 160 pixels a side as
     a JPEG of at most 32 KiB, which holds none of the photograph's own
     metadata, and sends it with `finishCoworkUpload`.
   - The server checks that it is a JPEG of that size and keeps it with
     the file. The column it is kept in, its sealing, and that it counts
     toward the organization's room for files, not a page's bytes, are
     decided by garam-server's ADR for the drawers bundle.
     `getCoworkFile` answers it with `small`, under the same check and
     headers. `CoworkFile` says whether there is one. The personal
     Cowork keeps it sealed in a file beside the pieces.
   - A file sent without one, a bot's among them, has its icon. The
     server opens no picture to make one.
9. **A drawer is where access is set, and starts with none of its own.**
   - A new drawer takes the organization's default role, as a page at
     the top does. So moving a top page into it changes nobody's access,
     needs nobody's leave and says nothing.
   - Share on a drawer is Share on a page. What it gives or narrows
     reaches everything inside.
   - **A move that changes who may reach a page says so after it,**
     naming the place whose access it now follows. Undo is offered to
     whoever manages the page. To anyone else, for whom the way back may
     be refused, the line says that a manager can move it back. This
     holds for the tree and for "Move…", in the console and the desktop.
     A refused move says that it would give someone more than they have.
     The answer of a move says whether access changed and which page the
     moved one now follows, without that page's name for someone who may
     not see it.
   - **A drawer a person may not read is not there:** no row, no count
     and no name, and its address answers 404 as an unknown one does. A
     page in it cannot be shared past it, since a narrowed page above
     caps what is given below. A page that a bot may read under one that
     it may not is found by search or by a link, and not in the tree.
10. **A bot works in drawers with the tools it has.**
    - `find_in_cowork` and `read_node` say which pages are drawers and
      list a drawer's files with their type and size. `create_page` and
      `add_cowork_file` put things in one, under `document.write` and
      the limits ADR-0387 decision 9 has.
    - `create_page` takes `drawer`, at the top alone, for a bot that is
      asked to make one. No tool turns a standing page into a drawer or
      back.
    - A bot told no place puts a file under the page it works on, not in
      a drawer it picks.
    - A bot's home and its memory are under the reserved page of the
      bots' memory. They are never drawers, and no drawer holds them.
    - Nothing put in a drawer wakes a bot.
11. **The rest is a page's.**
    - **Trash.** A drawer goes to the trash with what it holds, and
      comes back whole from the notice's Undo or from the trash. A
      drawer that holds a narrowed page the person may not delete is
      refused. The room of its files comes back seven days after it is
      deleted for good.
    - **Versions.** A revert brings the mark back with the rest of the
      sheet. "With the pages under it" does what it does on any page,
      and takes at most 2,000 pages (`MaxRevertPages`): a drawer past
      that is refused, and the refusal is shown. The limit is not
      raised.
    - **Duplicate.** A copy of a drawer has the mark and the sheet, and
      none of the pages in it. A file page does not offer Duplicate yet.
    - **A public link, a shared personal page and an export carry the
      drawer's own words** and neither the names nor the contents of
      what it holds. The window for each says so in one line.

## Rejected alternatives

- **A plaintext column.** The server would need it to order or to refuse
  without opening a page, and it does neither: a sheet's write and the
  tree open the sheet anyway. It would cost a migration, a second place
  on the PC and a second rule for versions.
- **A kind `drawer`.** It brings back a type chosen when a page is made,
  and a page could not become one.
- **Every page with children is a drawer.** A person could not make an
  empty one, nor say which pages are places.
- **Drawers inside drawers.** Pages in pages already nest. A second
  thing that nests would have to say how the two differ.
- **Drawers above pages in the tree, in a section of their own.** One
  more heading, and an order nobody chose.
- **The maker manages a new drawer.** A member's own top pages could
  then not go into it: they hold `edit` on them, the move would raise
  them to `manage`, and it is refused.
- **Asking before a move that cannot be taken back.** One more window
  for a move that destroys nothing.
- **The server makes small pictures.** It would parse hostile files,
  which ADR-0387 keeps out of it.
- **Drawing a row's picture from the whole file.** A list of a hundred
  photographs would read hundreds of megabytes.
- **A wall of large pictures as a fifth view.** The list with small
  pictures comes first.

## Consequences

- The mark needs no migration. Keeping the small picture needs one in
  garam-server, which its ADR for the drawers bundle decides.
- A server of the release before drops the mark from a sheet it writes.
  After going back to it, a drawer whose sheet was changed is a page
  until someone marks it again.
- A list every person sees can be a page's default view, which a sheet
  could not say before.
- `queryCoworkView` opens up to 5,000 pages for one screen of a full
  drawer, as it does for any page.
- A page with files costs one more read when it is opened.
- `api/openapi.yaml` gains a field on the sheet and the draft, a layout,
  three sort names, a query parameter on two operations, the access a
  move's answer reports, and the small picture.

## Not decided

- **Whether a member may narrow a drawer they made.** Today they ask an
  owner or an admin, as for every page. It is sauce's to say, and it is
  a rule for pages and not for drawers alone.
- **A download of a whole drawer, and a public link that shows what is
  inside.** Neither is built.

## Signs the decision was wrong

- People make a page at the top and ask why it is not a drawer, or fill
  drawers with one page each.
- People look for a file in the tree.
- People ask for a drawer in a drawer after using pages inside one.
- A drawer reaches 5,000 children, or its list takes over 300 ms at the
  95th percentile.
- Members ask an owner to narrow a drawer often enough to be noticed.
- Most rows of photographs have icons, because bots or older clients
  sent them.
- Someone publishes a drawer expecting its contents to be there.
