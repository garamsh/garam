# Desktop app

What the Linux desktop app, `garam-desktop/`, is responsible for: the
two paths it reaches the PC and the account by, what it holds, the
releases it requires, and how it is packaged.

Built so far: the folder, its gate, its page with the dashboard, a
Bot's profile, the hub's screens (chat, inbox, settings, automations,
documents, connectors and products, [desktop-hub.md](./desktop-hub.md)
§What is built) and the states of a PC whose daemon cannot be read, the
prompt that admits the person to the daemon, the screen that signs in,
the desktop notifications, the client of the PC's daemon, the account
path's core and the packages (#2128). The app does not connect this PC
to an organization as a place
([ADR-0331](./adr/0331-a-pc-is-not-a-place-garam-places-an-organizations-bots-on-and-garam-ships-no-host-connector.md)).
Each section below says which of its parts exist.

## Contents

- What it is
- The two paths
- Signing the bots in to Claude
- Where a bot works
- Where a bot lives
- What it holds and what it must not
- The releases it requires
- Packaging
- What it does not decide
- Not established
- Decisions this rests on

## What it is

The person's own PC place, and a client of every place and bot of
their garam account. It is a Wails v3 application: a Go core and the
system's web view, with a TypeScript and React front end that uses
`lib/design/`. Its folder is `garam-desktop/`, a Go module in
`go.work` with the front end as a pnpm package inside it. The engine,
`garam-bot daemon`, stays in garam-bot.

The page's files are in folders by subject, one level deep, under
`frontend/src/`: `core/` (what calls the Go core for more than one
subject), `chat/`, `far/` (the bots of the owner's other PCs), `inbox/`,
`cowork/`, `linux/` (the screens of the Linux bots work in on a Mac), `bots/`, `teams/`, `orgs/`,
`settings/`, `skills/`, `store/`, `auth/` (the account and the engines'
sign-ins), `computer/` (this PC, its daemon and the app's updates),
`menu/`, `components/`, `lib/` and `testing/`. At the bottom is what
opens the app. `pnpm boundaries` (dependency-cruiser, in the page's
`make ci`) fails on a new file at the bottom, on a new folder, on an
import of a file another folder keeps to itself and on an import from a
folder named later in `.dependency-cruiser.mjs`
([ADR-0456](./adr/0456-the-desktop-pages-files-are-in-folders-by-subject-one-level-deep.md)).

The core is `cmd/garam-desktop/`, which creates one window and binds
`internal/app/`'s services. The front end is `frontend/`, built by
Vite into `frontend/dist/`, which `frontend/embed.go` embeds; only the
`.gitkeep` there is tracked, so the core compiles before the page is
built. The page reaches the core through the bindings
`wails3 generate bindings` writes from the bound services into
`frontend/bindings/`: a module per service whose functions call each
method by its ID, and the TypeScript types of what the methods take
and answer, generated from the Go types and their JSON tags.
`frontend/src/core/hub.ts`, `account.ts` and `place.ts` call those
functions and give the page its names for those types; no type of the
core's is written by hand. The bindings are committed:
`make -C garam-desktop gen` writes them with the wails3 command go.mod
pins, and its `check-gen`, part of its `ci`, fails where they are not
what the generator writes. The page holds no token, socket path or
daemon address; the one address it reads is garam's own in a browser,
to open it there. It is a shell
([ADR-0362](./adr/0362-the-desktop-shell-is-one-column-holding-the-space-a-search-and-a-tree-menu-whose-shown-menu-folds-its-list-out-and-an-organization-opens-on-its-home.md),
superseding the rail of
[ADR-0261](./adr/0261-the-desktop-shell-is-a-rail-of-spaces-a-drill-down-list-column-a-tab-bar-and-a-floating-chat-dock.md)):
one column, 300 pixels until a person drags it
([ADR-0423](./adr/0423-the-menu-column-is-as-wide-as-a-person-drags-it-and-a-screen-with-a-menu-of-its-own-takes-its-place.md)),
beside one content column, which shows one screen at a time
([ADR-0404](./adr/0404-the-desktop-shows-one-screen-at-a-time-with-no-tab-bar-and-holds-where-a-person-was-on-each.md)).

The column is the menu the web console draws too
([Shared screens](./shared-screens.md)); `SpaceMenu.tsx` gives it the
rows, the words and the screens' lists.

The column holds, at its top, the chosen organization's mark and name,
which open the organizations, the one chosen checked, and a new one;
picking the chosen one opens its home. A person in no organization has
the way to join or create one there. An organization's mark is tinted by
its ID (`orgColor` in `lib/design`), the same wherever it is marked.
Under them a search field opens the palette Ctrl+K opens; at the foot
are the row of the settings and the account menu, and above them, for
a person garam answers to be the organization's owner or admin, a row
that opens its console in the browser. Between
them is the menu in two groups
([ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md), `menuOf`
in `shellMenu.ts`): the person's own, Chat, Inbox, My bots and My
documents, the same whichever organization is chosen, and under a rule
the chosen one's Teams and Cowork. Teams draws the
organization's teams (`Teams.tsx`): as cards of those at the top of the
tree, or as a list of the teams, the people or the bots. A team opens
as one screen of the teams under it and everyone in it or in them, and
the people and bots no team holds are listed under the teams. Each
team's members are read on their own, eight at a time; while one has not
answered, or did not, no count of it or of who is in no team is given.
Bots that could not be read are said, and the teams are drawn without
their names. Teams whose parents lead back to them are drawn at the top,
where they can be moved. Whether the dashboard or the list was chosen is
kept on the PC. What a person is on is read from the viewer's list
of tasks, which holds those that name them: a person shown with none may
still be doing some. "Give a task" opens the window every task is made
in, on the first of the team, its contact first, who may be given one,
and else on the person themself.
Who may change a team is the platform's answer, which the screen says
where it refuses. The administration has no menu: its screens are Settings',
and the requests of bots to register are answered in the Inbox's
notifications
([ADR-0427](./adr/0427-the-settings-are-one-menu-of-the-persons-and-the-organizations-screens-and-the-administration-has-no-menu-of-its-own.md)).
A screen of an
organization stays that organization's: choosing another changes the
lower group and leaves the screen shown as it was, and a screen of
another organization than the chosen one marks no row and keeps its list beside
itself. The tasks screen alone follows the choice and opens the chosen
organization's list, with the task that was open closed. Opening
something from the person's own group chooses nothing.
The app opens on Chat
([ADR-0430](./adr/0430-the-desktop-opens-on-chat-and-an-empty-pane-is-one-line-and-an-outlined-button-without-an-icon.md)).
The chosen organization's home (`OrgHome.tsx`,
[ADR-0364](./adr/0364-the-desktops-empty-panes-say-one-line-an-organizations-home-lists-today-or-gives-way-to-chat-screens-change-at-once-dialogs-grow-in-and-the-first-bot-is-made-from-its-name.md)
decision 2) shows its name and size, the
person's first to-do, next meeting and the page a bot changed last, a
line each, and the bots members asked to register for an administrator.
Where none of these holds
anything once all is read, the space opens on Chat in its place.
Documents is no menu and no screen: the hub's documents moved into the
personal Cowork
([ADR-0300](./adr/0300-documents-become-cowork-pages-canvases-and-drawers-keeping-their-ids-and-history-and-the-documents-screens-go.md)).
Every icon is Lucide's (ADR-0292 decision 5), the robot on My bots
alone. Teams' people lists who is in the organization with the person's
own membership, and the console holds the members' management. What is
hidden from a member is
a courtesy of the page:
the platform refuses a member the administrator's routes whatever the
page shows (`TestGroupFlow_RoleEnforcement` and
`TestUpdateOrgMember_Refusals` in garam-server's
`platform/internal/api`; the core answers such a refusal as
`permission denied`, not as a role,
`TestRole_AnswersARefusalOfTheMembersAndNeverARole` and
`TestAdministrationReads_AnswerARefusalAndNeverARecord` in
`garam-desktop/internal/account`). The menu is a tree: the menu shown
folds its screen's list out under its own row (every one but Inbox,
`NESTS`), placed there through a
slot of the shell,
and a click on that row folds it in or out; Inbox and the Store draw
their list as a pane of the screen. A row's chevron shows on hover and
on the row folded out; the row shown keeps a mark whether its list is
folded in or out (ADR-0364 decision 6). Chat carries a
dot while something is unread and its list is not out
([ADR-0391](./adr/0391-the-desktops-chat-is-marked-unread-with-a-dot-from-read-state-the-core-keeps-and-a-chat-starts-in-a-dialog.md)).
Up and Down walk the rows, Right folds out and Left folds in. The
palette finds the pages of the screen's organization's Cowork, or on a
screen of the person's own their documents, the person's bots, the chosen organization's people and
the settings by name, and lists the menus and
the Cowork's commands; the keys alone choose and open one.
Opened while the Cowork is shown it lists pages before a word is typed,
each with the pages it is under
([ADR-0390](./adr/0390-the-coworks-column-holds-its-pins-and-pages-alone-and-the-rest-is-reached-from-the-row-the-palette-and-the-pages-command-menu.md)). A screen changes at once, and a dialog grows in over 120 ms unless the
person asks for less motion; a screen's title is `lib/design`'s
`screen-title`, and a pane with nothing in it says one line, with an
outlined button where one action fills it (`lib/design`'s
`empty-pane`), or nothing where there is nothing to choose
(ADR-0364 decisions 1, 3 and 4,
[ADR-0430](./adr/0430-the-desktop-opens-on-chat-and-an-empty-pane-is-one-line-and-an-outlined-button-without-an-icon.md)).
A screen
left holds what was chosen, typed and scrolled on it
([Shared screens](./shared-screens.md)); none of the shell is kept in
local storage. The core keeps every organization of the signed-in
account and the current one, and binds them through
`OrganizationService`
([desktop-hub.md](./desktop-hub.md) §Organizations,
[ADR-0434](./adr/0434-the-desktop-lists-every-organization-of-the-signed-in-account-and-a-person-neither-joins-nor-takes-one-off-on-a-pc.md));
the list is read again after a sign-in, when the window gets the focus
or is shown again, and when the list is opened. The
column's switch reads and changes the current one through it, and
nothing else does.

