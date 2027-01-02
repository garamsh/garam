# ADR 0439: A Cowork drawer is called a folder, a folder may be at any depth, and the top folders are the menu's sections

> Status: accepted; supersedes
> [ADR-0388](./0388-a-cowork-drawer-is-a-top-page-whose-sealed-sheet-says-so-it-opens-on-the-list-of-what-it-holds-and-a-file-under-a-page-is-no-row-of-the-tree.md)
> in part (the word "drawer"; the refusal of decision 1 under another
> page; decisions 2 and 3; the notice of a move that changes access in
> decision 9); decision 12 extended by
> [ADR-0527](./0527-a-cowork-page-is-open-as-the-page-above-it-is-unless-it-has-a-scope-of-its-own-and-only-who-manages-a-narrowed-folder-opens-a-page-past-it.md)
> Date: 2026-12-26

sauce decided both: the word, and the left menu.

## Context

- ADR-0388 named a top page whose sheet says `drawer` a drawer. People
  read it as a piece of furniture and did not know it holds pages.
- A released desktop, 0.1.4, and the bots on its PC send and read
  `drawer`. Pages already written hold it sealed.
- The deprecated node operations have a `drawer` of their own, a node
  type, which means something else and goes with them (ADR-0363).
- The left menu draws one tree. A person with many folders wants them as
  parts of the menu, in an order of their own.

## Decision

### The word and the names

1. **It is a folder:** "Folder" in English and "폴더" in Korean, on
   screens, in what a screen reader says, in help, in the descriptions a
   bot reads and in `garam`'s help and output, with a folder icon. Where
   a folder of the PC's own stands on the same screen, that one is "a
   folder on this PC".
2. **The page side's names follow.** `folder` in a page's sheet and in a
   new page's draft, `folders` in a page list, and the refusal
   `cowork.folder`. The names in code follow too.
3. **The old names are still taken and answered,** and `api/openapi.yaml`
   marks them deprecated (ADR-0327). A request that says both and
   differs is refused with 400 `cowork.folder`; one that says `drawer`
   alone is refused as `cowork.drawer`, the code its client words.
4. **A sealed sheet holds both.** It is read as `folder`, or `drawer`
   where `folder` is absent, and written with one value under both, so
   that a server put back to the release before, or a released app's
   write, keeps the mark. Nothing stored is rewritten for it: a sheet
   gets the new name when it is next written. The personal Cowork is the
   same.
5. **The node side keeps its names:** the node type `drawer`,
   `CoworkDrawer`, the `/nodes` operations, a bot's memory tools that
   are made of them, and the desktop's `document.Drawer`. Only the words
   a person or a bot reads there say folder.

### Folders at any depth

6. **A page marked a folder is one at any depth.** A page under another
   may be marked, and a folder holds folders. A file page, the bots'
   memory and what is under it, and the page of the skills neither become
   one nor hold one. A move under itself stays refused.
7. **Nothing is migrated.** A page that was marked and then moved under
   another, drawn as a page until now, is drawn as a folder. What it
   holds does not change.

### The left menu

8. **A folder at the top is a section of the menu.** In this order:
   recent, files, favorites, then each folder at the top with a heading
   row that folds and holds its `⋯` and `+`, then "Pages", the pages at
   the top that are no folder, with its own `+`, and last "New folder".
   The `+` above the menu goes. No "section" is stored or named.
9. **A folder's `+`** makes a page or a folder in it, or uploads files
   into it, and is not drawn for someone who may not make them there.
10. **The order, the folding and the hiding of the top folders are a
    person's own.** They are kept in that person's preferences on the
    server (`/v1/me/preferences`), per organization, as page IDs and no
    name, so the web and the desktop read one list; the personal
    Cowork's are kept on the PC. Favorites are not the place: the web
    keeps them for the whole organization and the desktop on one PC. An
    ID that is gone or out of reach is passed over. A folder nobody has
    placed stands in the organization's order, and a new one right above
    "Pages". Hidden folders are brought back from "Hidden folders" at the
    end of the menu; search and links open them as ever, and the menu
    shows where an open page is although its folder is hidden.
11. **Putting a folder into another, taking it out and moving a page are
    everyone's,** by the move there is and its checks. Undo stands after
    each.
12. **A move that changes who can see is confirmed before it is made.**
    The server answers whether a move would change that, without naming
    a folder the person may not see. This replaces the notice after the
    move of ADR-0388 decision 9.
13. **Dragging says which of the two it does:** a line between rows
    reorders, a folder lit under the pointer takes the page in. The `⋯`
    of a folder, the same as its context menu, holds Move up, Move down,
    Move…, Hide, Rename, Duplicate and Move to trash. Alt+Shift+arrow
    reorders from the keyboard and "Move…" picks the place, which
    replaces "Move in" and "Move out".

The names (1 to 5) and folders at any depth (6 and 7) are built in this
repository. Decisions 8 to 13 are not; garam-server's part of them is its
ADR-0429.

## Rejected alternatives

- **Renaming the stored field.** A server put back, or a released app,
  would drop the mark.
- **Rewriting every sealed sheet.** It opens every organization's pages
  for a word.
- **A record of sections.** A folder at the top already is one.
- **One order of top folders for everyone.** A person arranging their own
  menu would move everyone's.

## Consequences

- garam-server takes the same names and keeps both.
- The old names go in a later decision, no sooner than ADR-0327 allows
  and once no released client sends them.
- A web app built on `@garam/design` renames with it: the keys of its
  words, the port's `folder` and `setFolder`.

## Errata

- 2026-12-26: decision 10 says favorites are not the place for a
  person's menu, the web keeping them for the whole organization. sauce
  has since decided that favorites are each person's too, kept with the
  order in `/v1/me/preferences` (garam-server ADR-0429 decision 1 and
  3), starting from the organization's pins.
