# ADR 0363: Cowork pages are served by a page family of operations beside the deprecated node one, and lib/cowork holds the kinds, checks and view rules

> Status: accepted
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
     GRNs, a status one of `planned`, `doing`, `waiting` and `done`, a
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
     view's check, and the filter, sort, grouping, calendar span and
     cursor `queryCoworkView` answers by.
   - **New kinds.** The kinds are a table. A new kind, by an ADR as
     ADR 0356 decision 3 has it, is one entry with its parse, its
     operators and, where it orders, its comparison.
   - **The first build** holds the kinds the mockup shows (status,
     person, people, date and select), and text, number and checkbox,
     which drawers already hold. `relation` exists for the built-in
     `room` alone, and no sheet defines it.

## Consequences

- garam-server can implement the page family against a pinned
  revision while the node family goes on answering the desktop that
  is released.
- `api/openapi.yaml` carries 27 operations more until the sunset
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