The person's own screens
([ADR-0264](./adr/0264-the-you-space-screens-are-one-chat-for-each-bot-or-person-a-mailbox-with-what-needs-the-owner-and-a-tree-of-documents-with-search.md), #2806)
fill the content column to its edges. Chat lists every chat of the
person's: the bots this PC runs, and the bots each organization placed
on its clusters that the person may
chat with, named by the place each runs on as the console names them
([ADR-0303](./adr/0303-a-person-chats-with-the-bots-an-organization-placed-on-a-cluster-that-iam-bot-chat-allows-through-the-organizations-chat.md)); an
organization's bots are listed as it answers, and one that fails or does
not answer in time is named above the chat with a way to ask it again. A
task made from a chat's message is in the chat's space, the person's own
for a bot of this PC and the organization's for a cluster's, whichever
organization is chosen. A chat with
one shows no working dot, settings or notice of this PC and its composer
takes no files. In a build with the device connection, Chat also
holds the bots of the owner's other PCs
([desktop-hub.md](./desktop-hub.md)): each is named by that PC where
its row says whose chat it is, at the head of its chat and in the
"runs on" column of Bots. Nothing of such a bot is changed or removed
from here and its composer takes no files. A conversation read at its
end follows a new reply, and one read further up stays where it is and
says a new reply came. A bot of this PC whose session keeps being
refused for its adapter is said not to have started, with a retry and
the help page. What is said to one while
its PC is off is kept and sent once it is on, and can be taken back
until then. Chat lists, under its row of the menu, those
the owner has a conversation with, this PC's and every organization's
in one order, the latest first
([ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)).
A row is the face with its status mark, the name, when something was
last said and whose chat it is: the owner's own bot, or the
organization with one of the bot's teams and how many more, with a dot
where a message is unread. The organizations' chats are read in one
call, and each organization in turn where the platform has no list of
them all; one that could not be read is named above the chat with a way
to read it alone. An organization's chat with a person or a group is not
listed, as the desktop opens none. A chat is named, archived and
deleted where it is kept
([ADR-0413](./adr/0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md)):
this PC's store holds the name and archiving of a chat with its own
bot, and an organization's chat is named, archived and deleted through
the platform. A row's menu, opened by its button, a right click or a
long press, names, archives and deletes the chat, and several chosen
rows are archived or deleted at once. An archived chat is not listed,
counted as unread or opened by itself, and the list's filter shows the
archived ones. Deleting a chat with a bot of this PC ends the chat's
tasks and has the daemon forget each message the bot was given
(MSG-13) before the words and files are removed, so deleting again
finishes a deletion that failed; where an engine keeps a record the
daemon cannot remove, the dialog says so. The chat of a deleted bot is
read and takes nothing, and deleting a bot offers, chosen at first, to
delete its chat before it, or else archives it.
A message to a cluster
bot goes under a request ID that the core keeps while the sending is
unconfirmed, until the app closes or the bot has answered it, so the
same words sent again are kept once. A cluster bot's chat is marked read
on the platform, up to its latest message. The screen reads that chat's
latest page, and the pages before it as the person scrolls to the top
or asks for them; what was on the screen stays in place, and a message
that has left the latest page stays. The mark is what a cluster
bot last reported to its organization, and for this PC's bots what the
place says of them; nothing is drawn where neither is known. The + on
the row opens a dialog that finds a bot by name or place to start a
chat with. A bot has
one chat, and a bot of this PC may have more (ADR-0505), which the list
shows under its row; there are no topics. A conversation has a header
with the status and where the bot runs, and the bot's name as a button
that opens its profile beside the chat (ADR-0365). A button there opens
the chat's panel: the pages and files the bot made in the chat, read
from its messages, and the way to that profile, each opening in the panel's place
at the width its edge was dragged to (ADR-0422).
A bot's message carries its
face, name and time, the owner's its time under the bubble, and each day
opens with its date. What the bot did for a message is drawn with it: a
line under it while it is in hand, and a folded line above the answer
with how long it took and its steps. A work the daemon tells of is drawn
by `lib/design`'s work parts instead: a card of its steps at the chat's
foot while it runs, a line above its answer once it ended, the chat's
record and one step's output in the panel, and the send button stops
that work while nothing is written
([ADR-0417](./adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)).
The chat list and the Bots list and table open a bot's works as rows,
which carry names and no steps. A work the bot did not name is called by
its message's first line in its own chat and "Working" in the lists.
The starred chats are listed first,
and the Bots list and table group the starred bots above the others
(ADR-0391). Its composer takes files, sent with the message through
`sendWithFiles`. Each message of the owner is judged by its own answer,
whatever comes after it: one without shows a line under it, and Send
again where it carried no file. A bot of this PC says so by the
message's failed task. A cluster bot's message got none where garam's
notice answers it or a reply passed it by for a later one; after five
minutes otherwise there is no answer yet, and only the newest such
message is offered to send again, since the others may be queued behind
it. Send again names the message by its ID (`SendAgain`): the new one
replies to it, which takes the mark off, and to a bot of this PC it
keeps the original's body, automation and author, so an automation's
allowed tools still hold.
A message's menu makes a task from it
([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md))
in the window every task is made in, the task screens' own, with the
message's first line as its title and its words as its text. The window
holds what was written while the chat is open. The task is drawn under
the message as a card of its stage, title and assignee, read again as
the screen polls, which opens the task's screen; one the person may not
read says that alone. A task names the message as its `origin`, but for
an organization's task made from a message only this PC keeps, which
names none. A personal task is found again by its `origin`; for an
organization's, this PC keeps the message and the task's ID, never a
title, and one it could not keep is said.
A page makes a task in the same window, from `/task`, from selected
words and from a comment, with the page as a link and the place as the
`origin`, `page/<page>` or `comment/<page>/<comment>`. The body holds a
line that names the task by its ID alone, and "Tasks of this document"
under it lists the tasks that link the page and that the reader is in.
A line and a row open the task's screen; a line whose task the reader
may not read says that alone. No body holds a question.
An automation's form, on This computer and on a bot's profile, has "When a
request comes in" beside its schedules
([ADR-0428](./adr/0428-an-automation-may-be-started-by-a-signed-request-from-outside-that-garam-holds-sealed-for-the-pc-and-a-confined-bot-reads-as-material.md)):
with it the form takes no time and allows the outputs alone, and says in
one line why a bot cannot be one, with the save off. One just saved stays
open with its address and its secret. The secret is held by that screen
alone, so once it is left a secret is only replaced, which is asked first.
In the chat the request is folded under the instruction as plain text,
such a message has no Send again, and a failed one says its reason. A
request that was cut says so under it: "요청이 길어 앞부분만 봇에게
전했습니다." / "The request was long, so the bot got only its beginning."

Inbox is the list beside what is opened from it, under two tabs, Tasks
and Notifications. Tasks holds the personal space's and the
organizations' tasks of the person in one list by stage, done ones folded
at the end, and a task unfolds beside the list with the shared question
part; where the organizations cannot be read the personal tasks are
listed, the screen says so, and a task already open stays open. Each
read says how every organization went. One that was slow or did not
answer is named above the list with a button that reads that one alone,
which is then read as often as the lists are until they hold it, a count
that lacks it ends in "+", and filtering to one organization shows its
rows alone, without the bots' messages. The filter is a chip for each of
up to four organizations and a menu above that. A row names its
organization. A garam that does not say how each went is read without
those lines. A
task's row, head and reply box name whom it is with and never the
person: whoever asks or hands it back where that makes it their turn,
whoever has it where it waits in review on them after another move,
whoever gave it where it was given to them, and whoever has it where they
gave it. A
comment being written keeps the box at the foot when a question comes,
which then takes its answer under its own buttons. The
Inbox's row of the menu and the head of its "your turn" say one number:
garam's count of the lines that wait for the person, and the lines only
this PC has. The menu says "+" where a part of it was not read, and it is
read again every half minute and as a task or a row is changed here.
Notifications holds what needs the person
(the applications to register a bot that a bot asks to send, ADR-0335,
grant requests, held mails, held tasks and comments), then the
notices, each naming its kind and marked read where it is kept, then the
messages; a held mail is allowed once, allowed for good
between its two, denied, or left. A held task
([desktop-hub.md](./desktop-hub.md)) is drawn by the same part, its words
as text: approved, approved for good as wide as its scope says, refused
or left; one being done has no buttons, and one that may have been made
is only deleted. What came of a decision is said above the list, since a
dropped task leaves it, and a second press is not taken while one is
out. One for a member of an organization not yet named is not
approved, and the members are read again, after 2 seconds and then twice
as long each time, up to a minute. One for a member who has left says so,
is not approved, and has the members read once a minute. A held comment
([desktop-hub.md](./desktop-hub.md)) is drawn and decided as a held task
is, saying whom it mentions, with the words of the page it is on or what
opened the conversation it replies in; every one it mentions is named
before it is approved, and a reply's conversation is on the screen. A
mention in its words is written with the name its ID has, never the
label the bot wrote. A held mail says that allowing it for good also
covers tasks and comment mentions. A bot's mailbox, chosen at the head,
is read only: opening it marks nothing read and offers no reply.
An organization's task the person holds can be given to a bot of their
own and taken back
([ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)).
The button stands in the task's head and the errand's state under the
task, and neither is drawn where the server says nothing of errands. The
window lists the person's bots, each with its PC's name where garam has
one. A bot of this PC on Codex or OpenCode is shown and cannot be picked;
the engine of a bot on another PC is not known here. Nor can one be that
this PC's daemon says can do none, as on a company's plan. Each says why
in a line, and an errand that waits for such a bot says the same, with a
button that starts a paused one
([ADR-0419](./adr/0419-an-errand-runs-in-a-hidden-bot-of-its-own-on-a-personal-plan-or-a-key-behind-the-gateway-and-says-in-a-line-why-it-cannot.md)).
What the bot asks is answered under the task, by its button or in the
person's own words, and a stopped errand says why, where this PC knows,
and is started again there. A task
a bot of this PC hands back opens that bot's chat, and one that asks to
copy the person's own words shows them, where this PC keeps them. The
errand's screen is `lib/design`'s (`cowork/errand`), which the web can
use too; the app gives it the calls on the errand and what this PC knows
of its bots.
Cowork, in every space
([ADR-0291](./adr/0291-the-desktop-cowork-is-a-node-tree-in-the-column-with-pins-on-top-and-the-memory-and-trash-below-and-a-drawer-shown-as-cards-a-table-a-board-or-a-calendar.md),
[ADR-0370](./adr/0370-the-cowork-screens-live-in-lib-design-and-reach-their-data-through-one-coworkport-which-the-console-and-the-desktop-each-implement.md)),
draws the page tree, a page with its body, properties and collection,
sharing, history, the trash and the search palette with `lib/design`'s
screens over a `CoworkPort` of the desktop's own. A page lists the
properties that have a value and offers the others to add, and shows its
collection where a page is inside it or someone put a view on it, not for
the sheet every page is answered with. A file is added with the file
line of a page's command menu (`/`), or dropped or pasted on the page,
and becomes a page under it. WebKitGTK hands a page no file from a
drag (WebKit bug 323277), so on Linux the command menu is the way in and
the window refuses the drop, which the engine would otherwise open in
the app's place. WebKitGTK 2.52.6 also leaves out of a drag what the
standard promises a page: where one is that carries nothing, that one
ended outside the window, the pointerdown after one, and on X11 its
Escape and the end of a drop. On Wayland (2.54.6) it tells a drag the
keys of the last key event, held or not, and under labwc, though not
under cosmic-comp, it takes the button for held after a drag and loses
the next press. The window makes up for that
(`frontend/src/webkit-drags.ts`, `internal/webkitgtk`), so the shared
screens are written to the standard. Under its row of the
menu are the favorites and the tree, whose top folders are parts of the
menu with a title line each, before the "Pages" part of the pages in no
folder
([ADR-0439](./adr/0439-a-cowork-drawer-is-called-a-folder-a-folder-may-be-at-any-depth-and-the-top-folders-are-the-menus-sections.md)).
Each part's + makes a page in it, a folder's + also a folder or an
upload, and New folder ends the menu. The order, folding and hiding of
the parts are the person's alone: in their preferences for an
organization, and in `cowork-menu.json` beside `hub.db` for the personal
space. An organization's favorites are kept the same way; until a person
changes them there, and in the personal space, they are the pins of this
PC. The row's ⋯ goes to the home or the trash; a page's command menu
(`/`) makes a chat room, a schedule or a canvas and asks a bot about
the page; a bot's memory, its memory index and its `.memory/<bot>`
pages, is read in that bot's settings
([ADR-0390](./adr/0390-the-coworks-column-holds-its-pins-and-pages-alone-and-the-rest-is-reached-from-the-row-the-palette-and-the-pages-command-menu.md)).
The screen opens on the pages that changed last
([ADR-0415](./adr/0415-cowork-opens-on-what-changed-last-drawn-once-and-the-server-lists-it-with-a-bounded-question.md)). An
organization's menu has a row of its files under Recent: every file the
person may read there, wherever it lies, the latest change first, under
the day it changed. The palette lists the
person's schedule and to-dos (every one
of the personal space, and in an organization the ones they attend, are
assigned or answer for,
[ADR-0294](./adr/0294-a-schedule-and-a-to-do-are-nodes-with-fixed-fields-a-bot-assigned-a-to-do-records-its-runs-on-it-and-each-cowork-home-lists-the-persons-own.md)).
**Decided, not built: the Inbox is one list of rows of one shape**
([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)).
The core joins garam's with the PC's own, a task's question is a row
of its task and a chat's card a row of its own, and the menu counts
what is the person's turn, which is to be the lines that group lists
([ADR-0499](./adr/0499-the-inboxs-number-is-how-many-lines-the-persons-turn-lists.md)).
A row is what came and does not change: it is answered once, by a
button or one line, and holds no comments. A task has a screen that is
no page, with its comments, and its links drawn as previews. The desktop
and the phone alone have these screens; what they look like is not
decided.

**Messages to one person or bot**
([ADR-0498](./adr/0498-people-and-bots-of-an-organization-send-each-other-messages-one-at-a-time-and-only-the-two-read-them.md)).
The Inbox's new message offers whom the server says the person may write
to, in every organization, and beside them the bots of this PC whose
seat it does not list; a name typed is looked for on the server. Against
a garam without the routes, and signed out, the PC's bots alone are
offered. A row of a conversation opens the messages of it, answered in a
box of several lines, and one longer than what is read at once offers
its older messages. A send carries a request ID that stays while the
words and the recipient do, so one made again after no answer arrives
once. The core and the page log no message's words.

