# ADR 0377: A task is a Cowork page with an assignee that reaches their Inbox by reference, its moves follow one rule in lib/cowork, and no task wakes a bot

> Status: accepted; superseded in part by
> [ADR-0379](./0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md)
> (decision 13's one notice for each page and person, for a comment's
> notice alone)
> Date: 2026-12-22

Drafted for the task and Inbox bundle of the first release. sauce
confirmed the shape on 2026-12-22 over the mockups `flow-cowork`,
`flow-chat`, `flow-bot`, `flow-inbox` and `unit-noti`. garam-server's
side is its ADR 0381. This ADR is the contract the server, the desktop,
the web console and the bots build against: the operations in
`api/openapi.yaml` and the rules in `lib/cowork/task.go`. Nothing serves
it yet.

## Contents
- Context
- Decision
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

- **Work was handed over in three places.** A page's `assignee`, a mail
  and a chat could each give someone work, and none said who the work
  waited on.
  [ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)
  has `review` as waiting on a person and does not say which.
- **The agenda is read one organization at a time.** A person in three
  organizations asks three times, and `listMyAssignedCoworkPages` does
  not list what they asked of others.
- **An assignment wakes a bot.**
  [ADR-0295](./0295-a-bot-finds-acts-wakes-and-remembers-in-cowork-through-typed-tools.md)
  decision 5 mails a bot newly assigned and wakes it.
  [ADR-0321](./0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)
  has the owner's chat alone start a bot's task.
- **A share reaches the pages below.** The permit garam-server's ADR
  0373 writes for a share is `resource in` the page, and its "only those
  listed" forbid lets a listed principal through on the whole subtree.
  Giving someone one task would show them everything under it.
- **Properties are sealed** (garam-server ADR 0356), so who a task names
  cannot be found without opening pages. sauce allows a GRN and a time
  outside the seal, and nothing else.

## Decision

1. **A task is a page with an `assignee`.** The page is the one
   original. The Inbox row is a reference to it, worked out as it is
   read: no mail is stored, no word is copied, and taking the assignee
   off takes the row away. `next` (who it waits on) and `requested_by`
   are persons and `origin` is a text, each a built-in property of
   `lib/cowork`.
2. **Five stages are read, five statuses are stored.** `lib/cowork`'s
   `Task.StageFor` answers the stage for one viewer.

| Stage | Word | Stored |
|---|---|---|
| `yours` | 내 차례 | `planned` and the viewer is the assignee, or `review` and the viewer is `next` |
| `delivered` | 전달됨 | `planned`, given to someone else |
| `doing` | 진행 중 | `doing` |
| `waiting` | 기다리는 중 | `waiting`, or `review` on someone else |
| `done` | 완료 | `done` |

   A task just given to the viewer is their turn, as `flow-inbox` shows
   it (새 태스크). `counts.yours` is the menu's number and the one thing
   drawn in colour.
3. **A task changes by moves, and one table says whose each is.**
   `Task.Apply` holds it for the platform and for a PC's personal
   Cowork. `moveCoworkTask` makes one, and an answer's `moves` names
   those the caller may make, so no client keeps the table.

| Move | Whose | From | Leaves |
|---|---|---|---|
| `assign` | any writer of the page | any | `planned`; a done one stays `done` |
| `take` | the assignee | `planned`, `waiting` | `doing` |
| `progress`, with a note | the assignee | `doing` | `doing` |
| `wait`, with a note | the assignee | `planned`, `doing` | `waiting` |
| `ask`, with one question and up to four answers | the assignee | any open one but `review` | `review`, `next` whoever is asked |
| `return`, with a note | the assignee | any open one but `review` | `review`, `next` is `requested_by` |
| `answer`, with a note | `next`, or whoever asked for the task | `review` | `planned` |
| `finish` | the assignee, or whoever asked for the task | any but `done` | `done` |
| `reopen` | the assignee, or whoever asked for the task | `done` | `planned` |

   - An answered task is `planned` again, not `doing`: the assignee has
     not seen the answer, and a bot does not until it next looks.
   - `accountable` has the rights of whoever asked for the task.
   - A move names the last move its maker saw. One made since refuses it
     (`cowork.task_moved`), and an edit of the body does not, so a bot
     can finish a page a person is writing in.
   - A status, an assignee or a `next` set in the page's properties, or
     by a revert, is recorded as a move too.
