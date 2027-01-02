# ADR 0363: Cowork pages are served by a page family of operations beside the deprecated node one, and lib/cowork holds the kinds, checks and view rules

> Status: accepted; superseded in part by
> [ADR-0379](./0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md)
> (decision 8's one conversation beside every page, and decision 9's
> "A page's conversation follows the page"), by
> [ADR-0388](./0388-a-cowork-drawer-is-a-top-page-whose-sealed-sheet-says-so-it-opens-on-the-list-of-what-it-holds-and-a-file-under-a-page-is-no-row-of-the-tree.md)
> (decision 9's Undo after every move that changes who can see a page) and by
> [ADR-0527](./0527-a-cowork-page-is-open-as-the-page-above-it-is-unless-it-has-a-scope-of-its-own-and-only-who-manages-a-narrowed-folder-opens-a-page-past-it.md)
> (decision 9's "Inheritance", "Sharing and publishing need manage" and
> "A move can change access")
> Date: 2026-12-21

Drafted for bundle 1 of garam-server's ADR 0356 (garam-server#119):
the API specification and `lib/cowork`. The number is the
PM's reservation.

## Context

- **What garam-server proposes.** Its ADR 0356 makes every Cowork
  node a page under a parent ID, with no depth limit and no path. A
  page's sheet defines its children's properties beside seven built-in
  ones, and a value is kept on the child by property ID. A view is a
  table, a board or a calendar of a page's children, which the server
  filters and sorts in memory after opening them. Its decision 12
  asks garam first for the page, property, sheet, view and agenda
  shapes, `queryCoworkView` and `lib/cowork`, which the platform then
  takes by pinned version.
- **The node shapes are everywhere.** Twenty-four operations of
  `api/openapi.yaml` take or answer a `CoworkNode`, which names a
  path, one of seven types and a drawer, schedule or to-do. The
  desktop app and the CLI build against `lib/platform-sdk-go` through
  a `replace` in this repository, and the desktop calls those
  operations in 31 places. Removing or reshaping them here breaks
  both builds before the desktop moves (bundle 4).
- **A `/v1` caller is not broken in place.**
  [ADR-0327](./0327-the-browser-api-is-served-under-v1-answers-a-refusal-as-an-rfc-9457-problem-and-keeps-a-deprecated-path-answering-ninety-days.md)
  makes a breaking change a new path. The old path is marked
  deprecated, and it answers for at least ninety days with
  `Deprecation` and `Sunset`.
- **The agenda is read by opening pages.** sauce decided that every
  document is sealed with its properties inside the seal, so
  garam-server's ADR 0356 keeps no plaintext index: 받은 일 and 내
  일정 open the pages the caller may read and filter in the server's
  memory. The server filters and orders those lists and a client does
  not.
- **A personal Cowork keeps its own copy of the rules.**
  [ADR-0290](./0290-a-personal-space-keeps-its-cowork-on-this-pc-as-markdown-node-files-in-the-organization-node-format.md)
  copied the platform's field checks into `garam-desktop`, because
  the platform's `internal/` cannot be imported. A view that filters
  differently on the PC and on the platform is the same view answering
  two ways.

- **Writing a page was still awkward.** The owner's word on the
  Cowork of ADR-0291 was that it asks too much before anything is
  written: a type to pick, a form to fill, a mode to enter. A
  prototype (`proto/cowork-writing`, a static web app on
  `lib/design`) was built to try the other way, and checked twice
  against general interface criteria.
- **Access had seven gaps between the documents.** garam-server's
  ADR 0356 decision 9 maps a share to `document.read`, the new
  `document.comment` and `document.write`, and garam#3186 puts every
  decision in one IAM, per drawer and per document. Neither says
  what a chat room's membership is beside a share, which roles a
  share names, how a team counts, how a page narrows what it
  inherits, how a client learns its own role, what sharing itself
  requires, or what a move does to access.

## Decision

1. **The page model is a family of operations of its own,** under
   `/v1/orgs/{org}/cowork/pages` and beside it, with `CoworkPage*`
   shapes:
   - `listCoworkPages` (a page's children, or with `trashed` the
     trash), `createCoworkPage`, `getCoworkPage`, `changeCoworkPage`
     (title and body over a version), `trashCoworkPage`,
     `restoreCoworkPage` and `moveCoworkPage` (a parent and the
     sibling it follows);
   - `setCoworkPageProperties`, which sets and clears values over the
     latest version, and `changeCoworkPageSheet`, which replaces a
     sheet over a version;
   - `queryCoworkView` (decision 5) and the two agenda lists
     (decision 6);
   - `listCoworkPageBlocks`, a page's blocks with their IDs at a
     version, `editCoworkPage`, the one edit operation for bots,
     `nameCoworkPageVersion`, which names a version,
     `revertCoworkPage`, which takes a page or a page and the pages
     under it back to a version or a moment, and
     `takeBackCoworkPageChanges`, which takes back one principal's
     changes since a version (decision 10);
   - `coworkDefaultRole` on `Organization` and `OrganizationPatch`,
     the role a member holds where no page says otherwise (decision
     9);
   - one counterpart for each node operation whose shapes change:
     `listCoworkPageVersions`, `getCoworkPageVersion`,
     `pushCoworkPageLive`, `putCoworkPageFile`,
     `listCoworkPageBacklinks`, `startCoworkPageMeeting`,
     `addCoworkPageActionItem`, `searchCoworkPages`,
     `getCoworkPageTree`, `listPinnedCoworkPages`,
     `listCoworkMemoryPages`, `rememberCoworkPage`,
     `getCoworkMemoryPage`, `changeCoworkMemoryPage` and
     `recordCoworkPageRun`.
2. **The node family stays, deprecated.** The 24 operations that take
   or answer a node shape are marked `deprecated: true`, and each
   description names the page operation that replaces it. So are the
   22 shapes they use: `CoworkNode`, `CoworkNodeList`,
   `CoworkNodeDraft`, `CoworkNodeChange`, `CoworkNodeMove`,
   `CoworkNodeType`, `CoworkNodeVersion`, `CoworkNodeVersionList`,
   `CoworkLivePush`, `CoworkProperties`, `CoworkDrawer`,
   `CoworkField`, `CoworkFieldKind`, `CoworkView`, `CoworkSchedule`,
   `CoworkTodo`, `CoworkTodoDraft`, `CoworkTodoStatus`,
   `CoworkTodoRun`, `CoworkTodoRunReport`, `CoworkMeetingDraft` and
   `CoworkActionItem`. Removing them is left to others:
   - **garam-server bundle 2a** serves the page family, answers each
     deprecated operation with ADR-0327's headers from the revision
     that pins this one, and keeps answering it over the reshaped
     model for ninety days after the reshape, its sunset, because the
     first released desktop calls it;
   - **garam bundle 4 (the desktop)** moves every desktop caller to
     the page family;
   - **the garam pull request after both, at the sunset,** deletes the
     deprecated operations and shapes from `api/openapi.yaml` and
     regenerates the SDKs and the CLI commands.
3. **An operation that names a node by ID alone and carries no node
   shape is not replaced.** It keeps its path and takes a page's ID as
   `{node}`, since a page keeps its node's ID: `joinCoworkLive`,
   `catchUpCoworkLive`, `streamCoworkLive`, `purgeCoworkNode`,
   `getCoworkFile`, `pinCoworkNode`, `unpinCoworkNode`, the room's
   operations, `endCoworkMeeting`, the sharing, publication, comment,
   export and bot-read operations, `forgetCoworkMemory` and
   `getCoworkUsage`.
4. **A value travels in the form its kind gives it.** `CoworkPage`
   carries `properties` (values by property ID) and `sheet`.
   - **Forms.** A text is a string, a person a GRN, people a list of
     GRNs, a status one of `planned`, `doing`, `waiting`, `review`
     (waiting on a person) and `done`, a
     select an option's ID and a relation a page's ID. A number and a
     checkbox are JSON's own. A date is `{start, end}`, each a
     `YYYY-MM-DD` day or an RFC 3339 time.
   - **IDs.** A property and an option have IDs that never change. A
     definition a sheet change sends without an ID is given one, and
     a change of a property's kind is refused (`cowork.kind_changed`).
   - **The title** is a field of the page, not a value. A filter and a
     sort still name it as `title`.
5. **`queryCoworkView` filters, sorts and groups on the server.** It
   reads one view of a page's sheet.
   - **Overrides.** A query may send a filter and a sort to use in
     place of the view's without saving them.
   - **Reading.** It names the time zone a day is read in, and a
     person condition may name `me`.
   - **Board.** A board answers its rows column after column, with
     each column's size.
   - **Calendar.** A calendar names a span of at most 92 days.
   - **Pages and cursor.** Rows come 200 at a time, and the cursor
     reads on after the last row answered even where that row has
     changed or gone.
6. **The agenda lists say what they answer and not how it is found.**
   `listMyAssignedCoworkPages` answers the pages whose `assignee` or
   `accountable` is the caller and that are not done.
   `listMyScheduledCoworkPages` answers the pages whose `when` meets a
   span and that name the caller as attendee or assignee. Each entry
   carries the roles by which the page names the caller. The server
   filters and orders both, after opening the pages the caller may
   read, and nothing in the specification names an index.
7. **`lib/cowork` is a library module of its own,**
   `github.com/garamsh/garam/lib/cowork`, which the platform takes by
   version and the desktop's personal store by `replace`.
   - **What it holds.** The property kinds, the check of a value of
     each, a page's sheet and its check, the built-in properties, a
     view's check, the filter, sort, grouping, calendar span and
     cursor `queryCoworkView` answers by, and the four roles of
     decision 9 with the action each adds.
   - **New kinds.** The kinds are a table. A new kind, by an ADR as
     ADR 0356 decision 3 has it, is one entry with its parse, its
     operators and, where it orders, its comparison.
   - **The first build** holds the kinds the mockup shows (status,
     person, people, date and select), and text, number and checkbox,
     which drawers already hold. `relation` exists for the built-in
     `room` alone, and no sheet defines it.

8. **A page is written where it is read, and made before it is
   anything.** The desktop's Cowork, and the console's where it
   follows it, write a page this way.
   - **One way to make.** "New page" makes a blank page and puts the
     caret in its title; nothing asks for a type first. A page is an
     item by having values, and a collection by having children. A
     blank page offers at most four templates in one faint line, gone
     at its first character; any page can be saved as a template. A
     chat room is made in Chat, a file by dropping it on a page and a
     canvas by `/` in a page.
   - **Always editable.** A page opens ready to write, with no view
     mode and no Save. What a person may not change shows read-only,
     labelled with their role. Every change is saved as it is made
     and the save state, a failed save and a lost connection are
     always shown. Ctrl+Z takes back the person's own latest change to
     the page shown, never a bot's or another page's; a bot's task goes
     back by the version named before it, and the page's versions
     (decision 1) bring any earlier state back. A version picked in
     the history shows the page behind it as that version, read-only,
     until the person goes back. Concurrent
     writers meet in the live document of garam-server's ADR 0338,
     so no page is locked.
   - **A character being composed is left alone.** Between the
     start and the end of a composition (Hangul, kana, pinyin) the
     client changes nothing on the screen: the line's words reach the
     page's store, the live document, the save state, the commands
     and marks that follow the caret, and a bot's cursor only when
     the character is finished, in one redraw. An empty line's
     placeholder is read off the line itself, so it goes with the
     first stroke.
   - **Commands where the caret is.** `/` on a line inserts blocks,
     a view of the children, a link, a page inside and a bot's task.
     Selected words take marks. Ctrl+K finds, goes to and makes
     pages, and runs every command with its key.
   - **What is hidden.** A control may wait for a pointer only where
     another path that is always visible does the same. It shows on
     focus and, where nothing hovers, always, at a 44-pixel target. A
     line has one handle, at its left under a pointer and at its right
     on a touch screen, clear of the column. Under 768 pixels the
     column folds behind one button. A line is not made 44 pixels high
     for a finger: a checkbox and a line's handle are 44 pixels wide
     and reach 29 pixels up and down, the height of their line, which
     clears WCAG 2.5.8 (24 pixels) and falls short of 2.5.5. Every
     other target is 44 by 44 on a touch screen and 24 at least under
     a pointer.
     New page, Share, a page's conversation, adding a property, the
     view switch, the save state and the read-only label are always
     visible. A page keeps every other action in one `⋯` of at most
     seven entries, Move to trash last and apart. A bot writing on a
     page has one cursor, drawn as another person's is: a line two
     pixels wide and one line of text high at the end of what it has
     written, with its name tag joined to that line's right, both
     moving with the text and neither blinking. The bot writes a line
     character by character, for 400 milliseconds at least, and a
     table row by row, the head first, the cursor standing in the
     cell being written. A tag with no room at its right goes under
     the line, and on a touch screen it keeps clear of the line's
     handle. The lines the bot wrote keep a faint edge that a
     person's edit or six seconds clear. The bot's own line stays,
     naming the bot, the lines and the ask, and offers to take the
     task back: in sight for six seconds, then on hover or focus, and
     always on a touch screen. A window that closes gives the focus
     back to where it was opened from. The conversation
     screen holds a list and a thread side by side, so its title sits
     at the thread's left edge, not on the page's axis.
   - **Moving.** Lines, blocks, cards, board columns and tree rows
     are dragged; Alt+Up and Alt+Down, and a line's menu, move a line
     without a pointer. Removing a property says "Remove property",
     never a word the trash uses.
   - **Properties.** A property is added by its name; its kind is
     guessed from the name and can be changed before it exists, never
     after (decision 4). A value is changed in place, in one click.
   - **Views.** A page's children show as a list, a table, a board or
     a calendar, at any depth. Dropping a card in a column sets its
     value, and a calendar draws a `{start, end}` date as a span.
   - **Links and checkboxes.** A click on a page link opens it, and
     Ctrl+click opens it in a tab; a click on a checkbox toggles it
     for whoever may edit the page.
   - **Bots are colleagues on the page.** A bot writes and sets values
     through the same live document as a person, and what it wrote or
     changed carries its face, faintly. A bot is handed work by `/`
     Bot, by its name in the page's conversation, or by being made a
     card's person value, and reports in that conversation.
   - **Every page has one conversation beside it,** its `room`
     (garam-server's ADR 0356 decision 3), made at its first message
     and listed in Chat. An Inbox item becomes a page at the top of
     Cowork, its message the conversation's first line.
   - **Type and space.** Titles and headings follow ADR-0364
     decision 4; the body is 16 pixels on a 35rem measure, 40 to 45
     Korean characters a line. Layers are set apart by space and size,
     not by borders. A panel carries no sentence explaining itself,
     and an empty state is a short label, not a sentence.
9. **Access is one Share for every object, naming roles, and IAM
   underneath.** People, bots and teams meet the same rules, and no
   screen shows a policy.
   - **Roles.** A page's Share names view, comment, edit or manage:
     `document.read`, with `document.comment`, with `document.write`,
     with `document.manage`. A chat room's names join and manage. A
     share's role takes all four on a page, and edit is the default.
   - **Teams.** A team is shared to as one principal and counts as
     one entry of the 50 a share holds.
   - **Inheritance.** A page takes the access of the page above it.
     Sharing it adds permits on its document, and the tree marks the
     pages that hold their own. "Only those listed" narrows: it writes
     a forbid for the organization's role on the page and the pages
     under it, unless a listed principal's permit applies. The person
     who turns it on stays listed as manage, and no change leaves a
     page with no manager.
   - **The caller's role.** `CoworkPage` carries `access`, the
     caller's role on the page and whether the page holds policy of
     its own, so a client draws read-only and the tree's mark from
     the answer and asks no second question.
   - **A page's conversation follows the page.** Whoever may comment
     on the page speaks in its `room`, and whoever may view it reads
     it; that room keeps no membership of its own. A room made in
     Chat keeps its own, set by the same Share.
   - **Sharing and publishing need manage.** `setCoworkShares`,
     `publishCoworkNode` and `unpublishCoworkNode` ask for
     `document.manage`, not `document.write`.
   - **A move can change access.** A page that holds no policy of its
     own takes the new parent's. After a move that changes who can
     see a page, the desktop says so with Undo.
   - **One default.** The role a member holds where no page says
     otherwise is one setting of the organization,
     `coworkDefaultRole`: view, comment or edit, edit where it was
     never set. An administrator changes it, and it changes every
     member's reach at once. Manage stays with the organization's
     owners and admins.

10. **Every edit lands at once, and versions take mistakes back.**
    sauce decided this on 2026-12-21.
    - **One original.** Everyone who may edit a page changes the page
      itself, block by block, through the live document. There is no
      draft copy and no suggestion mode, and the roles stay the four
      of decision 9.
    - **Versions.** An automatic version closes five minutes after it
      opened or once 50 blocks have changed in it, whichever comes
      first. A person or a bot may name a version, and a bot names one
      before and after each task it runs.
    - **Taking back.** `revertCoworkPage` takes a page, or a page and
      every page under it, back to a version or a moment: the body,
      the title, the properties, the sheet and the views. Under a page,
      a version of the page names its moment for the pages below, the
      pages made since go to the trash and those trashed since come
      back. `takeBackCoworkPageChanges` takes back one person's or one
      bot's changes to a page since a version, leaving the others'
      standing; a field someone else changed after stays, and the
      answer names it. Either is a new change with versions of its
      own, as garam-server's ADR 0356 decision 13 has it.
    - **Who and why.** Every change records who made it, when, and the
      work it was for: the item a bot is working on, a revert to a
      version, or a take-back of a principal's changes. A writer may
      add a short note, and a version lists the causes and notes of
      its changes.
    - **A bot's place.** A bot keeps no notes or task list of its own.
      It has one home page in Cowork: what it is, what it does, its
      memory (short core lines on the page, the detail in pages under
      it) and a view of the items handed to it. Its work is ordinary
      items, and its work notes are written in the item. An item that
      reaches `review` tells the bot's owner once, in the Inbox. Its
      memory is versioned like any page, so the owner can take a line
      back. A bot's home is seen and changed by its owner and the bot
      alone until the owner shares it with the organization, and its
      memory pages by them alone even then.
    - **One tool for bots.** A bot changes a page with one edit
      operation that answers `applied` with the version, or `retry`
      with a time where another bot is writing the block, as
      garam-server's ADR 0356 decision 13 marks it.
    - **Blocks are named by ID.** A block is one line of the body,
      and its ID is the Yjs item ID (client and clock) of the line
      break that opens it, `first` for the body's first line. The ID
      holds while that line break stands, whatever is written before
      it or in the line, so an edit read at an older version still
      finds its block; splitting a line gives the new half a new ID,
      and joining two lines ends the second's. `listCoworkPageBlocks`
      reads them, and an edit names a block by ID, never by its place.

## Consequences

- garam-server can implement the page family against a pinned
  revision while the node family goes on answering the desktop that
  is released.
- `api/openapi.yaml` carries 32 operations more until the sunset
  removes the 24 node operations, and the CLI derives commands for
  both families until then.
- A view answers the same on the PC and on the platform, because both
  filter with `lib/cowork`. A change to a kind's rule is one change
  that both pick up when they move their pin or `replace`.
- `/nodes/{node}` keeps naming the ID-only operations after the node
  family goes. Renaming those paths would break their callers for no
  change of meaning.
- ADR-0327's ninety days decide against ADR 0356's consequence that
  the old desktop stops working when the platform reshapes. Bundle 2a
  answers the deprecated operations over the reshaped model until
  their sunset, so the desktop released first keeps working through
  it.

- Decisions 8 and 9 hold the desktop's next Cowork to the
  prototype's way of writing. For decision 9 the specification
  carries `CoworkPage.access`, the four share roles with edit the
  default, "only those listed" and `document.manage` on the sharing
  operations, and garam-server's ADR 0356 owes the forbid and the team
  principal. For decision 10 it carries the `review` status, a
  page's blocks by ID, `editCoworkPage`, `revertCoworkPage`,
  `takeBackCoworkPageChanges` and a version's name, causes and
  authors, and `lib/cowork` the roles, the default role and the
  status.

## Signs the decision was wrong

- The page family and the node family drift: a fix lands in one and
  not in the other before the sunset.
- A client filters a view's rows itself because `queryCoworkView`
  cannot express what it needs.
- Opening every readable page makes the two agenda lists too slow to
  answer in one page of results, and their shape has to change.
- A new kind needs more than one entry in `lib/cowork`'s table and
  its tests.
- The sunset passes with a desktop caller of a node operation still
  released.
- People still pick a template or a type before writing, or ask for
  a mode that keeps them from changing a page by accident.
- A control hidden until hover is the only way to do something, or
  a page's `⋯` outgrows seven entries.
- A share made in the conversation and the page's access disagree on
  who may read the page.

## Errata

- 2026-12-22 — §Decision's "`setCoworkPageProperties`, which sets and
  clears values over the latest version" and the file write that
  named no version were wrong when written: a write that names no
  version cannot be told from one made over a page another editor has
  changed since, so two editors writing from the same version both
  succeed and the second silently replaces what the first saw. The
  decision stands: a value is replaced whole and a write is a version.
  `setCoworkPageProperties` and `putCoworkPageFile` now name the
  version they were written over and answer 409 where it is not the
  latest, as `changeCoworkPage` and `changeCoworkPageSheet` do. The
  text above stays intact.