A space's tasks reach the shared screens through one port of the core's,
of one shape for both spaces: the personal tasks from this PC's pages, an
organization's through the public API, each call ended within a bound
time and answered with status 0 past it, when the call is cancelled, and
a refusal with the status and code the server gave. A page search
leaves tasks out, and a listing without tasks leaves out the pages under
them too. A task and a reply not yet sent, and the cards of a chat, are
kept on this PC by organization, sealed as the personal Cowork's pages
are and not kept while the Cowork is locked. The
organizations' are a record of their own, thrown away where it does not
open, which does not keep the person from being known. Leaving an
account forgets what was kept of its organizations, as does another
account signing in after a session lapsed; the personal space's stay.
The parts the shared screens do not have stay the desktop's: rooms and
meetings, a schedule's or a to-do's fields and runs, comments, pins,
backlinks, canvases, export and publishing. The view
a person picks of a page's children is theirs until they make it the
page's, which writes it first in the page's sheet; a list, which a sheet
has no layout for, is kept on this PC. A property added on a page with
no parent is the page's own and no child's; under a parent it is added
to the parent's
([ADR-0409](./adr/0409-a-cowork-page-has-properties-of-its-own-beside-those-its-parent-gives-kept-in-its-sealed-sheet.md)).
A space's `CoworkPort` is kept for as long as the app runs, beyond the
screen, so what was written and not yet kept, a refused write and a
conflict left undecided are there when the page is opened again. An
organization's port is one account's: it is neither shown nor written
under another, and nothing of it until the core says who is signed in.
The core also keeps, sealed with what is unsent, a record of the
writing on a page that its store has not taken, which the screens put
back and the Cowork home lists
([ADR-0455](./adr/0455-the-desktop-app-keeps-unsaved-writing-on-a-cowork-page-in-its-core-sealed-with-the-coworks-other-files-and-closes-on-what-it-has-kept.md)).
Closing the window or quitting is held while the page writes what is
left, and the person is asked only where that cannot be written or
kept. On macOS a held quit is answered as a refused one, which stops
a logout, so the page also tells the core as it changes whether there
is anything to write: writing not kept, the cursor in a page's line or
title, or a pointer or drag at work. Where the page last said none of
these, a quit goes through at once. A quit that overtakes that word
loses what it was about to say, and a logout with the cursor left in a
line is still held
(`garam-desktop/frontend/src/computer/unwritten.ts`). Signing
out asks the same of the organizations' writing and then forgets it; the
personal space's is this PC's and stays. An app ended by a signal asks
nothing, writes for at most five seconds and ends; one that is killed is
not held. A page the person may no longer read is taken off the screen,
and what was unwritten on it, as on a page the server no longer finds,
is shown once to be copied or given up.
A web or mail link in a page body, a chat, a mail, a room or a memory
opens in the person's browser or mail program; where its words are not
its address, hovering shows the address.
A row's time reads as the time today, the weekday within
six days, and a short date beyond. Ctrl+K lists the commands with their
keys (#2821).
An organization's page is written whole over the version read, and the
screen follows what others write.
An organization's canvas is edited live (garam-server ADR 0338): opening it for editing
joins the platform's Yjs state into the editor's `content` text, every edit is
pushed as an update, and the node's stream brings the other people's and the bots'
edits in; a cut stream, a revision that skips one, or a refused update is made up
for by the catch-up or by joining again. A push refused over and over is tried
again with growing pauses and, after five refusals, is shown as not saved, the
writing kept in the editor until the next edit tries it once more. This editor no
longer writes the body whole, while bots, the CLI and import still do.

**Not built: the core's one judgement of what a bot is doing, and a
person's task done by their bot** ([ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)).
One function of the core is to decide, from what the daemon says, the
mark of this PC's bots, which the page decides for now. A task whose
assignee is the person is to
have "Assign to my bot", which lists their personal bots, each with the
name of its PC where garam has one
([ADR-0400](./adr/0400-a-personal-bots-record-answers-the-name-its-pc-signed-in-with-which-is-shown-and-decides-nothing.md)),
and starts the one picked.

Settings is the menu entered, in the column's place: the person's
screens (profile, AI accounts, notifications, look and language,
connectors and secrets, this computer) and the chosen organization's
(general, products, members, permissions, access log, connectors)
([ADR-0427](./adr/0427-the-settings-are-one-menu-of-the-persons-and-the-organizations-screens-and-the-administration-has-no-menu-of-its-own.md)).
**Decided, not built: the organization's screens leave the app**
([ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)),
each once the console does the same, the organization's skills and the
making and changing of teams with them, and "가람 콘솔" is shown to
whoever has something to do there.
A member sees the organization's products alone, and a role that was
not read hides none of them. "Find in settings" goes to a screen or a
row by name. The screens are named boxes of rows drawn by
`lib/design/src/settings`, and a row the app has no call for is not
drawn. What waits on the products' boards is counted on the settings
row, which then opens the products. This computer holds the updates,
the daemon, developer mode, the workspace, the bot-to-bot limits and
the groups. Automations holds what starts bots by themselves and the
switch that stops all of it, and a bot's own page has the same list for
that bot. Join / Create, shown to a person in no
organization, links to garam.sh, which makes accounts and
organizations, and says so where the account's list could not be read.
Profile shows how the person signs in and the devices they are signed in
on, and signs another device or all others out. It adds or removes no way
to sign in and changes no password: those buttons, marked as leaving the
app, open the web's account screen in the browser with `?account=` and the
signed-in person's GRN, which decides nothing there but lets the screen
say that the browser holds another account
([ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)).
The lists are read again when the window gets the focus. Profile ends with
"Delete account", which opens the same screen: the
app deletes no account itself, and what is on this PC stays, its bots
declared anew under the account that signs in next
([ADR-0420](./adr/0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)).
The organization's bots are Teams'
([ADR-0269](./adr/0269-the-desktop-shows-an-organizations-bots-people-and-admin-in-its-space-and-settings-keeps-the-persons-and-this-pcs.md)):
Teams' bots lists in one table
([ADR-0365](./adr/0365-a-bot-is-talked-to-in-chat-alone-and-bots-lists-every-bot-of-a-space-in-one-table-whose-row-opens-the-profile-the-chat-header-opens.md))
the bots of this PC with a seat or a registration there
([ADR-0508](./adr/0508-an-organizations-bots-table-holds-the-bots-of-this-pc-that-are-the-organizations-alone.md)),
the organization's registrations whose bot is not on
this PC (`RegisteredBotService`), and the bots placed on its clusters
(ADR-0303) with their state from garam's `AccountService.Availability`,
derived as the console derives it, so a bot whose availability its
cluster does not report stands as the cluster says it runs; each row
says where the bot runs as a tag. A bot of this PC's profile holds its registration with the
organization, or Register with the organization, which offers it; a
cluster bot's profile holds its name, place and state, Chat and Check
tasks now;
Its people lists who is in it, people and bots together (the registered
bots of this PC and the bots on its clusters, ADR-0365),
with the person's own membership and leaving. The organization's general
settings, members and invitations, permissions, access log, computers
and skills are the console's
([ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)):
Settings' find, the command palette, the menu's **garam console** row
and the team screen open the console's page for each in the browser. The
row and the commands are shown to whom has something to do there: an
administrator, whoever the organization says may apply skills, and
whoever it does not deny making or working on its products. The role is
read through `OrganizationService.Role`, which asks `/v1/me` and the
organization's members; one the organization does not list, or the core
could not read, is a member's, and it is read again on coming back to
the window. The hub holds the groups
on this PC, under no organization, so they stand under This computer
([ADR-0397](./adr/0397-the-desktop-keeps-this-pcs-groups-in-settings-and-its-manage-invites-and-confirms-in-dialogs.md)).
The Inbox's Notifications hold the mail an administrator sent to every
member, read through `OrgMailService`, as notices that only inform, with
no reply and no mark
([ADR-0308](./adr/0308-a-member-reads-the-mail-an-administrator-sent-to-every-member-in-the-desktop-inbox-as-a-notification-and-in-a-console-screen-under-people.md)).
`OrganizationService.Members` reads the organization's people with their
roles, and each person's teams are read through `TeamService`, which
also adds one to a team. Leaving an organization is
`OrganizationService.LeaveMembership` (`POST /v1/orgs/{org}/leave`),
after which the screen calls `OrganizationService.Leave`, which takes it
off this PC and ends this PC's registrations with it through the ended
path
([ADR-0270](./adr/0270-an-organization-space-has-a-chat-with-its-registered-bots-and-a-table-of-the-documents-they-made-and-the-lists-show-the-organization-of-an-item-the-scope-of-a-folder-and-who-is-editing.md),
[ADR-0434](./adr/0434-the-desktop-lists-every-organization-of-the-signed-in-account-and-a-person-neither-joins-nor-takes-one-off-on-a-pc.md)).
A refusal (the last owner must hand ownership over first) stops before
`Leave`, and a `Leave` that fails is taken again by the next read of the
list, never leaving again. `AdministrationService` reads what the person
may do in the organization as `permission-checks` answers, its clusters
(the platform's operators) and bots, and the invitations nobody used,
and it reads and decides the organization's bot requests and
registrations, each checked by the organization's own server. Usage has
no screen: the core binds none of what it reads, and it is not listed.

`TeamService` reads and changes an organization's teams, the platform's
groups: the teams with the team each is under
([ADR-0396](./adr/0396-contacts-are-teams-people-and-bots-and-a-question-to-a-team-is-asked-openly-and-answered-for.md)),
a team's members, the organization's bots and who is online, and it
creates, renames, moves and deletes a team and adds and removes a
member. The platform alone decides who may, and its refusal of a change
to the tree keeps its code. A server that gives no parent shows every
team at the top.

A bot is talked to in Chat alone
([ADR-0365](./adr/0365-a-bot-is-talked-to-in-chat-alone-and-bots-lists-every-bot-of-a-space-in-one-table-whose-row-opens-the-profile-the-chat-header-opens.md)).
A row of a bot of this PC ends in a ⋯, which a right click and a long
press open too: Pause or Start, and Delete, which its profile asks
about. Its details are drawn by one component (`BotProfile.tsx`): a
panel beside the chat, opened by the bot's name in the Chat header, and
beside the table of an organization's Bots; and a page of the bot's own,
opened by a row of the person's own Bots
([ADR-0435](./adr/0435-my-bots-opens-a-bot-on-its-own-page-and-the-chat-keeps-the-panel.md)).
They hold its look, name, state, where it runs and which AI runs it, with
who says so; Chat, which opens its
chat; Check tasks now, which sends it a chat with a fixed instruction to
look at its tasks, none of the owner's own words, so what it gives
another then is held
([ADR-0377](./adr/0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)),
a cluster bot's profile too, and no engine's sign-in holds it back, the
press being the owner's own; Pause, Resume or Don't pause; in an organization's Bots, its
registration; Work (the task in hand with its steps and, beside it,
the items its workers and subagents work on, each unfolding the tools
it called
([ADR-0302](./adr/0302-the-work-tab-lists-the-items-of-a-bots-workers-and-subagents-as-the-daemon-reports-them.md),
#2832); the automations that run next; the tasks and items done; each
quotable into the chat where the panel is beside it); and its settings
as sections that unfold (instructions, memory, model, workspace,
connectors, who may reach it, restart and delete). The page shows them
under the tabs Doing, Skills and Settings, with Pause in Settings, and
a line above it goes back to the table. The panel beside a chat says how
many skills the bot has, which opens the page's Skills tab
(`botSkills.tsx`). The panel takes focus as it opens, closes on Escape
outside a field, and gives focus back to the row or header that opened
it.

The Store is an icon at the column's foot that opens the shop window
for the
person and not for an organization
([ADR-0272](./adr/0272-the-desktop-and-the-console-show-the-store-as-a-shop-window-a-product-an-order-and-my-orders-and-an-organizations-products-read-from-the-platform.md),
#2810): Browse and Your orders in a pane of the screen, and beside it the
shop window, a product, or an order with its steps, conversation and
result. An organization's Products screen is the
maker's side: a work board, the received orders and the promotion, all
read from the platform. The shop window filters by kind and says how long a
product takes, a product shows its chain and the maker's counts, an order
form attaches documents, and an order says whose turn it is and offers its
files to save; the maker side states a product's kind and duration and
hands result files over ([ADR-0275](./adr/0275-an-order-carries-attached-documents-and-result-files-a-product-carries-a-kind-and-a-duration-and-the-store-shows-how-it-is-made-and-whose-turn-an-order-waits-for.md)). The count beside Store is the open
items on its products' boards, read from the platform; the hub's own
product and order screens are gone.
**Decided, not built: the maker's side leaves the app for the console**,
and the count with it; the Store and a person's orders stay
([ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)).

The app opens on Chat where the PC has a bot, in the hub or at the
daemon. Where it has none, or the bot service is off and the hub holds
none, it opens on one field that names the first bot (`FirstBot.tsx`,
ADR-0364 decision 5): the bot is made from the name alone, on the
first engine installed that a bot can be made on and the default
workspace, with a look drawn at random. Where the service is off, the same press turns it on first,
and where it cannot, the screen says to turn it on and offers the
button again. The Claude sign-in is asked after the bot is made, with
Later, and its chat opens either way. Where the hub cannot be read, the
app opens on Bots. In a build with the device connection, a PC with no
bot opens on Chat where another PC of the owner's is connected, and
where none is, the first bot's screen also offers the way to Settings >
Devices.

Bots holds one table of the space's bots, and its "New bot" opens the
form that makes one. It asks for a role first: nine cards, eight roles
and one the person writes. The roles' words are one file the console can
share (`lib/design/src/roles/`), and so is the form. A role fills the
name and the instructions alone. It suggests connectors, two skills of
the public list and a first automation, none of them selected, and the
bot gets only what the person selected: a connector is given to it, a
skill of their own added from the list is switched on for it, and the
automation is made allowed the results the role names for it and the
tools of each selected connector its task works with, never mail. A line
under the automation says so before it is selected, from the same lists.
The tools are read from the list the automation form picks other tools
from; where a connector's are not in it, the automation is not made, and
it counts as a part the bot did not get. Choosing another role refills
what the person did not edit. A suggested connector the owner does not
keep is offered with Connect where the app can sign in to it, which is
GitHub, and is not listed otherwise. Slack is not suggested: it is an
organization's bot's. A suggested skill the person selects is added from
the public list for the new bot alone; one they keep already is switched
on for it under the same row, and one given to every bot is not
suggested. None is suggested from a list that nothing can be added from.
The form also holds the AI account and the model, and behind "More
settings" what the bot is for, the engine, the model its tasks run on,
the sites it may reach and whether it keeps its files and memory. What
it is for, where the person writes none, is the role's line, or the
first line of the instructions for a role they wrote; the instructions
are its SOUL. A name another of their bots holds is refused on the form.
Creating the bot opens its chat. Where the bot was made and something
selected could not be given, its page opens instead and says which, with
Try again, which gives that alone and makes no second bot.
A row of the table has a checkbox, the name, the state the AI and where
it runs; the chosen bots of this PC start or pause together from a
toolbar over the table, which names a bot it could not change with the
reason. Each Bot shows one state, which `frontend/src/bots/state.ts` picks
from its stop flags, its activity and the daemon's `Available`
condition. The page asks for the list again 5 seconds after each answer.

Which AI runs a bot is said as its model alone
(`frontend/src/bots/botAI.ts`,
[ADR-0412](./adr/0412-a-screen-says-the-model-a-bot-runs-on-alone-and-not-that-its-pc-reported-it.md)),
in the table, the profile, the organization's People and beside a chat's
Send. A bot of this PC says what it declares to the place and any other
bot what garam answers. A bot with no model set says the engine's own.
Where a bot runs is "This PC" or "Organization cluster", and nothing is
said of where for one that neither this PC holds nor a cluster runs.
How it is isolated is said only where this PC holds it.

A row opens the Bot's page, or in an organization its profile: its
state, its current task, and the tasks it finished in the daemon's last
24 hours with their outcomes and links, which open in the system's
browser. A link whose title or address stands in the task's summary is
made of those words; another follows the summary. Opening a row changes
nothing; the stop, start and restart are in the profile, the start as a
button on a paused Bot's state and the others in a menu. Pause and
restart ask in a dialog first. A pause waits for the current task unless
the person chooses now, and the shell then offers an undo, which is a
start. The daemon's API has no restart: the core stops the Bot at once,
waits the 5 seconds in which the daemon takes a stopped Bot from its
host, and starts it. If the app ends in that wait, the Bot stays
stopped.

A person who is signed out is offered the sign-in at the column's foot.
The
page shows the grant's code and opens the page that approves it in the
system's browser; cancelling ends the wait in the core. Signed in, the
account menu at the column's foot shows the person's nickname and
organizations, which the core reads from the public API, and signs out.
There is one sign-out, which leaves no login on the PC whether or not
garam was reached
([ADR-0479](./adr/0479-a-desktop-has-one-sign-out-which-leaves-no-login-on-the-pc-whether-or-not-garam-was-reached.md)).

garam can end a sign-in from elsewhere. Where it refuses both the
access token and its refresh, `lib/session` marks the entry ended, and
the app opens the sign-in screen, which says so. A garam that is not
reached ends nothing, and the person stays signed in. Nothing kept on
this PC is deleted for an ended sign-in.

A bound call that panics rejects in the page rather than ending the
app, and the page puts it in its own words; the core logs the panic.

A screen that fails while it is drawn takes its own pane and not the
window: the menu stays, the pane says it cannot be shown and offers to
open it again, and going elsewhere leaves it. The page sends the core
the screen's name and the error's kind, which the core logs; the error's
message is not sent.

Its tokens and stylesheet are `lib/design/`'s, built by Tailwind's Vite
plugin, and it follows the desktop's colour scheme.

`garam-desktop` and `garam-desktop/frontend` are two modules in
`tooling/ci/modules`; the core embeds the page's build. The core links WebKitGTK: Wails v3.1.0 builds
against GTK 4, WebKitGTK 6.0 and libsoup 3 by default, which
`make -C garam-desktop system-deps` installs on a runner and names
elsewhere.

## When the daemon cannot be read

The bound list answers a state, and the page shows one screen for each
in place of the dashboard:

- **Down,** where the socket does not answer: the work is not lost, and
  a button starts the daemon, the person's own `systemd --user` service
  (garam-bot ADR 0100) that the package has enabled for every account
  (ADR-0359). The core runs
  `systemctl --user enable --now garam-bot-daemon.service`, which asks
  for no password; the app holds no privilege of its own. Where it
  fails, the page gives the command to copy. The core does the same
  once by itself as the app opens, where systemd says the unit is
  enabled and was never started in this login, as right after an
  install; one the person stopped, disabled or masked, and one whose
  start failed, waits for the button.
- **An earlier system service's state,** where the core would start the
  daemon and finds `/var/lib/garam-bot-daemon` while the person's own
  state folder holds nothing: the core starts nothing and the page asks
  first. "Move them" stops the person's daemon, makes their state folder
  theirs alone, runs `pkexec garam-bot system-state move <folder>`,
  which asks for an administrator's password once, copies the old state
  as root and turns the old service off, and then starts the daemon.
  "Start without them" starts it with its own state and marks that
  folder, so the move is not offered again. Either way the old state is
  left in place (garam-bot ADR 0100 decision 4).
- **Not admitted,** where the socket refuses the person or the daemon
  answers `forbidden_peer`: the page offers to allow the account, and
  the core runs `pkexec garam-bot admit <uid>`, which asks for a
  password once. On success the app reads the place again; where
  `pkexec` is missing, refused or fails, the page gives the reason and
  a retry, and asks no further on its own. Admitting needs no restart
  and no new login session: the daemon reads who is admitted live and
  lets each one reach its socket by an ACL entry (garam-bot ADR 0057).
- **Unsupported,** where the daemon's releases are outside what the app
  requires: the page says whether the app or the daemon is the older
  one to update. The app updates neither itself.

## Notifications

While the app runs, the core reads the list every 5 seconds and sends a
desktop notification when a Bot stops responding or fails to start, and
for nothing else. It sends one per change: a fault that lasts is not
repeated, and what the first read finds is not announced. Which of the
two a Bot has is decided in `internal/place/` and carried to the page,
so the screen and the notification agree. Clicking one raises the
window on that Bot's profile in Bots. They go through Wails'
notification service, over D-Bus on Linux; where that service does not
start, the app runs without notifications and logs why. A notification
server without actions can report a dismissal as a click.

Which kinds are raised (chats, bot faults) is the person's
setting, kept with the account (`preferences` of the user,
garam-server's `users.md`) so it follows them to any computer. The core
reads it before it tells anything, again every minute so a change made
elsewhere is honoured here, and at once when the person saves one in
Settings › Notifications (`app.NotifyGate`). The notifiers still read
and claim what they find, so a kind turned off is dropped, not held
back until it is turned on. Until the account has answered, as when the
app starts offline or signed out, every kind is raised. Signing out, or a session that has ended, forgets the
settings, so the next person does not inherit them. A change sends the
one kind that changed, so it does not undo another made at the same
time.

## Language

The page's words are English in `frontend/src/messages.en.ts` and
Korean in `messages.ko.ts`, a record of every English word, so a word
missing from Korean fails the type check. `i18n.tsx` holds the choice
(`en`, `ko` or `system`) and gives a component its words through
`useT()`; with no provider the words are English. The choice is kept
with the account (`preferences.language`, garam-server's `users.md`) and
this PC keeps a copy in `localStorage`, which the first screen uses
before the account has answered and which stands where it cannot be
reached; signing out forgets the copy, so the next account does not
start in this one's language. A language chosen with no account signed
in is this PC's own, kept apart from the copy, and applies again
whenever no account is signed in. `system` is Korean where the
computer's language is Korean and English otherwise. Every screen is worded through `useT()`. The canvas editor's
validation texts do not carry words: `canvasProblem` returns a
`CanvasProblem` (a word and the values that fill it) and an image the
page refuses throws `ImageRefused`, which `CanvasEditor` words with `t`;
the words are `canvas.problem.*` and `canvas.image.*` in
`messages.docs.en.ts` and `messages.docs.ko.ts`.

An error the core returns reaches the page worded by a code. The core
names the refusal with `errorx.NewWithCode(kind, code, message, params)`
(or `WrapWithCode`); `app.MarshalError` sends `{code, params}` as the
error's `cause` through the Wails binding, to which every service is
bound with `app.Bound` (Wails gives a bound method's error to its
service's marshaler only), and `message(error, t)` words
`error.<code>` where `messages.shell.en.ts` has it. An error with no
code, or a code with no words, shows the core's English message. To add
a code: give the sentinel or call site a code, add `error.<code>` to
`messages.shell.en.ts` and to `messages.shell.ko.ts`. Params fill the
words' placeholders and never hold a secret or a token, since they
leave the core as they are.

## The two paths

- **The PC's own place:** `garam-desktop/internal/place/`, built: the
  client of the daemon's local API, interface 12 in garam-bot's `api`
  module. It finds the socket as that specification's T-2 says, reads
  `GET /daemon/versions` first, and reports an unsupported release as
  unsupported, never as a daemon that is down. Its tests run garam-bot's
  client suite against the suite's scripted daemon, and list Bots from
  garam-bot's reference daemon, which they serve in the test's process.
  It reads, watches, claims, deletes, stops, starts and restarts.
  It creates a Bot or a WorkspaceClass and replaces one at the
  revision it read. It reads one Bot whole, since a list's Bot carries
  no spec, and it lists WorkspaceClasses; each Bot
  and class it answers carries its owner, origin and revision. A Bot
  also carries its activity, whether a stop after the current task is
  pending and its `Available` condition. A stop waits for the current
  task unless the caller asks for now.

  A bot the app makes is the place's own object (owner `cluster`,
  origin `api`), written from the form's two parts: the definition
  (role, instructions, harness) and the work environment (internet,
  files lifetime, size), with the image and runtime shown and not
  written (IMG-1). A name any Bot of the place holds, the app's or
  garam's, is refused. The `standard` WorkspaceClass is created when
  the place holds none, and one it holds, from a file or from the app,
  is left as it is. A daemon that answers that it knows no such kind
  gets none. A bot the app writes names its class, the form the
  daemon's release before reads
  ([ADR-0442](adr/0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)).
  Where a bot names none, the app takes its kind from the workspace the
  daemon answers for it, and keeps what its template states of its
  resources when it changes the bot.
  A change asks for a stop after the current
  task, waits until the Bot has stopped, which is when the task has
  ended, then replaces the Bot at the revision it then has (the
  pending stop moved it) and starts it again, so the task in hand is
  not cancelled (garamsh/garam#2514). A start while it waits cancels the
  stop and the Bot is left unchanged, as is a Bot whose wait the app's
  quitting ends, which the app starts again on the spec it had. Changes
  of one Bot run one after another; one asked of a Bot that is being
  deleted, or is stopping for a pause, is refused, so it never undoes
  either: the forms of a pausing Bot are disabled and say so. While a
  change waits (`PlaceService.ChangePending`), the Bot's profile says so
  and offers to cancel it (`PlaceService.CancelChange`, which leaves
  the task running and the Bot on its old spec) apart from stopping
  the task now. A Bot that was stopped stays so. The page lists
  the engines of the catalog, each with what this PC lacks to run it,
  changes a bot's engine through `ParticipantService.SetEngine` so the
  hub's record follows, and asks before the change, saying it restarts
  the bot after its current task. The New bot card lists the
  engines this PC holds under More settings. Both show an engine the
  catalog names no host for, pi and Antigravity, as not ready and it
  cannot be picked: a bot given no sites could reach no model on it
  (garam#2635). A delete stops
  the Bot after its task and deletes it once stopped; a start before
  then undoes it, and an app that quits first leaves the Bot stopped.
  Neither touches a Bot read from a file or owned by another.
  `internal/app/`'s `PlaceService` binds the list, the whole read, the
  create, the change, the delete, the stop, the start and the restart.
  Where the daemon is too old to stop after a task, the bound stop answers that as a
  value, which the page reads.

- **The whole account:** `garam-desktop/internal/account/`, built: the
  client of garam's public API through `lib/platform-sdk-go/`, signed
  in as the issuer's native client `desktop` by the authorization code
  with PKCE (ADR-0340) with a session of its own. It reads the
  endpoints from the issuer's discovery document, listens on a port
  of `127.0.0.1` the system picks for `/callback`, opens the
  authorization request in the system browser, and takes one return
  of its `state` and the issuer's `iss`, or closes after ten minutes.
  It redeems the code with the verifier, checks the ID token against
  the issuer's key set and its `nonce`, and refreshes at the issuer's
  token endpoint. The flow is `lib/session/`, which `garam-cli/` links
  too for the device grant it keeps. It lists the places of every organization the
  person belongs to (organizations, then each one's installations,
  then each installation's instances), the Bots declared at a place
  (the declarations of kind `Bot`), and reads whether a Bot can take a
  message from `getBotAvailability` (ADR-0197), held for a change by
  the route's long poll of 50 seconds. A declaration's identifier is
  the `{bot}` the route names. `internal/app/`'s `AccountService`
  binds these and the sign-in for the page, which receives the code
  and the page to approve it on and never the device code or a token.
  Its tests run against a fake of the API's routes the core calls;
  none runs against garam's own stack.
- The packages import neither each other nor the other's module, and a
  test fails the build when one does.

## Engine accounts

`internal/place/` lists, orders, renames and removes the accounts of an
engine over interface 12 (ACCT-1 to ACCT-4, bot ADR 0070) and says which
is in use (ACCT-10, ACCT-11, bot ADR 0114), and
`internal/app/`'s `EngineAccountService` binds them. Settings > AI
accounts shows a card for each of `claude-code` and `codex`
the place keeps accounts of, and a row for each account. A daemon older
than release 0.10.0, or a place that keeps no accounts of an engine,
shows nothing for it, save that Claude Code's one login on the PC is
then signed in as before. An engine whose accounts could not be read
keeps its card, which offers to read again. The screen does not rename
an account.

The screen draws what the daemon answers and nothing else: the account
in use, a "Switch" on each other one, the two usage limits of an account
(`usage`, release 0.31.0), and the setting that has bots go on with the
next account at a limit, each engine's in its card where the engine has
more than one account (release 0.48.0, bot ADR 0136). Claude Code's is
on until the person turns it off. Every other engine's is off until they
turn it on, which the app asks about once on each PC. While an engine's
is on, a row's menu and a drag handle order its accounts. As it starts,
the app settles Claude Code's where the daemon answers `unset`
(`frontend/src/auth/autoSwitch.ts`): off where an older app's mark says this
PC was asked to turn the one switch on, or this app's says it was turned
off, or the marks cannot be read, and on otherwise. A daemon older than release 0.48.0 shows no
setting, and the menu orders the accounts. One older than release 0.34.0
answers no account in use either: the screen then shows no badge and no
"Switch", and such a daemon moves on by itself in that order.

Under the accounts of `claude-code`, a row names the cloud that the
person's own `~/.claude/settings.json` sets Claude Code up with (bot ADR
0137): "Microsoft Foundry" and the resource with "API key", "Amazon
Bedrock" with the profile and the region, or "Google Vertex AI" with the
project and the region. `internal/claudesettings/` reads the settings it
names from that file, writes nothing, and says of a file it cannot read
only that; there is then no row. Where the settings of Bedrock or Vertex
AI name a sign-in, an address or a value the app does not take, the row
says that the cloud cannot be used, why and by which setting, and no
other profile or sign-in is taken in its place. `CloudService` lists it,
and the page reads it with the accounts. "Switch" on the row has every
bot on Claude Code run on it, also one made or moved to Claude Code
later; the accounts then show none in use, and "Switch" on one of them,
or "Stop using" on the row, has the bots run on the logins again, and
"Stop using" drops the key the app made. No bot goes to it or leaves it
by itself. A bot moved to another engine is on it no more, and one given
a model key of its own runs on that alone. While it is in use and the
settings no longer name it, the row says so and the bots wait; where
they name another resource, region, project or profile, the row names it
and the bots move to it on the person's "Switch" alone. Beside a daemon
that does not know how to run a bot on it, one older than 0.49.0 for
Foundry and than 0.70.0 for the other two, the row has no "Switch". On
Bedrock and Vertex AI the row says that the bots can use every model the
cloud account can. Models the settings name anew reach a bot whose
session is open within 10 minutes, before its next message.

`internal/cloudkey/` makes the key of Bedrock and Vertex AI from the
sign-in the person has with the cloud's own tool, with the makers' own
libraries, and keeps it in memory. Making it runs the
`credential_process` of the AWS profile, where the profile has one, with
no press, as AWS's own tools do. The app looks at the key every 4
minutes while the bots run on the cloud and makes the next 10 minutes
before it ends. Where the sign-in ended, the bots wait and the row says
so, with "Sign in again" where the settings name a command for it, which
runs on that press alone, and with a word to sign in at a terminal
otherwise.

What the person sets up themselves is, by the names Claude Code
documents, at least one model and: for Foundry a resource and its API
key; for Bedrock a region, and a profile they are signed in to or a
bearer token; for Vertex AI a project and a region, and `gcloud auth
application-default login` or a file of credentials. A sign-in with
Microsoft Entra ID and `awsCredentialExport` are not taken, and neither
`CLAUDE_CONFIG_DIR` nor a managed settings file is read. An
`AWS_PROFILE` set in a shell alone is not seen, so the profile `default`
is taken, which the row names.

All of this is read and made by the app, on the Mac or Windows side
where the bots run in garam's Linux: the bots are given stand-ins alone.
None of it was tried with a real account of Foundry, Bedrock or Vertex
AI, and the commands of the settings, which run with `sh -c`, were not
tried on macOS.

A bot's profile shows, under its model, the account the bot runs on,
where its engine has more than one. A bot whose own list
(`spec.agent.accounts`) leaves the account in use out stays on its own;
the row says so and offers to follow the account in use, which empties
the list after the bot's current task. So does the row of a bot whose
list names removed accounts alone, also where one account is left.

Where no engine named when a limit ends (interface 12's `restGuessed`,
release 0.42.0), the row and the bot say that the limit is reached and
show no time. A message that failed as the key's balance is spent says
so in the chat (`balanceEmpty`).

The first message a bot handles on another account after a limit, and
the first one it completes back, say so in one line under them (interface 12's
MSG-13, release 0.35.0). The hub keeps the account's name with the
message's task, on this PC alone, and keeps it as a record of the run
where the account is removed later. A switch the person made is not
said.

A card of an engine with no login holds only "Sign in". Elsewhere "+"
adds a further account of Claude Code (the session's account `new`,
ACCT-5, release 0.11.0), and a row's menu, which a right click opens
too, signs its account in again or disconnects it after a confirmation;
the engine's own login is not disconnected.

A sign-in opens the address its session answers in the system's browser
and shows, under the row, the one-time code of a device sign-in or a
field for the code the sign-in page shows. A pasted code is sent at
once, passes through the core in one call and is kept nowhere. After a
code that is not taken the page starts another session and says so. A
sign-in is cancelled by its button, or by Escape while the keyboard is
in its step, and the accounts are read again after it. Where the daemon
answers a start that one already runs, the page cancels it and starts
the one asked for, unless that attempt was itself given up. A session
the daemon ends by itself is read again every 2 seconds, and the
accounts are read again once it succeeded. An answer of a session the
page no longer waits on is dropped. A failed read or change
is one line in the app's words; what the daemon said goes to the
console alone. A person the daemon does not answer logins to
(`login_forbidden`, T-5) reads that only the PC's owner signs accounts
in.

Where the daemon names folders that records of earlier runs stayed in
(ACCT-8), a button at the bottom opens them in the system's file
manager. The page writes no folder's path and names none: the core opens
the folders the place answers.

A Bot whose Available condition has the reason `AuthExhausted` shows
the daemon's message as its sentence.

On the first-run card, a place that keeps Claude accounts makes "Sign in
with another account" add one (`new`) beside this PC's login instead of
replacing it. An opencode bot is given no login and runs on a model key
alone, or on a free model of opencode's, which needs none (bot ADR 0138).
The card says so and has its model chosen before the bot is made, from a
list and never typed; a bot given a key is offered the models that key
allows, as `provider/model`, and the free ones. A free model is said to
be one whose provider may use what is said with it. The model of a bot's
tasks is offered of the same sort as the bot's own, since a bot reaches
either. Under a message to one that has no model
or no key, the chat says to choose the model and give its key. For an
engine the owner signs in to with its own command, the card names that
command. The app hands the daemon no login: Claude Code and Codex
run on the login the person makes once for each account in a folder of
the daemon's, which every bot of the account shares and which holds no
conversation (garam-bot ADR 0109), and garam keeps, copies
and puts in no subscription token (garam-bot ADR 0097, and
[ADR-0348](./adr/0348-the-desktop-hands-the-bot-daemon-no-engine-login-and-a-desktop-bots-engine-runs-on-the-pcs-own-login.md),
which supersedes ADR-0306, #2994).

A bot made where the PC's default workspace is a kind that works apart
from the PC (a microVM, when one returns) works
inside that workspace, so its Claude Code signs in there
(interface 12 LOGIN-11, ADR 0079). The first-run card then shows no place
sign-in; once the bot is made, the step "Sign in to Claude for <bot>"
starts a login session that names the bot, opens the address the session
reports, takes the code the page shows and passes it to the daemon
without keeping it, and shows the result. While the bot's workspace is
not running (`notReady`) the step asks again every three seconds. "Skip
for now" leaves the step; the sign-in can be made later.

Several bots may sign in at once, and the login's one `session` shows
only one of them. The step therefore follows its own bot's session by the
entry of the login's `botSessions` that names the bot (LOGIN-12, interface
12 release 0.16.0), reads the address it opens from that entry, and falls
back to `session` against a daemon that lists none.

## Sign-ins the bots wait for

At a place whose bots run on login folders (bot ADR 0109), the daemon
names on each account the sign-in it asks for and the bots that wait for
it (interface 12 ACCT-6). The page reads the accounts of `claude-code`
and `codex` every 10 seconds. The chat of a waiting bot shows
one line with "Sign in" under its last message, and the settings button
carries a dot. The line and the settings row are one sign-in, so a
session started in one shows in the other. Nothing opens by itself, and
an account the daemon is not sure of (`mayBeNeeded`) is not asked for.

The hub keeps the daemon's reason of a message with its task (MSG-12).
A message says nothing under it while the chat shows that line; one that the login's
end stopped partway says so and offers no "Send again", which could do
a thing twice. A daemon older than 0.33.0, or with no login store, names
no waiting bot: there the chat of a bot with no model key of its own
shows the same line where the place holds no Claude login, and "Sign in"
opens Settings > AI accounts. Where Claude Code is not installed the
chat says how to install it and shows no line. Where the daemon says it
is too old for a sign-in (`unsupported`), the line asks for the update
instead.

## Signing the bots in to Claude

`internal/place/` reads the place's `claude-code` login and starts,
answers and cancels its session over interface 12 (LOGIN-1 to
LOGIN-8), and `internal/app/`'s `LoginService` binds it. Claude Code is
the one engine of the catalog the place signs in to; the others are
signed in to by the owner running the engine's own program, as the
catalog names it (ADR-0226). The token a
sign-in makes never reaches the app: the daemon writes it to the
place's login store (LOGIN-4, LOGIN-7, ADR 0058).

- The state is the daemon's, from Claude Code's own status command
  (LOGIN-2, interface 12 release 0.26.0). On `missing` and `expired` the
  chat of a bot on this PC's login, by its one line (§Sign-ins the bots
  wait for), and these screens offer the sign-in. On `notInstalled` they
  say Claude Code is not installed, show its official installer's
  command and guide with a "Check again" button, and offer no sign-in;
  the app installs nothing. The screen of a PC's first bot shows the
  same, and so does the Claude card of Settings > AI accounts.
- Codex counts as installed where every command a bot of its runs is on
  the system's paths, `codex` and `codex-acp`: a bot's workspace finds
  none of them in the home folder. opencode is the system's `opencode`,
  else the program its official installer puts at
  `~/.opencode/bin/opencode` (bot ADR 0157), and the app asks that file
  which models need no key. A link of the system's that leads out of the
  home counts, since the daemon may be shown where it goes. Where a PC
  has it only somewhere a bot cannot use, the app on Linux says where to
  install it, and to install it again where what is at the installer's
  place is refused.
  Claude Code is the system's `claude`, else the one its official
  installer links at `~/.local/bin/claude`, whether or not that folder
  is on the app's `PATH`; a bot reads that one file and cannot change
  it (bot ADR 0099 decision 1). The catalog and the daemon read one list
  for it (`bot/api/engineprograms/`), which looks for the files and
  runs none.
- Where the catalog holds Codex as lacked, its card shows the npm
  command for what is lacked alone, OpenAI's guide and "Check again" in
  place of its accounts, and says whether the command is in a folder of
  the person's that bots cannot use. The engine choice of a bot says the
  same, and a sign-in the daemon refuses for it answers `notInstalled`.
  Where it holds Claude Code as lacked, the Claude card shows the
  installer's command in the same way, before the daemon is asked.
- A card that makes a bot names the engine the bot is made on, one
  engine or several. It shows how to install Claude Code where the PC
  lacks it, and Codex too where it has no engine, and then makes no bot
  that would work on this PC.
- The step is in Settings > AI accounts, where the daemon keeps no
  Claude accounts, and in the card that makes a bot. The list of bots
  and a Bot's profile show none, since a chat and Settings do.
- In the card that makes a bot, signed in, it offers this PC's login or
  a sign-in with another account, which replaces it: the place holds one
  login for every bot. It does not create a bot while the login is
  missing or expired.
- The step starts a session and opens the address the daemon answers in
  the system's browser, with a button to open it again. The person
  pastes the code the sign-in page shows, and the step shows the state
  the daemon answers: verifying, signed in with the account, failed
  with the daemon's message, cancelled or expired. A session still
  starting or verifying is read again every 2 seconds. A failed
  session is started again; a session takes one code (LOGIN-6).
- While a sign-in to Claude waits for its code, here and under an
  account's row or a chat's line, a link changes it to one to a Claude
  Console account, and says that its use is billed: a session with the
  `method` `console` is asked for (interface 12 LOGIN-13, bot ADR 0137),
  and the running one is ended once the daemon says it is busy with it.
  A daemon older than 0.45.0 keeps the one that runs, and the page says
  that it has to be updated. The link of a sign-in to a Console account
  leads back to the usual one. A wrong code keeps the method, and so does
  a new sign-in to an account whose `method` says it was signed in to so
  (ACCT-1), whose row says "Console" under its name.
- The code is held in the page's field until it is sent, which empties
  the field first, and passes through the core in that one call. It is
  in no log, no store, no event and no error the app keeps or shows.
  Wails logs a bound call's arguments at debug level only, and the app
  sets its log level to info.
- A daemon older than 0.4.0, one started without a login store (a 404
  of the login) and one that serves the login to another account (403
  `login_forbidden`) are answered as states, not errors, and the step
  says why it is unavailable.
- Its tests run garam-bot's reference daemon in the test's process,
  with this account as the place's owner, and use the reference's
  stand-in harness for the code.

## Where a bot works

ADR-0220 makes the host sandbox the default, and
[ADR-0351](./adr/0351-the-desktop-offers-no-container-as-a-workspace-kind-and-shows-no-choice-while-the-host-sandbox-is-the-only-one.md)
leaves it the only kind: a container is no kind of the desktop, and a
microVM is none in the first release, as no provider on a PC takes one;
it comes back as a provider of its own (garam-bot ADR 0095 decision 1,
#3007, #3034). The app keeps the device that sets the kind per bot and
for the PC, and draws no choice while one kind is all there is.

- A bot's workspace kind is `host-sandbox`. A
  bot that names none follows the PC's default; one that names a kind
  keeps it. The PC's default is kept by the core in the participant
  database and starts as `host-sandbox`. Store migration 0056 has a
  bot that named `mvmd` follow the default, and a default of `mvmd` be
  `host-sandbox` again; migration 0058 does the same for `container`.
- Settings > This PC says that bots work in an OS sandbox on this PC,
  and the bot's screen draws no workspace select; the isolation display
  reads "OS sandbox". A second kind brings the selects back with no
  change to the page, which lists the kinds the core answers.
- The daemon declares the kind in the Bot's workspace class. A change
  of kind re-declares the Bot through the wait the app takes for any
  edit (it stops after its current task, then starts on the new
  declaration), and the app says so before the change is made.
- A change of the PC's default re-declares each bot that follows it,
  and only those. Settings > This PC shows how many bots restart
  before the change is kept, and the core refuses a kind this PC
  cannot run.
- Running with no sandbox is a developer-mode setting and is not a
  kind. **Decided, not built:** it becomes a setting of each bot, which
  root keeps and no declaration names, and developer mode goes
  ([ADR-0451](./adr/0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)).
- **Decided, not built: macOS and Windows.** There a bot works in the
  same sandbox, inside a Linux of garam's own: a virtual machine on
  macOS, a WSL 2 distribution on Windows. That Linux has no folder,
  screen, clipboard or saved login of the PC, and isolation cannot be
  turned off. The app starts without it and says that bots are not set
  up. The app without bots is built first
  ([ADR-0477](./adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)).
  The app is to learn which system to have from one signed list at a
  fixed address: it takes none numbered below the highest it took, and no
  new system from a list past its date
  ([ADR-0487](./adr/0487-the-signed-list-of-garams-linux-is-one-file-replaced-in-place-numbered-and-expiring-with-its-files-licences-and-sources-at-paths-of-its-own.md);
  `packaging/linux-system/README.md` holds the list's form). The source
  of every package is published beside it and kept while a system that
  holds it can be had
  ([ADR-0493](./adr/0493-the-sources-of-garams-linux-are-published-beside-it-once-by-name-and-version-and-kept-while-a-system-can-be-had.md)).
- **Not built:** "This desktop" is an environment a bot can be made
  with, beside the OS sandbox, which stays the default. It is no
  workspace kind: the engine stays in the host sandbox, and the bot
  gains the `screen-this-desktop` target, driving the person's Wayland
  session through the portals
  ([ADR-0366](./adr/0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md);
  [screen-targets.md](./screen-targets.md) holds the confirmation, the
  indicator and the stop key).

  **The engines there are their makers' files, which the daemon is to
  fetch when the person asks**
  ([ADR-0502](./adr/0502-on-macos-the-daemon-fetches-each-engine-from-its-maker-when-the-person-asks-by-a-list-garams-release-carries.md)).
  The list of them and the code that fetches by it are in garam-bot
  (`bot/internal/engines/`). A daemon given `--engines-dir` serves the
  engines, fetches one when the place's owner asks and runs its bots on
  what is there, and turns no bot's isolation off
  ([ADR-0503](./adr/0503-a-daemon-that-fetches-the-engines-turns-no-bots-isolation-off.md));
  Codex is one engine of four files, with the program it runs tools in,
  codex-acp and the Node that runs it. The unit in the Linux of a Mac
  names the folder, on its work disk, and the app offers an engine from
  where one is lacked. The app draws the maker, license and terms the
  daemon's list gives. Where the daemon does not answer, reading the
  engines fails and the screen asks again, rather than counting them all
  as lacked; where it is of an earlier release, the screen says to update
  garam. A Linux PC keeps the engines the person installs.

## Where a bot lives

A personal bot lives on its owner's PC alone
([ADR-0323](./adr/0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md)).
An organization's bot lives on a cluster the organization registered or
on a desktop connected to it, with no default cluster offered
([ADR-0325](./adr/0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md),
#2996).

- A bot made on this PC runs on this PC, and its screen offers no other
  place: the platform has no route that places a person's bot on a
  cluster (garam-server#24).
- The new bot card says that a bot kept running is an organization's,
  and that an organization of one will do.
- The core keeps no record of where a bot lived. A placement made by an
  earlier release was the platform's, which deleted it with the routes,
  so nothing on this PC is moved back.
- My bots also lists the bots garam holds a record of for the person's
  other PCs, by name and PC, and deletes a record after asking. The core
  refuses to delete this PC's that way. The bot and its files stay on
  its PC, and a delete garam did not answer is said to be unknown.

## What it holds and what it must not

- It holds the person's session and the key it is bound to in the
  Secret Service keyring, under the reference `desktop-session/credentials`
  in the service `garam-desktop`, and nothing of the daemon's state
  beyond the process's memory. No credentials file holds it. A PC where
  no keyring answers keeps the session in memory alone and the person
  signs in again at each start. The app deletes the
  `~/.config/garam/desktop/credentials` an earlier release wrote, and
  its lock, at start, reading neither: that session has no key, which
  the platform no longer takes. Instances of the app that share the
  keyring take a lock file (`$XDG_RUNTIME_DIR/garam-desktop-session.lock`)
  around a refresh, so a refresh token is spent once. A quit starts no
  refresh and waits for one already sent, 30 seconds at most, since an
  answer lost would sign the person out. A rotated token
  the keyring refuses to keep stays in memory and is saved again at the
  next call; a keyring that cannot be read leaves the session in memory.
  A locked keyring is read as locked and not as signed out, and the
  session it holds is neither written over nor deleted. The keyring's
  password prompt is shown once at start and then only for a step of
  the person's own, and while it is locked the account's place says so
  with a button that unlocks it
  ([ADR-0385](./adr/0385-the-personal-cowork-takes-no-writing-while-the-keychain-gives-no-key-and-nothing-of-it-is-held-in-memory-as-if-kept.md)).
- The page holds no credential and calls no address: the core holds
  both. It reads garam's browser address only to have it opened.
- It holds no bot's token or connector's key, calls no workspace, bot
  process, model gateway or remote place, and calls no API the console
  and the CLI do not.

**The session is bound to a key** and kept in the keyring
([ADR-0367](./adr/0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)
decision 4). `lib/session` makes a P-256 key at sign-in, proves it with
a DPoP proof (RFC 9449) at the code's redemption and at each refresh,
sends again once with the nonce the platform names, and names the
session by the PC's host name. That session is the device a bot's token
is obtained from, lapses after 90 days unused, and is revoked to cut
this PC alone. The CLI's session is not bound and stays in its file.

**Where a secret is kept follows the system** (ADR-0477). What this
document and the hub's call the Secret Service keyring is that on
Linux, the Keychain on macOS (generic passwords of the service
`garam-desktop`, which iCloud does not carry) and, on Windows, a file a
reference under `%LOCALAPPDATA%\garam\desktop\secrets\`, named by the
reference's hash and locked with DPAPI for the account, the Credential
Manager holding no value past 2560 bytes. Neither macOS nor Windows has
a keyring the app unlocks: where the Keychain is locked macOS asks the
person itself, and a refusal is read as a locked keyring.
After a refusal the app asks again only at a step of the person's own,
as with a locked keyring on Linux. A Keychain item that others than the
app may read is made anew before a value is written to it. Windows keeps
the value from other accounts only: any program the same account runs
can open the files. A value that is kept and cannot be opened is said to
be so and is not written over until the person signs in again.

**Where the app's files are follows the system too** (ADR-0477), and
`internal/folders` alone says where. What this document writes as an XDG
path is Linux's:

| Holds | Linux | macOS | Windows |
| --- | --- | --- | --- |
| the hub's database, Cowork, what lies beside them | `$XDG_DATA_HOME/garam/desktop` | `~/Library/Application Support/garam/desktop` | `%LOCALAPPDATA%\garam\desktop` |
| the sign-in's credentials path | `$XDG_CONFIG_HOME/garam/desktop` | `~/Library/Application Support/garam/config` | `%LOCALAPPDATA%\garam\config` |
| the session's lock | `$XDG_RUNTIME_DIR` | `~/Library/Caches/garam/run` | `%LOCALAPPDATA%\garam\run` |

On Windows the secrets lie in the database's folder too, so that
nothing removes one and leaves the other. Only Linux reads an XDG variable. Windows keeps no mode that says who may
open a folder, so where Linux and macOS ask that the folder of a socket
be its owner's alone, Windows asks that the signed-in account own it.

The local hub changes this: it keeps its own records
in the person's data directory and its connectors' tokens in the
keyring, and calls the connectors' servers itself.
[desktop-hub.md](./desktop-hub.md) describes it.

- A personal space's Cowork is on this PC alone, in
  `$XDG_DATA_HOME/garam/desktop/cowork/` (`~/.local/share` where that
  is unset or relative), beside `hub.db`, the folder 0700 and its
  files 0600. It is `lib/cowork` pages, each sealed (AES-256-GCM under a
  per-page key derived from a 32-byte space key that the Secret Service
  keychain holds as `cowork-space-key/1`, the page ID, column and number
  bound in) in a file named by its ID alone: a page, each of its
  versions, a file's pieces, a chat room's log, the share state
  and the tasks held for the owner.
  No title, body, property or link is in a file or a file name. At the
  first start the markdown tree of ADR-0290 is read, sealed, read back
  and only then removed; a value with no slot is kept verbatim. With no
  keychain, an unreadable key, or a key missing over sealed files, the
  Cowork is locked: a person and a bot are refused every read and write,
  nothing on disk is read, written or removed, and the screen says so in
  one line with a button that has the person unlock the keyring and
  asks the keychain again, which opens the files without a restart, as
  unlocking it outside the app does. A personal chat and the Inbox say
  the same line, and an organization's chat says nothing of the person's
  keyring, though what is written there and not sent is then held only
  while the app runs. Reads are answered as locked while the keychain
  waits for its owner. An organization's Cowork and the chat go on
  ([ADR-0385](./adr/0385-the-personal-cowork-takes-no-writing-while-the-keychain-gives-no-key-and-nothing-of-it-is-held-in-memory-as-if-kept.md)).
  A damaged file is named in one line. The screens reach pages by ID.
- Files of any kind in Cowork are not built
  ([ADR-0387](./adr/0387-a-cowork-page-keeps-a-file-of-any-kind-sent-in-parts-one-registry-of-renderers-shows-it-and-what-runs-code-is-shown-from-another-origin.md)).
  A dropped file is still kept in its line as a picture of up to 400 KiB
  or as a name alone. What is decided: a file is a page the line links,
  sent and sealed in parts of 4 MiB, on this PC for the personal space
  and through the core for an organization; the core serves files to the
  screens on a loopback address of its own; the renderers are one
  registry in `lib/design`; HTML and SVG are framed without reach of the
  app; and a bot saves a file to its workspace and adds one from it.
  The rest of the desktop still reaches them through a projection onto nodes by path (`.trash` and `.memory` are
  two reserved pages), and a bot reaches them through `bottool`; moving
  those onto IDs is unbuilt
  ([ADR-0371](./adr/0371-a-personal-space-keeps-its-cowork-on-this-pc-as-pages-sealed-under-a-key-in-the-keychain-in-files-named-by-id.md),
  which supersedes ADR-0290).
- A file page's screens reach its bytes through one `FilePort`, which
  the desktop answers with bound calls and addresses of the core's own
  port
  ([ADR-0387](./adr/0387-a-cowork-page-keeps-a-file-of-any-kind-sent-in-parts-one-registry-of-renderers-shows-it-and-what-runs-code-is-shown-from-another-origin.md)).
  The personal space keeps a file of up to 500 MiB beside its pages, in
  pieces of 4 MiB sealed under a key of the file's own, which the page
  holds; a version names the file it had, and a `<id>.file.cw` of an
  earlier release is read as it is until the file is replaced. An upload
  is refused where the disk has no room for it, one nothing was sent to
  for 24 hours is removed, and the next start removes what a stopped run
  left unfinished. A locked Cowork reads and writes no file. An
  organization's files stay on garam, and the core relays their parts
  and ranges with the person's session. A shared personal page's copy
  gets no file: the line names it as a file on the owner's PC.
- The core serves those bytes on its own port of `127.0.0.1`
  (`internal/fileserve`), an origin that is not the app's, at unguessable
  addresses that lapse: one to read by range, open to the app's origin
  alone; one to draw an HTML or SVG file, whose answer carries a policy
  that lets its script run and reach no address; one to take a part's
  bytes, one `PUT` at a time. Signing out ends every address of the
  organizations, and a file that is deleted, locked or no longer shared
  answers no more. A frame of the app reaches no bound call: a runtime
  call needs a key the core hands the top page as it loads, and the
  page's `frame-src` is the file port alone.
- The app makes and shows folders
  ([ADR-0388](./adr/0388-a-cowork-drawer-is-a-top-page-whose-sealed-sheet-says-so-it-opens-on-the-list-of-what-it-holds-and-a-file-under-a-page-is-no-row-of-the-tree.md)):
  called drawers until
  ([ADR-0439](./adr/0439-a-cowork-drawer-is-called-a-folder-a-folder-may-be-at-any-depth-and-the-top-folders-are-the-menus-sections.md)),
  whose top folders are the menu's parts, as above: a
  folder stands at any depth but under a file or a page garam keeps, the
  core marks, keeps and orders them in both spaces, the tree makes
  one and takes files let go on its row, a file under a page is no row,
  "Move…" and the trash stand in a list's rows, and a move that changes
  who can see, or that an organization's server cannot answer for, is
  confirmed before it is made. An organization's pages are read as one tree, a level at a
  time where the server answers none or a tree at its bound, and the two
  controls that make a folder are drawn only where the listing says the
  server knows folders. The pages are read once more after files sent
  into a folder are all kept. The order picked for a list is kept on
  this PC; a list picked as a page's view is written on its sheet. In
  the Cowork the palette offers to make a folder and to make the open
  page one or a page again, and a folder's find button opens it on the
  pages below that one, matched by title or body: the core reads its
  own, and an organization's server is asked under that page. No mark
  is offered on a to-do, a schedule or a page in the trash
- A folder opens as cards or a list
  ([ADR-0440](./adr/0440-a-folder-opens-as-cards-that-draw-what-is-in-them-on-the-screen-that-shows-them.md)),
  the choice kept on this PC for each folder. A card draws a picture, a
  PDF's first page, a web page or the first lines of a page as it comes
  on the screen, six read at once at most
  ([ADR-0410](./adr/0410-a-cowork-sheets-views-do-not-change-what-its-page-is-and-a-to-do-or-a-schedule-is-never-marked-a-drawer.md)).
- A page under another is saved as that one's template, its markdown on
  that page's sheet, in both spaces; an empty page there offers it before
  the built-in ones. Saving over one asks first. A top page, a page in
  the trash and one under a page the person may not change are offered
  no saving.
- A chat room at `a/b` keeps its members, messages and meetings as JSON
  lines in the file `a/b` beside its node file; its members are the
  person and the bots they run. The room screen draws the talk and,
  beside it, the meeting on now, whose page holds the notes
  ([ADR-0293](./adr/0293-a-cowork-chat-room-holds-people-and-bots-and-its-meetings-keep-their-notes-in-a-meeting-page-whose-action-items-are-to-dos.md)).
  A meeting of the owner's wakes the bots it names when it starts,
  whatever their engines sign in with
  ([desktop-hub.md](./desktop-hub.md), ADR-0450 decisions 24 and 25).
- A page's body is written in `lib/design`'s line editor and saved
  whole over the version it was read at. There, and in the one textarea
  a room's composer and a meeting's notes are edited in, `#` links a
  page and `@` mentions the person or a bot, written as
  `[name](node:<id>)` and `[@name](person:<id>)` and drawn as chips;
  each node's screen lists the nodes whose body links it
  ([ADR-0298](./adr/0298-a-cowork-body-links-a-node-by-id-and-mentions-someone-by-id-as-markdown-links-typed-with-hash-and-at-and-every-node-lists-what-links-it.md)).
- A page, a schedule or a to-do has Share in its header, and Export
  (Markdown, PDF, HTML) and, in an organization, Publish in its `⋯`; a
  PDF is the HTML export printed. Sharing a personal page puts a
  copy on the platform, and while the app runs it keeps each copy in
  step every 30 seconds and after a Cowork change: a recipient's edit
  is merged line by line into the page, theirs taking the lines both
  changed, and the page goes up. What the two last agreed on is kept in
  `cowork-shares.json` beside the Cowork; the last share stopped
  deletes the copy
  ([ADR-0299](./adr/0299-a-cowork-page-is-shared-with-people-and-bots-an-organizations-page-is-published-at-a-public-link-a-shared-personal-page-keeps-a-copy-on-the-platform-and-any-page-exports.md)).
- **What others shared stands apart** under "Shared with you" below the
  pages, only when there is any: an organization's Cowork lists that
  organization's pages shared with the account, which open as its pages
  do and leave the tree, save one with pages under it, which stays in
  the tree instead; the personal Cowork lists the copies of others'
  personal pages, which are read, exported, commented and, where the
  share lets them, edited; what is typed is given up only at the
  person's word, through a refusal or the end of the share. An open copy
  is read again every 15 seconds: one no longer shared is taken back,
  and a read that does not get through says so over the text it had. The
  list is read as the Cowork opens and as the window regains focus;
  signed out it is empty, and a list that cannot be read is said under
  its name.
- **A page's comments are conversations held to its words**
  (`CoworkCommentService`,
  [ADR-0379](./adr/0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md)).
  An organization's page and one shared with the person keep them on
  the platform. A personal page keeps them beside it, sealed under its
  key in a file named by the page alone, deleted for good with the page;
  every write of the body carries their places. Comments made before a page is shared stay on
  the PC. While it is shared, new conversations begin on the copy and
  the page answers both, this PC's own marked as not shared. A caller
  reading, answering or changing a conversation of a personal page
  states which of the two holds it, and one that does not, or states
  what is not so, is refused: what this PC lacks is never taken to be
  the copy's. The last share stopped takes the page from its recipients
  first, then merges the copy's last body into the page, reads every
  conversation on it, keeps them on the PC with their places carried to
  its body, and only then deletes the copy, naming the comments'
  revision; where a later step fails the copy and the sharing stay, for
  the person to end again. What was read is set beside this PC's own
  until the copy is gone, and then joins them comment by comment. The
  app keeps which account shares each page and does nothing with its
  copy as another. Each call about sharing or comments gives up after
  30 seconds, and only work on the same page waits for it. A server
  that answers no conversations keeps the copy. No comment wakes a bot.
  A comment deleted on the PC leaves its ID, so that late words for it
  are refused. Where the copy or the PC's own comments cannot be read,
  the list answers the other and says which is missing; an account
  without the copy adds its new comments on the PC. The app forgets a
  share, or moves a damaged comments file aside without deleting it,
  only when the person confirms. A copy no one reads takes no more of
  the body.
- **The shared comment screens draw them** over the app's own
  `CommentPort`, which says of a conversation's side only what a list
  answered. A page says what could not be read and, after its first
  share, that earlier comments are not shared. An organization's page
  is read again every 15 seconds, its live document telling of no
  comment. A mention or a reply on a page of this PC is kept beside the
  conversations and listed in the Inbox with the tasks' notices, and
  pressing it, as one the platform sends, opens the conversation.
- A page's command menu has Ask a bot, and the ⋯ of a page one may
  only read has it instead: the person picks a bot of this PC and writes
  a question, and the page goes to the bot as a Markdown file
  of their chat with it, which the rule table records as every send of
  that chat. A personal page goes to a personal bot alone. For an
  organization's page the app first asks the organization's server
  (`checkCoworkBotRead`), naming a bot registered there by its slug and
  a personal bot by none, and sends only on allow; a deny or a server
  out of reach sends nothing and says so
  ([ADR-0319](./adr/0319-a-cowork-page-is-asked-of-a-bot-as-a-markdown-file-of-the-owners-chat-and-an-organizations-server-decides-first-whether-the-bot-may-read-its-page.md)).

## The releases it requires

- Interface 12 `v1alpha1`, at a `SpecRelease` of 0.1 or later within
  major 0. Stopping a Bot after its current task requires 0.2 or
  later: an earlier daemon ignores the mode and stops at once, so the
  app reports it as unsupported and sends no stop. A 0.1 daemon is read
  as holding no activity, and a daemon before 0.19 as holding no item
  of a worker or subagent. Signing the bots in to Claude requires 0.4
  or later: an earlier daemon serves no login, and the app asks it
  nothing. Admitting the person needs the daemon's
  `garam-bot admit` command; a daemon without it answers the command
  with an error, which the page shows with a retry. The pin is in
  `garam-desktop/go.mod`, which is authoritative for the `api` tag.
- The public API of the garam release the app is tagged with. No
  version of the server is read at run time.

## Packaging

One package, `garam`, a `.deb`, an `.rpm` and an Arch package for
x86-64, carries the app and the daemon together, built by `make package`
at the repository root from one `production` build of the core and the
in-tree garam-bot module
([ADR-0217](./adr/0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md)).
The app has no package of its own and no AppImage
([ADR-0465](./adr/0465-the-garam-package-is-the-only-linux-package.md)).
CI builds and installs it on every push to `dev`, on every promotion and
on a pull request that runs the whole set and changes more than
documents and tests (ADR-0392), and uploads nothing: those test builds
are not signed, while what a release tag publishes is
([ADR-0322](./adr/0322-release-packages-are-signed-with-the-garam-packages-key-a-release-without-the-secret-ships-nothing-and-key-rotation-issues-a-new-subkey-under-the-same-primary.md)).
It carries the license `Proprietary`, since the repository holds no
license for its code, and the site's icon.

**Distribution is garam.sh's.** The owner decided on 2026-12-12
([discussion 9, comment 20320894](https://github.com/garamsh/discussions/discussions/9#discussioncomment-20320894))
that releases, the desktop app included, are published on garam.sh and
not on GitHub Releases. A release tag uploads the `garam` package to the
release storage and `/download` lists it with its checksum, the
signing key's fingerprint and the per-format commands that check a
download
([ADR-0231](./adr/0231-releases-are-published-on-garam-sh-from-a-release-storage-that-ci-writes-and-the-site-lists.md)).
The package is signed with the garam packages key: the `.deb` carries
a `_gpgorigin` member, the `.rpm` a header signature, the Arch package
a detached `.sig`, and a release without the key fails before it
builds, so nothing unsigned reaches the storage
([ADR-0322](./adr/0322-release-packages-are-signed-with-the-garam-packages-key-a-release-without-the-secret-ships-nothing-and-key-rotation-issues-a-new-subkey-under-the-same-primary.md)).
No workflow attaches a package to a GitHub release.

**A release tag is `vH.M.L`, and before it `vH.M.L-dev.N` or
`vH.M.L-rc.N`** (`tooling/release-version.sh`, which refuses every
other tag). Most releases raise L; M is raised only for a decisive,
broad change to the product, and H where what exists is replaced. The
package repositories take no pre-release above the highest release, so a
system update stays on releases (`tooling/release-order.sh`), and
`index.json` lists the highest version first
([ADR-0443](./adr/0443-a-release-is-vh-m-l-most-releases-raise-l-the-highest-is-latest-and-the-package-repositories-hold-no-pre-release-above-it.md)).
Files go under `garam/<version>/` marked immutable for a year, a file
over 100 MB as a multipart upload, and `index.json` is written last with
a one-minute lifetime
([ADR-0242](./adr/0242-a-release-upload-sends-a-large-file-as-multipart-and-marks-each-object-with-its-cache-lifetime.md)).
Beside `index.json` and the repositories' listings below, the one path
it replaces is the browser target's pin,
`garam/browser/browser-pin.json` and its signature, which the same tag
makes from `bot/browser/chrome-for-testing.json`,
signs with the packages key and purges from the edge
([ADR-0368](./adr/0368-the-browser-targets-pin-is-made-from-a-version-file-in-the-repository-signed-by-each-release-tag-and-is-the-one-path-the-release-storage-overwrites.md));
the package installs the public key at `/usr/share/garam/packages-key.asc`.
The tag also publishes, under `garam/<version>/`, what an app
updates itself from, an archive of the programs and a signed
`update.json` ([desktop-update.md](./desktop-update.md) §What is
downloaded and what is checked).
The same tag then publishes apt, dnf and pacman repositories under
`garam/apt/`, `garam/rpm/` and `garam/arch/`, their listings signed with
the packages key, so a PC registered once takes releases with its system
update
([ADR-0376](./adr/0376-each-release-tag-publishes-signed-apt-dnf-and-pacman-repositories-under-garam-on-the-release-storage-built-from-what-they-list-and-checked-before-they-are-signed.md)).
`tooling/repo-publish.sh` is authoritative for what each holds.

- The package depends on GTK 4, WebKitGTK 6.0, libsoup 3 and the
  `sqlite3` program, without which the daemon cannot remove a deleted
  chat from opencode's database, among what `packaging/nfpm.yaml` lists.
- It recommends Noto's CJK fonts, an optdepend on Arch, as its other
  recommendations are. The app ships pdf.js's CMaps and no CJK font, so a
  PDF that embeds none of its Chinese, Japanese or Korean letters is
  drawn with the computer's, and is blank where it has none.
- It recommends, the same way, GStreamer's good and libav plugins, with
  which the web view plays the video of a Cowork file.
- It replaces and conflicts with `garam-desktop`, `garam-bot-daemon` and
  `garam-connector`, which earlier commits built.
- The `garam` `.deb` attaches an AppArmor profile to
  `/usr/bin/garam-desktop` that allows user namespaces and confines
  nothing, so the app's WebKitGTK sandbox starts where AppArmor
  restricts them
  ([ADR-0384](./adr/0384-the-deb-attaches-an-apparmor-profile-to-the-desktop-app-that-allows-user-namespaces-and-confines-nothing-else.md)).
  `packaging/apparmor/garam-desktop` is authoritative for what it holds.
- The app looks for a newer version itself: `UpdateService.CheckUpdate`
  reads the release storage's `index.json` (ADR-0231), at
  `GARAM_RELEASES_URL` (default `https://dl.garam.sh/garam`), and
  compares the newest
  `garam` release with the version linked in by the package build
  (`internal/app.Version`). A release is told of releases only, a
  release candidate of any later one, and a build without a release
  version, such as a development build, asks nothing. It sends only
  the request for the list. A new version shows a notice with Download
  (`GARAM_DOWNLOAD_URL`, default `https://garam.sh/download`) that says
  the bots go on with their work. Settings › This PC ›
  Advanced says the same version with how to check the package against
  the fingerprint shown on that page, turns the check off, kept in the
  webview's storage, and runs it on request. The notice and Advanced
  read the one check the app makes. On a PC whose package
  manager names one of garam's repositories, the running program being
  the package's, both say to get the release through the system update
  and offer no download (ADR-0376).
- An app that the launcher started brings the version itself
  (`internal/update`), from a repository's PC too, unless an
  administrator turned that off. `UpdateService.PrepareUpdate` downloads
  and checks it and lays it in the person's folder, with nothing on the
  screen but a line in Advanced. Then the notice offers **Update** and
  says whether the bots go on with their work, which ends only where the
  egress gateway runs as the app's own process and a bot uses it. The
  date it was signed is in Settings. A press changes the running app for
  it on the same view (`ChangeService`, `internal/handover`). A version
  that could not be brought is told of once, with why. Where the version
  needs a newer system part, is signed by a key this PC knows as good no
  more, or cannot run from the person's folder, both places say why and
  offer the package. Where a version did not start and the one before
  runs in its place, a notice says so and tries it again on request
  (`WentBackFrom`, `TryAgain`).
- What the app tells apart from a screen (a new version, a failure of
  the whole app, a message a chat not on screen got, a change that can
  be taken back) stands in one stack of notices, `Toaster` of the design
  package: at the bottom right over whatever is there, at most three,
  and one at the top of a narrow screen, so that nothing on the screen
  moves for it. A failure, a new version and news told once (a
  registration that ended, an organization that can see an inbox was
  opened) stay until closed. A message and a change to take back leave by
  themselves; their time stands still while a pointer or the focus is on
  them, while they wait behind newer ones and while the window is hidden
  or has no focus. A change to take back stands before newer notices. A
  message is told only where the person has chat notifications on and its
  chat is not on the screen, out of the read that counts the unread beside
  Chat, so up to 30 seconds after it was written; a newer message of the
  same bot gives its notice the whole time again. A choice that cannot be
  read is taken as last read, and before any read nothing is told. A
  failure of an input field or inside one screen is said beside it, and no
  failure in both places
  ([ADR-0425](./adr/0425-a-failure-of-the-whole-app-is-said-in-a-notice-and-one-of-a-field-or-a-screen-beside-it.md)).
- Settings › This PC › Advanced also shows what the PC's daemon says of
  itself (`PlaceService.Daemon`): its release and how each workspace
  provider stands, or why it says nothing (down, this account not
  admitted, no release in common), and starts it where it is down. The
  daemon reports whether it runs the host sandbox in developer mode
  (interface 12 release 0.14.0, PLACE-2; an earlier daemon is shown as
  unable to say, not as off). Advanced switches it after a confirmation
  that says it opens every file and address of the daemon's account to
  each bot and restarts the daemon, through `pkexec garam-bot
developer-mode on|off` under a polkit action of its own, which asks
  for the person's password (garam-bot ADR 0078). The app reads the
  daemon again after the restart and says so where it still runs in
  developer mode because `daemon.env` gives the flag.
- A web page opens a seat request with
  `garam://inbox/seat/<organization>/<request id>`, and the person's own
  Slack account with `garam://settings/slack/<organization>`
  ([ADR-0489](./adr/0489-a-web-page-opens-the-slack-row-of-the-desktops-settings-by-a-second-garam-address-that-only-moves-the-screen.md)).
  The packages register the scheme. The app shows the Inbox, with the
  request selected where it is one that waits for the person, or
  Settings, Connectors, at that row, and does nothing else; an address
  of another shape does nothing. It
  waits while a sign-in, a new bot or the first bot's screen is up, a
  dialog is open, a typed field holds its text or the caret is in an
  editor, and is dropped after 5 minutes. On Linux one app runs to a
  session bus, unless the bus refuses it the name, and a later launch
  hands over to it or, unanswered for 5 seconds, says so and ends
  ([ADR-0426](./adr/0426-a-web-page-opens-a-seat-request-in-the-desktop-app-by-a-garam-address-that-only-moves-the-screen-and-the-app-is-one-to-a-session-bus.md)).
- macOS and Windows have no session bus, so there one app runs to an
  account (ADR-0477): the first holds a lock in the folder of locks and
  listens on a socket beside it (`internal/instance`), and a later
  launch hands it its command line before it opens the hub or asks for a
  secret. Windows starts a process for an address; macOS tells the app
  that runs. On macOS the window's close button puts the window away,
  the Dock brings it back and Cmd+Q quits, and the menu bar has garam,
  Edit, View and Window. On Windows closing the window ends the app.
- In the `garam` package `/usr/bin/garam-desktop` is a launcher, which
  starts the package's app at `/usr/lib/garam/garam-desktop` and goes
  back to the version before where a new one fails twice in its first
  ten minutes. The app tells it that its page is shown, that it ran its
  time and that it was asked to end (`internal/launched`), and on a
  version's first start begins its deliveries, automations, shares and
  repairs only once the page is shown.
- The daemon follows the app's version (`DaemonUpdate`), after a press
  and at each start of the app.
  [desktop-update.md](./desktop-update.md) §The button holds the design
  ([ADR-0395](./adr/0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)).
- The package's updates come from the repositories of ADR-0376.
  AppImage, Flatpak and Snap are not built.
- **The Mac disk image is signed by hand.**
  `.github/workflows/desktop-signing.yml` runs on `dev` alone. It takes
  the version in a release's form (ADR-0443): the app and the program
  that holds garam's Linux say it whole, by which each takes the programs
  image of that release, and the manifests macOS and Windows read take
  its numbers alone. The job
  that builds the app is given no secret; the job that holds the
  Developer ID certificate, from the environment `desktop-signing`,
  builds nothing, takes only the app whose SHA-256 the build job named,
  refuses a bundle that holds any file but garam's own, and signs with
  the hardened runtime and the entitlements of
  `garam-desktop/packaging/macos/entitlements.plist` and, for the program
  that holds garam's Linux, of `linux-holder/entitlements.plist` beside
  it: the keychain group that both read the key of, and for that program
  alone `com.apple.security.virtualization`. The job's last step starts
  what was signed, with no secret and only once the signing's keychain
  and files are gone: the app is to say the version it was given, to stay
  up when started and when
  started again, and the program that holds garam's Linux is to get past
  its key twice and end for want of a system. A last job deletes the
  unsigned artifacts, and the run keeps nothing unless `keep_locked` is
  chosen.
  Then a person opens the locked image, compares its SHA-256 with the one
  the run said, as the lock itself does not show a changed file, and
  sends it to Apple's notary
  with `garam-desktop/packaging/notarize`, whose API key never reaches
  GitHub, while the job waits, staples the ticket and requires that
  Gatekeeper is on and reads the image and the app as notarized.
- **garam's programs run from a disk of their release's**
  ([ADR-0501](./adr/0501-on-macos-garams-programs-run-from-a-verified-read-only-disk-of-their-releases.md)).
  The release builds the daemon, its adapters, `sluice` and the bridge
  for arm64 into one read-only dm-verity image, and signs
  `linux-programs.json`, which names its size, SHA-256 and root hash;
  `packaging/linux-system/README.md` §garam's programs is authoritative
  for both. Built: the image, its list, the Linux's opening of it, the
  service that runs `sluice` from it as a Linux PC runs one, the code
  that holds the image to its list (`lib/versions`), the app fetching it
  with the system, and the holder attaching it. Not built: starting the
  Linux again with a newer app's image.
- **An image and a system are each gone back from.** The holder starts
  the image of the app's own release, and while that one is not there,
  is not the one signed or did not start, the one whose daemon answered
  last. The file that names that one is not signed, so a release before
  0.1.6-dev.13, the first whose holder tells the programs what they
  need, or after the app's is not taken. Where a start fails it tries
  the image before, or the app's own again where an image before it was
  the one started, then the system before, then both, and what answers
  says which of the two is passed over from then on. A disk of the
  logins that does not open is blamed on no image. While what runs is an
  image from before the app, the app's status says so. Each list is
  asked for and brought where the other one did not come. The image is
  read whole and held to its signed list at each start; dm-verity holds
  each block the Linux reads to the root hash of that list.
- **The form of the daemon's state is not raised yet.** The Mac's going
  back keeps no copy of that state and checks no form of it; both are
  built before a release raises `StateForm`.
- **On Windows the same image is the app's to put into the
  distribution**
  ([ADR-0507](./adr/0507-on-windows-garams-programs-run-from-the-releases-verified-image-which-the-app-puts-into-the-distribution.md)),
  made for x86-64 and listed in `linux-programs-amd64.json`. The release
  builds and checks it and does not publish it.
- **The walls of the Windows distribution are read at each start**
  (ADR-0477 decision 13), by the run that then mounts garam's programs,
  without which nothing of garam's starts and whose mount ends with the
  distribution. Root reads that the account of the bots is the one
  expected and in no other group, that the kernel is named as WSL 2's,
  that the start was handed no way to run a program of Windows and that
  nothing is mounted but what garam's Linux has under WSL 2. A
  distribution that does not read so, or is not read, is not started.
- **On Windows the bridge is held to the account** (ADR-0477). The
  bridge's folder is refused where another account owns it or, for a
  folder that is to be closed, may open it; the system and its
  administrators stand where root does. A connection is taken from a
  process of this account alone. A Windows PC's Linux is one disk, so its
  holder is made without a disk of the logins, and no other system's
  build can make one so.
- **A Windows PC's machine is the distribution and the runs of
  `wsl.exe` on it** (`internal/wsl`). A run of no end holds it, for
  Windows ends a distribution that no program of its own holds; where
  that run ends, the distribution is ended. A start mounts the programs
  past the walls and then starts their units. The bridge is a program of
  the distribution's, run as the daemon's account, and its standard
  input and output are the stream: nothing listens for the PC. It is
  turned off by `systemctl poweroff` and stopped by `wsl --terminate`.
  A start ends a distribution that still runs, as after a holder that
  was killed, and one that garam did not make is read for its mark and
  neither ended nor given anything of garam's to run. Once the hold is
  over no further run is started, as one would start it again. Its disk
  does not say whether it runs, for WSL keeps that attached while its
  virtual machine runs, so the holder writes in the bridge's folder that
  one was started, and takes that away once it has ended it: until then
  the Linux is not said to be off. An import writes a last file that
  says it is whole; one without it is not run and is imported anew. A
  distribution whose disk is in garam's folder and whose mark is of
  another setup stops the holder, which makes none beside it.
- **What holds it makes it and goes back** (`internal/holder`). The
  newest distribution that garam made runs, and one is imported from the
  brought system where there is none; none is made beside one that cannot
  be read. A start that failed is tried once more, and programs whose
  Linux ended by itself are not kept as failed. A start that finds the image of the app's programs not kept
  there puts it in. Where the daemon does not answer, the programs give
  way to those that answered last, and the disk's room is watched as on a
  Mac. The holder's lock names a file of its own, for a distribution's
  disk does not say whether it runs. What Windows tells of
  itself is read by the rule of a Mac (`internal/thispc`): an IPv6
  network is beside the PC where a route of no gateway has it, and it
  was not added by hand. Its program
  (`cmd/garam-linux-holder`) keeps the disks of the distribution outside
  the app's data, and the rest in it, each folder closed to other
  accounts. It is told to end by an event of the person's session, and
  every run it starts ends with it, so a holder that is killed holds no
  Linux. **Not built,** and each needed before a bot is started on a
  Windows PC: the app's start of it and its start at sign-in, removing
  all of it, following the PC's sleep and setting the Linux's clock
  after it, using the notice of a sign-out or a shutdown, being told to
  end from another session of the account, and a time limit on WSL's
  listing, reading and importing.
- **garam's Linux is made from Debian 13**
  ([ADR-0511](./adr/0511-garams-linux-is-made-from-debian-13-and-states-for-itself-what-the-base-it-left-set-for-it.md)),
  from `main` alone, at one dated snapshot, with Debian's kernel on a Mac. `packaging/linux-system/README.md` is authoritative for what it
  holds, how it is built and what cannot change after a release.
- **A disk of the logins is held to its key.** The program that holds
  garam's Linux on a Mac keeps beside that disk a fingerprint of the key
  that opened it. Where the keychain then gives another key, or none, as
  to a build another team signed, it starts nothing and leaves the disk
  as it is. A disk that was written and has no fingerprint is held so
  too: no key is made for it. A disk that is gone takes the fingerprint
  with it. The way out is the person's choice to sign in again, which is
  taken of such a disk alone and puts it aside for a new one. A disk put
  aside is removed by the person alone.
- **A filling disk stops the bots before it stops their Linux**
  (ADR-0477). The program that holds the Linux watches the room of the
  Mac's disk and tells the daemon in it. Below 10 GiB the daemon starts
  no command. Below 5 GiB it holds every bot stopped, and the Linux and
  its daemon stay up, so the bots are still listed. Below 2 GiB the
  Linux is ended in order. What was stopped starts by itself once more
  than 10 GiB is free, and a bot its person stopped stays stopped. A
  mark beside the disks keeps which of the two is stopped, across a
  restart of the app or the Mac. A new start of the daemon may assign
  its bots for the moment before the room is told to it.
- **The disk of the work is made larger and never smaller**
  (ADR-0477). The person picks one of the sizes offered, each larger
  than the disk and no larger than the room free on the Mac. The app
  ends the Linux, lengthens the file in one step and starts the Linux,
  which grows its file system as it mounts the disk. An app or a Mac
  that goes off between leaves a disk that is whole at either size. A
  disk the Linux has yet to make is not lengthened.
- **Removing all of that Linux removes the bots first.** A mark is kept
  before anything is removed, and until the removal ended the app sets
  nothing up and the holder starts nothing. The person's bots are deleted
  as the page deletes one. An organization's are taken off this PC and
  the organization is told nothing, so its record stays. Chats stay,
  archived. Where a bot is left, neither the Linux nor its disks are
  touched. Where the daemon does not answer, as of a Linux that does not
  start or whose disk of the logins does not open, the Linux is ended
  first, then what the hub and garam keep of the bots is removed, and the
  bots go with their disk. A daemon of another release answers, and
  nothing is removed. A record garam could not be told to delete is
  deleted once garam is reached again. The key goes after the disks it
  opens.
- **Turning the start at sign-in off ends nothing.** The choice is kept
  in a file, and the login item is unregistered once no holder runs. One
  that macOS starts at sign-in meanwhile reads the file and ends before
  it opens a disk; one the app starts is told apart by an argument. It is
  registered only where a system is here to start.
- **The holder ends well where the app learns why elsewhere.** It leaves
  the reason in a file that the app reads as one of a closed set, and
  exits with no failure, so macOS does not start it again for it. The app
  tells it to end only where the process number it left is of its
  program, and waits longer than the Linux has to end in order.
- **A Mac that can hold that Linux is joined to it from the start**
  (ADR-0477): Apple silicon with 8 GiB of memory or more. The app's
  daemon client and the gateway it follows are those of the Linux from
  the start, and neither is asked while the Mac has no disk and no holder
  of one, which keeps the secrets and the screens as on a Mac that holds
  none. A removal that has not ended may have left either. No path of the
  gateway sets one up: a secret, a site's address, an app connection and
  taking back all pass the same check. The bots are here
  from the first answer of the Linux's daemon until all of it is removed,
  and the page follows each change without the app being opened again. A
  Linux that stops is still here, as a daemon that is down is. At its
  start the app starts one that was set up and no other, and quitting
  tells it to end without waiting.
- **What was revoked and cannot be taken back ends the Linux.** The app
  counts it so where the Linux's gateway refuses the change or does not
  answer, whatever step of the change met that: the key, the table, the
  list of model keys, a full disk. It is asked again for a minute, which
  is the bots' time to end what they do, and then the Linux is ended, and
  started anew where one is still set up. The holder has no way to cut the
  Linux's network while it runs, so what was revoked can be used for that
  minute and for the order in which the Linux ends: at most the four
  minutes the holder waits before it forces the machine off. A Linux that
  did not end is tried again every 30 seconds, and the setup says so
  meanwhile.
- **A holder that is ending says so.** It leaves a mark beside its lock,
  and an app that is opened meanwhile waits for it to be gone before it
  opens another, showing the Linux as starting. A setup that is cancelled
  or an app that quits while a holder is being opened has that holder end.
- **On Windows that Linux is made and removed, and nothing runs it
  yet** (`internal/wsl`, ADR-0477 part 6). It is imported from the
  system's tar as a distribution of garam's own with a mark that only
  root in it writes, and one without the mark of this build and this
  PC's setup is not removed. One too broken to start, whose mark
  cannot be read, is removed at a person's word alone, where Windows has
  that name registered once with its disk in a folder an import here
  made, and where the failure is the distribution's own: WSL says its
  disk is corrupted, its shell is not there, or its disk file is gone. A
  failure that may pass removes nothing, and a removal that leaves the
  disk file is an error. Whether the PC can hold it is read before
  anything is set up: its memory, WSL's policy, WSL's version and the
  errors WSL names the same in every language, whether Windows has its
  service that runs virtual machines, and the room on its disk.
  WSL is turned on and updated by Microsoft's installer as an
  administrator. The system's tar is brought as a Mac's system is
  (`internal/update`): by the same signed list and key, in a folder of
  the account's, and it is read from a file that is held so that no
  program writes it from its check to the end of its import. The image
  of garam's programs (ADR-0507) is kept by root in the distribution
  and mounted at each start where root finds it whole. **Not built:**
  the app's use of any of it.
- **One value says where bots work.** The page hides what is of this
  PC's own daemon (its start, its update, the notice of one that went
  back, the isolation switch of an earlier version and the opening of a
  bot's folders) where bots work in a space apart, and never by the
  operating system. A Mac that can hold the Linux and holds none is set
  up where the first bot is named and where bots are listed, and in
  Settings, where the start at log-in, the sign-ins put aside and the
  removal of everything are too. A download goes on as the person moves
  between screens. A removal cut short goes on at the app's next start,
  and while one runs its screens offer nothing else, or try again what
  it left.
- **Decided, not built:** macOS has a signed and notarized app in a disk
  image, which updates itself, and Windows an MSIX package in the
  Microsoft Store, which updates it. Neither carries the Linux bots work
  in: the app downloads it when bots are set up
  ([ADR-0477](./adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)).

## What it does not decide

The screens, layout and styling are the Designer's. The daemon's
behaviour, local API and Linux package are garam-bot's. What the
account's places and bots are is the platform's.

## Not established

- **Every part this page does not call built** (#2128).
- **A bot's place in a Cowork page,** which
  [ADR-0363](./adr/0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)
  decisions 8 to 10 set in part.
- **An organization's Cowork against a running server,** which serves
  the page family once it is on garam-server's default branch.
- **What removes the instances of kind `pc` the earlier Connect
  dialog created.** Their records stay in their organizations until the
  platform removes them (#3017).
- **That signing in works against a running garam.** The page's tests
  put stubs in the core's place.
- **When a person paused a Bot,** which the daemon does not answer; the
  page shows when its `Available` condition last changed.
- **Where the `.deb`, the `.rpm` and the Arch package are hosted,** so
  how an installed app is updated.
- **That an installed app starts.** CI installs the `.deb`, the `.rpm`
  and the Arch package without running the app; the `.rpm`'s dependency
  names are Fedora's, the Arch package's are Arch's, and no other RPM
  distribution is tried.
- **How the app reads a server's release,** which no endpoint answers.
- **That Wails v3 builds on the distributions' WebKitGTK.** It built in
  an `ubuntu:24.04` container against GTK 4 and against GTK 3 (build tag
  `gtk3`); the CI runner is the same release. Debian 12 and the RPM
  distributions are unmeasured, and the packages the default build
  needs decide which releases the `.deb`, the `.rpm` and the Arch
  package can name.
- **That a notification appears on a desktop and its click opens what
  it tells of:** the Bot, or the chat at its message. The
  tests stop at the core's sender and at the event the page takes.
- **That `systemctl --user` starts the unit, or `pkexec` moves the
  system service's state, admits the account or imports an engine login,
  from the app on an installed PC.** The tests put a fake in the command
  runner's place; the package's install test checks the polkit actions.
- **That the window opens and the page reaches the core.** No test
  starts the web view; the Bot list is tested at the core's method and
  at the page's component, and the call between them is a generated
  binding (`frontend/bindings/`) that `check-gen` holds to the bound
  services, which no test calls.

## Decisions this rests on

- [ADR-0501](./adr/0501-on-macos-garams-programs-run-from-a-verified-read-only-disk-of-their-releases.md)
  — accepted, not built: on macOS garam's programs run from a verified
  read-only disk of their release's
- [ADR-0507](./adr/0507-on-windows-garams-programs-run-from-the-releases-verified-image-which-the-app-puts-into-the-distribution.md)
  — accepted, not built: on Windows they run from the same image, which
  the app puts into the distribution

- [ADR-0493](./adr/0493-the-sources-of-garams-linux-are-published-beside-it-once-by-name-and-version-and-kept-while-a-system-can-be-had.md)
  — accepted: the sources of garam's Linux are published beside it
- [ADR-0487](./adr/0487-the-signed-list-of-garams-linux-is-one-file-replaced-in-place-numbered-and-expiring-with-its-files-licences-and-sources-at-paths-of-its-own.md)
  — accepted, the app not built: the one signed list of garam's Linux,
  numbered and expiring
- [ADR-0477](./adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)
  — accepted, not built: the app and its bots on macOS and Windows
- [ADR-0455](./adr/0455-the-desktop-app-keeps-unsaved-writing-on-a-cowork-page-in-its-core-sealed-with-the-coworks-other-files-and-closes-on-what-it-has-kept.md)
  — unsaved writing on a Cowork page is kept by the core, and the app
  closes on what it has kept; accepted
- [ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
  — accepted, not built: the app as the
  host of the owner's other devices, or as one of them
  ([remote-devices.md](./remote-devices.md))
- [ADR-0457](./adr/0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)
  — accepted, not built: a bot without isolation that no other device
  is told of; its "Use on the web" is dropped by 0476
- [ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
  — accepted, not built: no screen manages an organization in the app
- [0426](./adr/0426-a-web-page-opens-a-seat-request-in-the-desktop-app-by-a-garam-address-that-only-moves-the-screen-and-the-app-is-one-to-a-session-bus.md)
  — a web page opens a seat request by a garam address that only moves
  the screen; the app is one to a session bus; accepted
- [ADR-0420](./adr/0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)
  — Settings leads to the deletion of the account, and a person who is
  gone is shown as "Former member" where the members were read
- [ADR-0417](./adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
  — built: a bot's work has a name, steps and output in the chat, and a
  stop of its own
- [ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
  — the menu in two groups and every organization in one Inbox; every
  organization in one chat list, and the mark on its faces; the core's
  judgement of the mark and a task done by a bot of one's own are not
  built
- [ADR-0395](./adr/0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)
  — updating inside the app, not built
- [ADR-0384](./adr/0384-the-deb-attaches-an-apparmor-profile-to-the-desktop-app-that-allows-user-namespaces-and-confines-nothing-else.md)
  — the `.deb`'s AppArmor profile of the app
- [ADR-0422](./adr/0422-the-panel-beside-a-chat-says-what-the-bot-made-in-it-opens-its-pages-and-settings-in-the-same-place-and-keeps-the-width-it-was-dragged-to.md)
  — the panel beside a chat, what it lists and the width it keeps
- [ADR-0430](./adr/0430-the-desktop-opens-on-chat-and-an-empty-pane-is-one-line-and-an-outlined-button-without-an-icon.md)
  — the app opening on Chat, and an empty pane of one line and an
  outlined button
- [ADR-0365](./adr/0365-a-bot-is-talked-to-in-chat-alone-and-bots-lists-every-bot-of-a-space-in-one-table-whose-row-opens-the-profile-the-chat-header-opens.md)
  — a bot talked to in Chat alone, Bots as one table of every bot of
  the space with where each runs, the chosen bots started or paused
  together, and one profile opened from a row and from the Chat header
- [ADR-0508](./adr/0508-an-organizations-bots-table-holds-the-bots-of-this-pc-that-are-the-organizations-alone.md)
  — which bots of this PC an organization's Bots holds, and where a seat
  is asked for
- [ADR-0364](./adr/0364-the-desktops-empty-panes-say-one-line-an-organizations-home-lists-today-or-gives-way-to-chat-screens-change-at-once-dialogs-grow-in-and-the-first-bot-is-made-from-its-name.md)
  — empty panes of one line, the organization's home of today giving
  way to Chat, screens changing at once and dialogs growing in, the
  title and heading sizes, and the first bot made from its name
- [ADR-0362](./adr/0362-the-desktop-shell-is-one-column-holding-the-space-a-search-and-a-tree-menu-whose-shown-menu-folds-its-list-out-and-an-organization-opens-on-its-home.md)
  — the one column, the tree menu folding the shown menu's list out,
  the desktop's four menus on top, the organization's home and the
  palette
- [ADR-0390](./adr/0390-the-coworks-column-holds-its-pins-and-pages-alone-and-the-rest-is-reached-from-the-row-the-palette-and-the-pages-command-menu.md)
  — the Cowork's column holds pins and pages alone, and where the rest
  is reached from
- [ADR-0292](./adr/0292-a-spaces-menu-is-chat-inbox-cowork-and-bots-for-the-person-and-cowork-products-bots-and-people-for-an-organization-with-icons-from-one-lucide-set.md)
  — the space menus, Documents opened from Cowork's column, and the one
  Lucide icon set
- [ADR-0300](./adr/0300-documents-become-cowork-pages-canvases-and-drawers-keeping-their-ids-and-history-and-the-documents-screens-go.md)
  — the hub's documents move into the personal Cowork at the app's
  start, once; the Documents screens go; a canvas node is drawn and
  edited in Cowork, its images read from the hub
- [ADR-0293](./adr/0293-a-cowork-chat-room-holds-people-and-bots-and-its-meetings-keep-their-notes-in-a-meeting-page-whose-action-items-are-to-dos.md)
  — a chat room of people and bots, its meetings' notes in a page and
  their action items as to-dos
- [ADR-0294](./adr/0294-a-schedule-and-a-to-do-are-nodes-with-fixed-fields-a-bot-assigned-a-to-do-records-its-runs-on-it-and-each-cowork-home-lists-the-persons-own.md)
  — a schedule's and a to-do's fixed fields, a bot's runs on its
  to-do, and the homes' 내 일정 · 내 할 일 read as the person's own
- [ADR-0298](./adr/0298-a-cowork-body-links-a-node-by-id-and-mentions-someone-by-id-as-markdown-links-typed-with-hash-and-at-and-every-node-lists-what-links-it.md)
  — `#` links and `@` mentions as markdown links to an ID, drawn as
  chips, and every node's list of what links it
- [ADR-0299](./adr/0299-a-cowork-page-is-shared-with-people-and-bots-an-organizations-page-is-published-at-a-public-link-a-shared-personal-page-keeps-a-copy-on-the-platform-and-any-page-exports.md)
  — a page's Share, Publish and Export, and the copy of a shared
  personal page the app keeps in step
- [ADR-0319](./adr/0319-a-cowork-page-is-asked-of-a-bot-as-a-markdown-file-of-the-owners-chat-and-an-organizations-server-decides-first-whether-the-bot-may-read-its-page.md)
  — a page's Ask a bot, and the organization's server deciding first
  for its own page
- [ADR-0291](./adr/0291-the-desktop-cowork-is-a-node-tree-in-the-column-with-pins-on-top-and-the-memory-and-trash-below-and-a-drawer-shown-as-cards-a-table-a-board-or-a-calendar.md)
  — the Cowork screens: the node tree in the column, pins kept on the
  PC, the type picker and a drawer's four views
- [ADR-0371](./adr/0371-a-personal-space-keeps-its-cowork-on-this-pc-as-pages-sealed-under-a-key-in-the-keychain-in-files-named-by-id.md)
  — a personal space's Cowork kept on this PC as sealed pages in files
  named by ID, superseding ADR-0290
- [ADR-0290](./adr/0290-a-personal-space-keeps-its-cowork-on-this-pc-as-markdown-node-files-in-the-organization-node-format.md)
  — a personal space's Cowork kept on this PC as markdown node files
  in the organization's node format
- [ADR-0252](./adr/0252-the-desktop-places-a-personal-bot-on-the-default-cluster-through-the-me-route-and-says-what-a-cluster-cannot-host.md)
  — the desktop places a personal bot on the default cluster through the
  `/v1/me` route and says what a cluster cannot host
- [ADR-0254](./adr/0254-a-person-registers-a-cluster-of-their-own-as-a-person-owned-connector-installation-and-places-a-personal-bot-on-it.md)
  — a person registers a cluster of their own and places a personal
  bot on it, which the bot's screen offers beside the default cluster
- [ADR-0323](./adr/0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md)
  — a personal bot runs only on its owner's PC; supersedes ADR-0252 and
  ADR-0254
- [ADR-0211](./adr/0211-the-desktop-app-requires-interface-12-0-1-or-later-and-0-2-to-stop-a-bot-after-its-task.md)
  — the releases of interface 12 the app requires
- [ADR-0202](./adr/0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md)
  — the toolkit, the folder, the two paths, what the app must not
  hold, the releases it requires and the Linux packages
- [ADR-0212](./adr/0212-the-desktop-packages-recommend-the-daemons-and-the-connectors-packages-and-do-not-depend-on-them.md)
  — what the Linux packages recommend rather than depend on
- [ADR-0217](./adr/0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md)
  — the one `garam` package that carries the app and the daemon
  together
- [ADR-0465](./adr/0465-the-garam-package-is-the-only-linux-package.md)
  — the `garam` package is the only Linux package; supersedes ADR-0212,
  and ADR-0216 and ADR-0217 in part
- [ADR-0331](./adr/0331-a-pc-is-not-a-place-garam-places-an-organizations-bots-on-and-garam-ships-no-host-connector.md)
  — the app does not connect this PC as a place, and no connector is
  packaged; supersedes ADR-0212 and ADR-0217 in part
- [ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md)
  — the session the app holds as a bearer and refreshes
- [ADR-0340](./adr/0340-garams-apps-sign-in-as-public-oidc-clients-by-the-authorization-code-with-pkce-and-the-handoff-goes.md)
  — the app signs in as a public client by the authorization code
  with PKCE
- [ADR-0132](./adr/0132-a-root-folder-is-an-executable-unit-named-service-surface-and-code-libraries-sit-under-lib.md)
  — the folder is named `<service>-<surface>`
- [ADR-0219](./adr/0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)
  — the local hub, which supersedes decision 6 of ADR-0202 in part
- [ADR-0261](./adr/0261-the-desktop-shell-is-a-rail-of-spaces-a-drill-down-list-column-a-tab-bar-and-a-floating-chat-dock.md)
  — the space as the core's organization; its rail, drill-down column
  and dock superseded by ADR-0362, its tab bar by ADR-0404
- [ADR-0264](./adr/0264-the-you-space-screens-are-one-chat-for-each-bot-or-person-a-mailbox-with-what-needs-the-owner-and-a-tree-of-documents-with-search.md)
  — the You space's Chat, Inbox and Documents
- [ADR-0404](./adr/0404-the-desktop-shows-one-screen-at-a-time-with-no-tab-bar-and-holds-where-a-person-was-on-each.md)
  — one screen at a time, and what a screen left holds
- [ADR-0265](./adr/0265-a-bot-has-one-chat-and-its-screen-shows-the-chat-beside-its-work-and-settings.md)
  — a bot's one chat; its screen beside the chat superseded by
  ADR-0365
- [ADR-0270](./adr/0270-an-organization-space-has-a-chat-with-its-registered-bots-and-a-table-of-the-documents-they-made-and-the-lists-show-the-organization-of-an-item-the-scope-of-a-folder-and-who-is-editing.md)
  — an organization space's Chat and Documents, and the organization,
  scope and live dot the lists show
- [ADR-0272](./adr/0272-the-desktop-and-the-console-show-the-store-as-a-shop-window-a-product-an-order-and-my-orders-and-an-organizations-products-read-from-the-platform.md)
  — the Store on the rail and an organization's Products on the platform
- [ADR-0275](./adr/0275-an-order-carries-attached-documents-and-result-files-a-product-carries-a-kind-and-a-duration-and-the-store-shows-how-it-is-made-and-whose-turn-an-order-waits-for.md)
  — files, kind, duration, chain, maker counts and turn on the Store, and
  the hub-backed product and order screens removed
- [ADR-0434](./adr/0434-the-desktop-lists-every-organization-of-the-signed-in-account-and-a-person-neither-joins-nor-takes-one-off-on-a-pc.md)
  — every organization of the account is listed, and none is joined or
  taken off on a PC
- [ADR-0225](./adr/0225-a-pc-joins-an-organization-as-a-record-of-its-hub-and-shows-it-one-representative-bot.md)
  — joining an organization as a record of the hub, and the current
  organization the core keeps
- [ADR-0234](./adr/0234-a-product-belongs-to-the-organization-it-was-made-in-and-carries-the-promotion-its-manager-publishes-in-the-store.md)
  — products belong to an organization and are published in the Store
- [ADR-0236](./adr/0236-an-order-on-a-published-product-is-an-item-at-its-first-process-and-is-delivered-to-its-orderer-when-the-item-is-done.md)
  — an order on a published product runs its processes and is delivered