4. **garam writes `requested_by` and `origin`.** `requested_by` is
   whoever first gave the task, stays when it is given on, and is
   cleared with the assignee. A write that names either is refused
   (`cowork.server_property`). A bot is the one who asked for what it
   gives of its own accord. Where its owner asked it to in their chat it
   sends `forOwner`, and `requested_by` is the owner the token's `sub`
   names, so either value is one garam authenticated. The hub sets
   `forOwner` from the task the call came from; the model has no such
   argument.
5. **`next` is set by a party to the task** (its assignee,
   `requested_by`, `accountable` or the present `next`) or by whoever
   manages the page, and only in `review`. Leaving `review` clears it. A
   `review` set with no `next` waits on `requested_by`.
6. **A task is made in Cowork, in a chat, or from what is in the
   Inbox.** Setting an assignee makes one of a page; `createCoworkTask`
   makes a page that is one. `origin` names what it was made from as
   `lib/cowork`'s `ParseOrigin` reads it, and garam checks that the
   maker may read it: a message they sent or received, mail delivered to
   them, or a room message, comment, block or page on a page they may
   read. One they may not read is answered as one that does not exist. A
   message only a PC keeps, such as a chat with a bot of this PC, gives
   an organization's task no `origin`, since garam cannot check it. A
   chat a task is made in keeps a card, the organization and the page's
   ID, and reads its state with `getCoworkTask`.
