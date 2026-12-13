# Front end to mockup 14

The front-end changes sauce decided on 2026-12-13 after mockup 8, and
the mockup that shows them. Part of
[#2460](https://github.com/garamsh/garam/issues/2460). Where mockup 14
and mockup 8 differ, mockup 14 wins; where mockup 14 is silent, mockup 8
and the merged screens stand.

## Where things are

- [2026-12-13-frontend-mockup-14/screens/](./2026-12-13-frontend-mockup-14/screens/)
  — one PNG per screen, rendered from the source below at 1280 px
  (the chat dock at 420 px, the icon board at 760 px).
- [2026-12-13-frontend-mockup-14/source/](./2026-12-13-frontend-mockup-14/source/)
  — the mockup markup (`*.dc.html`) and its board layout (`canvas.json`).
  Reference only: it needs a canvas runtime this repository does not
  carry, so read the markup and the screens, not a live render.
- [2026-12-13-frontend-mockup-14/structure.html](./2026-12-13-frontend-mockup-14/structure.html)
  — the Cowork structure write-up: the node tree, the guardrails, and
  how bots use it. Opens in a browser.

## Decisions

Each line links the decision comment that records it.

- **Space menu** — Chat · Inbox · Cowork · Bots; an organization adds
  Products · People. Documents is no longer a menu: documents are pages
  and drawers inside Cowork.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)
- **Chat and Inbox** — Chat is a conversation with a bot I run; a
  person or someone else's bot gets a message in their Inbox, which
  keeps it while their PC is off. Inbox holds messages (one thread per
  counterpart) and notifications (links to where something happened).
  The name "mail" is gone; the first release sends no external email.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7663696714)
- **Cowork home** — opening Cowork shows the space's root drawer: 내
  일정 · 내 할 일 on top, the drawer's children below.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)
- **Nodes** — drawer, page, chat room, schedule, to-do, file, canvas.
  Every node is a markdown body plus properties. The path is the key and
  the value is a markdown file.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)
- **Drawers** — a drawer is a folder and a database: its children share
  fields and show as table, board, calendar or list. Drawers nest three
  levels deep. A drawer sets the default type and template of a new
  child. Pins, and reserved system nodes (bot memory, trash). The seven
  types are fixed for the first release; tags and organization-defined
  types come after it.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)
- **Chat room** — group chat and meetings of people and bots inside
  Cowork, distinct from the app's Chat. A meeting's notes are the body
  of its meeting page, shown in a side panel of the room.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)
- **References** — `#` links a page, `@` mentions a person or a bot.
  `# ` at the start of a line stays a markdown heading. Every page lists
  what references it.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)
- **Adding** — hovering or focusing a tree row shows `+` and `⋯`; the
  selected row always shows them; "+ 새로 만들기" sits at the end of the
  tree and "+ 첫 항목 만들기" in an empty drawer.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)
- **Icons** — one Lucide set (24 px, stroke 2, round caps). Chat
  `bot-message-square`, chat room `messages-square`, Inbox `inbox`,
  Cowork `layout-grid`, drawer `archive`, page `file-text`; the rest on
  the icon board screen.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)
- **Storage** — a personal space's nodes are stored on that PC; an
  organization's on the garam server, within the plan's disk limit. No
  storage choice is offered. Personal backup and sync come later through
  the person's own storage connector.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7665745637),
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7666343237)
- **Share, Publish, Export** — any page can be shared with people and
  bots; an organization page can also be published. Every page exports
  to Markdown, PDF or HTML. Moving a document to another organization is
  removed.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7665745637)
- **Sharing a personal page** — sharing puts a shared copy of that one
  page on the server, kept in step while the PC is on; recipients see
  the last synced content when it is off. Unsharing deletes the copy,
  which counts against the personal space's limit. Recipients view and
  comment by default; editing is opt-in.
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668380694)
- **Bots** — a bot uses Cowork through four entry points: find (search
  a space, drawer or subtree), act (typed tools per node type), wake
  (events such as a meeting starting or a to-do assigned), and memory
  (its own drawer, private to the bot and its owner by default).
  [#2465](https://github.com/garamsh/garam/issues/2465#issuecomment-7668258501)

## Screens

| Screen | Shows |
| --- | --- |
| `01-chat` | Chat with my bots only |
| `02-inbox` | Inbox: messages and notifications |
| `03-cowork-home-personal` | Cowork home of my space, stored on this PC |
| `04-bots` | My bots |
| `05-cowork-empty-drawer` | An empty drawer and "+ 첫 항목 만들기" |
| `06-cowork-home-org` | Cowork home of an organization, a hovered row's `+` and `⋯` |
| `07-chat-room-meeting` | A chat room in a meeting, notes in the side panel, `#` page picker |
| `08-drawer-table-add` | A meeting drawer as a table, the `+` type picker |
| `09-page-share-publish-export` | A page with Share, Publish and Export |
| `10-products` – `12-org-bots` | Organization Products, People and Bots |
| `13-first-run` – `16-admin` | First run, Store, Settings, Admin |
| `17-chat-dock` | The floating chat dock |
| `18-icons` | The icon set |

## Work

Each item below is one issue, sized for one worker. Claim it with a
"가져감: <name>" comment on the issue
([discussions #10](https://github.com/orgs/garamsh/discussions/10)).

- [#2879](https://github.com/garamsh/garam/issues/2879) — space menu and the Lucide icon set, desktop and web
- [#2880](https://github.com/garamsh/garam/issues/2880) — Inbox messages and notifications, no "mail", Chat lists only my bots
- [#2881](https://github.com/garamsh/garam/issues/2881) — the organization Cowork node store (blocks the rest except #2879, #2880 and #2882)
- [#2882](https://github.com/garamsh/garam/issues/2882) — the personal Cowork store on the PC
- [#2883](https://github.com/garamsh/garam/issues/2883) — desktop Cowork screens
- [#2884](https://github.com/garamsh/garam/issues/2884) — web Cowork screens
- [#2885](https://github.com/garamsh/garam/issues/2885) — chat rooms and meetings
- [#2886](https://github.com/garamsh/garam/issues/2886) — schedule and to-do nodes
- [#2887](https://github.com/garamsh/garam/issues/2887) — `#` and `@` references and backlinks
- [#2888](https://github.com/garamsh/garam/issues/2888) — Share, Publish, Export and a personal page's shared copy
- [#2889](https://github.com/garamsh/garam/issues/2889) — Cowork tools for bots
- [#2890](https://github.com/garamsh/garam/issues/2890) — move Documents into Cowork and remove its screens (last)