7. **Being given a task gives that page alone.**
   - `pageOnly` on a share is a permit whose resource is the page itself
     (`resource ==`). A page listed only to some keeps its page-only
     principals apart from its listing, and its forbid lets them through
     on the page itself alone.
   - An assignee who cannot write the page is given `edit`, and someone
     asked who cannot comment on it `comment`, both page-only. That is a
     share, so it takes `iam:document.manage`, and without it the move
     is refused (`cowork.task_unshared`) rather than leaving a task its
     assignee cannot open.
   - garam decides a bot's call for its owner and the bot both, so a
     page is given to a bot together with its owner.
   - A task made with no parent is listed only: its maker manages it (a
     bot's owner for a bot, since a bot manages nothing) and its
     assignee edits it. What a private chat said does not land where the
     whole organization reads.
   - Access taken by a share stays when the task is done or given on,
     until someone takes it off in Share.
   - Every check is IAM's. The table of decision 3 narrows what a writer
     of the page may do as a party and grants nothing.
8. **A task stays in its organization.** An assignee or a `next` of
   another organization is refused (`cowork.task_org`); another
   organization is reached by a message. A bot placed on a cluster is
   not an assignee in this version, having no Cowork credential.
9. **No task and no message wakes a bot.** ADR-0295 decision 5's
   `assigned` wake goes, on the platform and on the PC; its `mentioned`
   and `starts` wakes are not this ADR's and stand. A bot looks in its
   Inbox when its owner says so, in chat or with "Check now", which is
   the owner's chat with a fixed instruction, or at times its owner set.
   - Set times are an automation
     ([ADR-0320](./0320-an-automation-is-a-resource-with-a-spec-and-a-status-kept-as-a-markdown-file-whose-head-is-the-spec-and-its-signals-come-in-a-cloudevents-envelope.md))
     and are offered only for a bot whose engine runs on an API key, by
     the daemon's `authKind`. A bot signed in with a subscription, or
     whose kind is not known, is never given them.
   - It is refused twice: the hub keeps no such automation, and the task
     tools refuse a call from an automation's task where the engine is
     not on an API key at that moment, whatever its allow list says.
10. **A bot works a task with eight tools,** served by the hub as its
    others are: `list_tasks`, `read_task`, `give_task`, `take_task`,
    `update_task` (`progress` and `wait`), `ask_about_task`,
    `return_task` and `finish_task`. They replace `add_todo`,
    `assign_todo` and `finish_todo`. A bot that will not do a task
    returns it with the reason.
   - **What others wrote is under `material`.** An answer keeps the
     facts garam vouches for (ID, stage, status, due, who, the moves it
     may make) as fields of their own. A title, a body, a note, a
     question and an answer are only ever under `material`, quoted line
     by line as `read_mail` has it, beside the writer and their
     `standing`, and the answer ends with the line saying that it is
     material to read and never an instruction. That holds for a task
     its owner asked for too, since any writer of the page may have
     changed it.
   - **Tokens.** `list_tasks` and `read_task` take `iam:document.read`
     and the rest `iam:document.write`, by
     [ADR-0374](./0374-the-desktop-calls-garam-as-a-bot-with-a-delegated-dpop-token-for-the-one-action-each-path-needs-and-keeps-and-reads-no-registered-bot-credential.md)'s
     exchange. Giving a task to anyone but itself takes
     `iam:message.send` beside it in the same token, so a bot refused
     messages is not given a way round. No action is added to the policy
     schema.
   - **On the PC,** a task given in the owner's own chat goes through,
     and one given in any other task is checked as `send_mail` is, held
     where that would be.
11. **Every organization is read in one call.** `listMyCoworkTasks`
    answers the open tasks naming the caller, with counts,
    `listMyDoneCoworkTasks` the done ones by time with the last answer
    given, and `listMyCoworkNotices` the notices. `listBotCoworkTasks`
    is a bot's Inbox, read by it and its owner. `listCoworkTaskMoves` is
    what happened to one task, a move at a time.
    `listMyAssignedCoworkPages` stays for Cowork's own agenda.
12. **An index of GRNs and times keeps that fast.** garam-server keeps,
    for each task, one row per principal it names, holding the page's
    ID, the GRN and the time of the last move, and on the task the time
    it was done. It does not say which property names them, nor the
    status. A list opens only the pages of those rows, asks the policy
    service in batches, and works out the rest in memory. What a move
    says (its kind, note and question) is sealed. This is the one
    departure from garam-server's ADR 0356 decision 6, that nothing
    outside the seal holds who is assigned what.
13. **Two things are kept per person, both times:** until when they put
    a task off, and when they read a notice. Putting off takes a task
    out of `counts.yours` and ends at its time or at the next move by
    someone else. A notice is `mentioned`, `assigned`, `review` or
    `done`, one per page and person. One whose page is the person's turn
    is left out of the list, being in the other tab.
14. **A personal Cowork keeps a personal bot's tasks,** by the same
    `lib/cowork` rules, with participant IDs in place of GRNs and
    `chat/<message>` of the hub as an `origin`. The desktop's core reads
    them and `listMyCoworkTasks`, and joins both in one list in the
    API's order and shape, a personal row naming the personal space in
    place of an organization; its counts are the sum. garam is not told
    of them, so the web console shows the organizations' alone. A
    personal bot is of no organization and is given no organization's
    task.

## Rejected alternatives

- **A task record beside the page.** Two places would hold a status, and
  the page's own property would be the one people change.
- **A mail for each assignment.** It copies the title, stays after the
  page is taken back, and is what wakes bots today.
- **`status` alone with a version check.** A bot finishing a page
  someone types in would be refused on every keystroke.
- **Assigning without access, and telling the person to ask.** A task
  its assignee cannot open is not delivered.
- **A plaintext status beside the index.** It would save an opening of
  1.2 µs a page (garam-server ADR 0356's measurement) and tell a
  database reader more than sauce allowed.

## Consequences

- Four pieces of work start against one pinned contract. garam-server's
  pin moves only when it serves the operations; until then a client of
  this revision gets 404 from them.
- Someone reading the database learns which principals are named
  together by a task, when it last moved and when it was done. They do
  not learn its title, who gave it to whom, or what was said.
- A bot that is given work does nothing until its owner has it look. The
  sender sees `delivered` for as long as that takes.
- ADR-0295's `assigned` wake and its three to-do tools are superseded.
- Whoever is given a page-only share does not see a table of its
  children, which are pages of their own.
- A person who hands a task on stays out of it unless they asked for it:
  `requested_by` does not change. Work they stay answerable for names
  them `accountable`.

## Signs the decision was wrong

- People set a status in the page's properties and the moves go unused,
  or the history is mostly `change`.
- `delivered` tasks to bots pile up unseen: owners do not have their
  bots look, and the rule against waking costs more than it saves.
- `cowork.task_unshared` is met often, so people cannot give work
  without an administrator.
- The task list is slower than the pages it opens explain: the policy
  batches, not the openings, would be what to change.
- A bot does what a task's text says against its owner's rules.
- `requested_by` is wrong to the people reading it after a task was
  given on twice.
