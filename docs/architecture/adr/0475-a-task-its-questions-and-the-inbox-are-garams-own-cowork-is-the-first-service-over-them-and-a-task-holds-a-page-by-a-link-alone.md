# ADR 0475: A task, its questions and the Inbox are garam's own, Cowork is the first service over them, and a task holds a page by a link alone

> Status: accepted, not built; supersedes ADR-0377; supersedes in part
> ADR-0379 (decisions 8 to 10), ADR-0380 (decision 1's ways a page's
> values change an assignee), ADR-0383 (decision 3's token), ADR-0398
> (decisions 9, 11 and 13), ADR-0432 (decision 8, a task's question in a
> chat) and ADR-0450 (decisions 10, 12 and 14); superseded in part by
> ADR-0486 (decision 4, who changes `accountable`) and by ADR-0496
> (decision 9, one list of rows), by ADR-0497 (what a new desktop
> meets on a server not moved yet) and by
> [ADR-0499](./0499-the-inboxs-number-is-how-many-lines-the-persons-turn-lists.md)
> (decision 10, what the menu's number counts); amended by ADR-0481
> (decision 13, for a bot of an organization); decision 9 amended by
> [ADR-0482](./0482-a-bot-may-have-an-address-on-its-organizations-own-email-domain-what-comes-to-it-is-outside-words-and-what-it-sends-goes-at-once-or-by-a-persons-press.md)
> (a bot's email is a row of its responsible person's Inbox too);
> decision 5 qualified by
> [ADR-0490](./0490-every-member-sees-how-much-the-organizations-bots-finished-and-that-one-waits-for-a-person-and-what-a-task-is-stays-with-who-is-in-it.md)
> (every member is told that a task of an organization's bot is there);
> decision 5 qualified and decision 16 superseded by
> [ADR-0521](./0521-a-task-has-up-to-five-helpers-who-never-finish-it-a-documents-readers-see-the-line-of-a-task-made-in-it-and-every-organization-has-cowork.md)
> (every organization has Cowork, a task may have helpers, and a page's
> readers see the line of a task made in it)
> Date: 2026-12-28

The owner (sauce) decided on 2026-12-28 that garam is the base, that
Cowork is the first service on it, that the Inbox has one fixed shape
like mail with documents attached as links, and that the web keeps no
screen for a member's daily work. That a task has comments and no file,
that an administrator reads no task they are not in, and that a new
organization begins with Cowork are the owner's too.

This ADR is the contract: what each part is, how `api/openapi.yaml` and
`lib/` change, the desktop's personal tasks and the bots' tools. How
garam-server keeps, seals, decides and moves is its ADR 0467. How a
screen looks is not decided here.

## Contents
- Context
- Decision
- What each earlier ADR keeps
- The order of the work
- Left for later
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

- **A task is a page** (ADR-0377 decision 1). Its title, words, key,
  permission, comments and deletion are all Cowork's, so an organization
  without Cowork would have no tasks, and a second service could give
  nobody work.
- **Work is what bots do, and a document is what people edit
  together.** One record for both gave a page's properties the power to
  hand out work, and a task the power to open a page.
- **The rules are apart already.** `lib/cowork`'s `task.go`,
  `question.go` and `errand.go` say whose turn it is and who may do
  what, and touch no page.
- **The Inbox is several lists.** Tasks, notices and mail are read by
  three operations of three shapes, and a client joins them.

## Decision

### The base and its services

1. **garam is the base and is always there.** It has people and bots,
   organizations, permissions, chat, tasks, questions, the Inbox,
   approvals, automations, connectors and the records of them. **A
   service is what an organization turns on over it.** Cowork is the
   first: pages, folders, files, comments on pages and editing together.
   There is one server program and one database, with no queue and no
   program for a service.
2. **A service knows the base, and the base knows no service.** The base
   reaches each by one interface that a service meets, the same for all:

   | From | To | What |
   |---|---|---|
   | service | base | asks a permission, makes a task, asks which tasks link a page |
   | service | base | tells an event (decision 12) |
   | base | service | the previews of links, and who may read one |
   | base | service | what an errand's bot has read there |
   | base | service | that the organization turned it on or off |
   | base | service | to erase a person or an organization, answered when done |

   Neither reads or writes the other's tables. garam-server ADR 0467
   holds which table is whose and the tests that keep it so.

### A task

3. **A task is a record of garam's**, named
   `grn:<org>/iam/task/<id>`. It has:

   | Part | Limit |
   |---|---|
   | title | 1 to 100 characters, one line |
   | text, Markdown, no file in it | 8,000 characters |
   | `assignee`, and `accountable` where there is one | one each, of its organization |
   | `requested_by`, `next`, `status` | written by moves alone |
   | `due` | a day or a time |
   | `origin` | the chat message, mail or link it was made from |
   | links to what a service keeps | 20 |
   | readers added beside its parties | 20 |
   | comments | 1,000, each 1 byte to 8 KiB |

   - **It always has an assignee.** Work with nobody to do it is a line
     in a document. Taking the assignee off therefore goes: a task is
     given on, finished or deleted.
   - **Longer text is a document**, and the task links it. A text over
     the limit is refused with `task.text_long`, and a bot is told to
     make a page and link it.
   - **A write of the title, the text, `due` or a link names the version
     it read** and is refused with `task.changed` where another came
     first. Nobody edits a task's text together, and no earlier wording
     is kept: the history says who changed it and when.
   - **A comment is a flat list on the task.** Whoever is in the task,
     person or bot, reads them all and writes them, and nobody else
     does. Its writer alone changes it, and its writer or whoever asked
     for the task deletes it. It is on no words and is not resolved. It
     may mention somebody in the task; a mention of another lets nobody
     in and is refused with `task.mention`.
   - **A task has no file.** Files are Cowork's, and a task links the
     document that holds them.
   - **A task has no task under it.** What hangs together is a document
     that links the tasks.
   - **The maker draws the ID.** The same request sent again answers the
     task there is, so a lost answer makes no second one.
   - **Deleting is for good**, by whoever asked for the task or is
     accountable. There is no trash: finishing is how a task ends.
4. **Stages, statuses and moves stay as ADR-0377 decisions 2 and 3 have
   them**, and ADR-0380's rule with them. `Task`, `Move`, `Question` and
   `ErrandState` go to a module of their own, `lib/task`, with their
   tests. It imports neither `lib/cowork` nor a client, and its refusals
   are `task.*` in place of `cowork.*`.
   - "Any writer of the page" may `assign` becomes any party but `next`
     alone: the assignee, whoever asked, whoever is accountable.
   - No other write changes a status, an assignee, `next` or
     `requested_by`. `accountable` is changed by whoever may assign.
   - garam still writes `requested_by` and `origin` (ADR-0377 decision
     6), and `forOwner` stays as it is.
5. **Who is in a task reads it, and nobody else.** That is its parties,
   whoever is asked in it, the readers added, and the owner of a bot
   among them. An administrator is in no task by their role. Reading,
   commenting and answering what one is asked need no more; a reader
   added changes nothing else. Every request asks the policy service
   as well: `iam:task.read`, `iam:task.write`, and `iam:task.errand` for
   an errand.
6. **A task repeats by an automation.** It has no recurrence of its own:
   an automation (ADR-0320) gives a new one each time.
7. **Putting off is the Inbox's** and holds for each person (decision
   11).

### A question

8. **A task's question and a chat's card are two things, and the Inbox
   shows both.** Each is kept, answered and taken back where it was
   asked. They share the shape of a button and the parts that draw one,
   and no row. A bot that asks in a chat makes a card, and one that asks
   about a task asks on the task: `ask_in_chat` takes no `task` any
   more.
   - What ADR-0377 decisions 4 and 5 say of a question's limits, of the
     first answer standing, of taking back and of who answers stays.
   - **No body holds a question.** The line `[](question:<id>)` is not
     written any more and draws nothing, and an export leaves it out.

### The Inbox

9. **The Inbox is like mail: one list of rows of one shape, and what
   came does not change.** A row is one thing that happened: a task
   given, a question, an answer, a return, a finish, a comment, a card,
   a mail, a request or an event. What happens next is a row of its own.

   | Field | Says |
   |---|---|
   | `id`, `org`, `at` | the row, its organization or none, when it came |
   | `kind` | `task`, `question`, `mail`, `request` or `event` |
   | `link`, `what` | what it opens, and the move, question, comment or event it is of |
   | `from` | who did it, and their `standing` |
   | `title`, `line` | read from what it links as the list is read |
   | `turn` | `yours` where it waits for the reader, else none |
   | `ask` | the question of the row, with its buttons, while it is open |
   | `outcome` | how it ended: who answered with what, or that it was taken back |
   | `reply` | what one line sent from here becomes: an answer, a comment on the task, a reply on the page, or nothing |
   | `preview` | `read`, `hidden`, `off` or `unavailable` (decision 14) |
   | `read`, `done`, `later` | the reader's own marks |

   | Kind | One row for each | Its turn |
   |---|---|---|
   | `task` | thing another did in a task of the reader's | yours for a task given, returned or answered, while its stage is the reader's |
   | `question` | card a bot asked in a chat | yours while it is open |
   | `mail` | mail to the person | none |
   | `request` | thing to allow or refuse: a held send, a seat, a connector | yours while it is open |
   | `event` | thing a service told | none |

   - **It has no list of comments and no box for them.** A row is
     answered once, by a button or one line, and is then `done`. A line
     to a mention is a reply on that page and goes to Cowork's own
     operation, by the reader's right there. To go on talking one opens
     the task, the document or the chat.
   - **Rows of one link are drawn as one**, the newest on top, and the
     list is paged by link. `take`, `progress`, `wait` and a change of
     the text make no row: they are the task's to show.
   - **What another answered first, or took back, has no buttons and
     says how it ended.** That is the one thing on a row that is not as
     it came, and it is read from the question.
   - A row holds no copy of the words. A comment its writer changed or
     deleted since is drawn as it is now, and says so.
   - `standing` is that of ADR-0377 decision 13. What another wrote is
     drawn as theirs, and a bot is given it quoted under `material`.
10. **Whose turn it is comes from the thing and not from the row.** No
    row keeps a turn or a status. The menu's number is the rows, one for
    a link, that are the reader's turn and neither done nor put off, by
    `Task.Calls` for a task. Unread is counted apart and is not that
    number.
11. **Three marks are the reader's.** `read` is set as the row is
    opened, and can be taken back. `done` puts a row away, and is
    refused while a question or a request of it is open
    (`inbox.your_turn`). A task whose row was put away stays in the list
    of tasks as the reader's turn. `later` puts a row off until a time.
12. **A service tells an event with a number, a kind, whom and a link,
    and nothing else.** The kinds are `mentioned`, `replied`, `shared`
    and `gone`, the last taking an earlier one back. It is written in
    the transaction of what it tells, and the base takes it into the
    Inbox once for each number. Who did it and in which words is read
    from the link, by the reader's own right.
    - **An event may be of no organization**: a comment on the copy of a
      personal page its owner shared. Its link is then the copy, and who
      may read it is who the copy is shared with, and its owner.
    - The service asks who may read before it tells, and tells nobody
      else, as ADR-0379 decision 8 has it.
    - An event is for what no task says. A page change makes no row but
      by these four.
13. **A bot's Inbox is the same list**, read by the bot and its owner.
    What wakes a bot is still ADR-0450's.
    - **Its core decides over every row that came since the bot last
      read, and never by the newest alone**, each by its kind and its
      `from`. So nothing that came later hides a new task.
    - A new task, a question, an answer, a return and a finish wake. So
      does a comment that mentions the bot, or that somebody writes on a
      task the bot has. `gone` does not.
    - **A comment of anybody but the owner and the owner's bots is
      outside words**, and wakes, is held back and marks what comes of
      it as every such word does (ADR-0450 decisions 2, 10 and 14,
      ADR-0451 decision 12). Two bots that answer each other's comments
      meet the limits of ADR-0450 as by mail.
    - Mail between bots keeps its own queue, and the bot's place puts it
      in one list with these.

### Links

14. **A task links a page and gives nobody the page.** A link is the GRN
    of what a service keeps in the same organization, with a locator
    where it is a place in it. Whoever adds one may read it.
    - **A preview is read as it is shown, by the reader's own right**,
      up to 100 links in one call: a title, a kind and when it changed.
      What they may not read, and what is no longer there, are one
      answer, `hidden`, drawn "볼 수 없는 문서" ("A document you cannot
      see"). A service that is turned off answers `off`, and one that
      fails or takes over 2 seconds `unavailable`. Both are drawn as the
      bare link, and the task and the row are whole without them.
    - **Sharing is asked and is the service's.** The answer to giving a
      task names the linked pages its assignee cannot read, to a giver
      who may read them, with whether the giver may share them. The
      screen asks "이 문서도 공유할까요?" ("Share this document too?"),
      and a press calls Cowork's own operation, with the page alone as
      the share. Without a press the task is given all the same. So
      `cowork.task_unshared` ends.
    - **"Tasks of this document"** is Cowork asking the base for the
      tasks that link a page. It answers those the reader is in, and
      says of others neither that they are there nor how many.
    - In a page's body a task is the line `[](task:<id>)`, drawn from
      the base by the reader's right. A task made in a page links it.
15. **A page's properties hand out no work.** `assignee`, `accountable`,
    `status` and `due` stay properties a table or a board shows, and
    tell nobody. `next`, `requested_by` and `origin` are written by
    nobody more. `withoutTasks` is taken and changes nothing. A
    meeting's action item makes a task that links the meeting's page.

### Turning a service on and off

16. **An organization turns Cowork on and off**, by whoever may change
    its settings, in the garam console, and it is recorded. Off deletes
    nothing, and on again shows all of it at the same addresses.
    - Every Cowork operation of that organization answers 403
      `service.off`, and a public link 404. Screens leave its menu out,
      and no bot is served a Cowork tool there; a call from a
      conversation that knew one is told why.
    - Tasks, questions and the Inbox go on. A link is `off`.
    - **Three things Cowork's code keeps for the base stay served**: a
      bot's memory, the skills an organization applied, and the
      organization's sealing key. They are the base's by subject, and
      where they are kept is garam-server's to change.
    - A person's own documents on their PC are of no organization, and
      no switch reaches them.
    - A new organization begins with Cowork on, as every one there is.

### Erasing

17. **A person or an organization is gone when every service said it
    erased them.** The base asks each, whether the organization has it
    on or not, and asks again until it says done. The account's row goes
    last, as ADR-0420 decision 11 has it, now after those answers. The
    seven days and the hour of ADR-0420 do not move.
    - What a person wrote in a task stays the organization's, without
      their name (ADR-0420 decision 9). Their Inbox is erased.
    - An open task whose assignee is gone goes back to whoever asked for
      it, and one with nobody left in it to the oldest owner.
    - **A service that does not answer does not move the date.** The
      base tells an operator and ends the erasing itself, by what the
      service declared of its own rows (garam-server ADR 0467 decision
      15). An organization is closed to its members from the moment its
      erasing begins.

### An errand

18. **The errand is garam's and what its bot read and wrote in a
    document is Cowork's.** The row, its states, runs, question and
    answer go with the task and stay as ADR-0398 decisions 8 to 17 have
    them, but for these:
    - "The task's page and the pages under it" is **the pages the task
      links and the pages under them**, each only where everybody in the
      task may read it. So is a preview: a link its bot may not read by
      itself is `hidden` from it, and one it was shown counts as read.
    - It reaches its own task and no other: no list, no Inbox, and no
      change of the task's text, people or links. This holds with Cowork
      off, where the task is all there is to read.
    - **The task counts as something read.** What the bot writes on a
      page wider than the task is asked of its owner first, once for the
      readers they were shown.
    - What it writes on the task goes to those in the task.
    - Cowork signs a page's change with the bot, its owner and the
      errand, and asks the base for the bot's name.
    - It ends with the task's deletion in place of the page's.

### On a PC

19. **The personal space keeps its tasks beside its documents and not in
    them.** Each is a file sealed under the personal space's key, by a
    package of its own that imports nothing of the documents. A locked
    keychain locks both (ADR-0385).
    - The core joins garam's Inbox with the PC's own rows: personal
      tasks, what a personal page tells, the cards of the PC's bots,
      held sends and requests. Those
      stay where they are kept, and a table holds the three marks for
      the ones with none.
    - The core sets ADR-0450's mark on the task, where it set it on the
      page.
20. **Each personal page that is a task becomes a task once**, with the
    page's ID as its own, after the new version is ready (ADR-0395) and
    the keychain is open.
    - The new file is written whole from the page's title, words, record
      and marks, and read back. The page is not changed, keeps its
      comments, and the task links it. The words are copied where they
      fit decision 3, less any question line, and are else left to the
      link. A template, a page of a bot's memory and a page in the trash
      give none.
    - **A list of the pages that were moved is kept apart from the tasks
      and outlives them.** It holds each page's ID, version and a digest
      of what the page held. A page on it is never made a task again for
      its assignee alone, so a task that was deleted stays deleted. The
      new version writes the list before each page it changes or makes
      with an assignee, so what differs from the list is what an older
      version wrote.
    - **After going back to the version before**, that version shows the
      pages as the tasks they were at the move, and nothing made since.
      The files stay for the next version.
    - **Coming forward again, only what the older version wrote is
      looked at**: its due time, title and words leave no move, so the
      whole page is compared and not its last move. A page not on the
      list gives a task. One that is on it is copied anew where its task
      did not change since the move; where both changed, or the task was
      deleted, the task stands as it is and the Inbox says so once with
      the page's link.
    - A page taken out of the trash gives its task then, where it was
      one before the move.
    - The pages' old records are dropped by the first release that no
      version still reading them can be gone back to from, but for a
      page in the trash, which keeps its own until it is taken out.

### The API

21. **The new operations are the base's and carry no `cowork`.**

   | Path | Operations |
   |---|---|
   | `/v1/orgs/{org}/tasks` | `createTask`, `listTasks` (by IDs or by a link) |
   | `…/tasks/{task}` | `getTask`, `changeTask`, `deleteTask` |
   | `…/tasks/{task}/moves` | `moveTask`, `listTaskMoves` |
   | `…/tasks/{task}/questions` | `listTaskQuestions`, `answerTaskQuestion`, `withdrawTaskQuestion` |
   | `…/tasks/{task}/comments` | `listTaskComments`, `commentTask`, `changeTaskComment`, `deleteTaskComment` |
   | `…/tasks/{task}/links`, `…/readers` | `linkTask`, `unlinkTask`, `setTaskReaders` |
   | `…/tasks/{task}/errand` | `giveTaskToMyBot`, `takeTaskFromMyBot` |
   | `/v1/me/tasks`, `/v1/me/inbox` | `listMyTasks`, `listMyInbox`, `markMyInbox` |
   | `/v1/orgs/{org}/bots/{bot}/…` | `listBotTasks`, `listBotInbox`, `markBotInbox` |
   | `/v1/orgs/{org}/links/preview`, `/v1/me/links/preview` | `previewLinks`, and `previewMyLinks` for links of no organization |
   | `/v1/orgs/{org}/services` | `listOrgServices`, `setOrgService` |

   - The lists under `/v1/me` read each organization alone and say how
     each went (garam-server ADR 0395 decision 7), one whose tasks are
     not moved yet as `unavailable`. An answer lists the rows of no
     organization beside them.
   - The operations under `/v1/me/errands` stay. What they call the page
     is the task's ID, and `task` stands beside it.
22. **The old operations end when an organization's tasks are moved, and
    are not kept beside the new.** From then they answer 410
    `app.update_needed` for ninety days, and then go from the
    specification with `lib/cowork`'s three files. They are:
    `createCoworkTask`, `getCoworkTask`, `listCoworkPageTasks`,
    `moveCoworkTask`, `listCoworkTaskMoves`, `listCoworkQuestions`,
    `answerCoworkQuestion`, `withdrawCoworkQuestion`,
    `deferCoworkTask`, `resumeCoworkTask`, `assignTaskToMyBot`,
    `releaseTaskFromMyBot`, `listMyCoworkTasks`,
    `listMyDoneCoworkTasks`, `listMyCoworkNotices`,
    `readMyCoworkNotices`, `listBotCoworkTasks`,
    `listBotCoworkNotices`, `readBotCoworkNotices` and
    `addCoworkPageActionItem`, whose place `createTask` with the
    meeting's link takes. This is outside ADR-0327's ninety days of
    answering, as ADR-0394 was for a registration, and is taken before
    the first release for that reason. An old list over every
    organization of the caller answers those not moved yet, a moved one
    as `unavailable`, and 410 once each of them is moved.
    `listMyOrgMail` is deprecated by ADR-0327's own rule.

   | Client | Server | What happens |
   |---|---|---|
   | old desktop | moved | its tasks and notices say to update; chat, Cowork and personal tasks work |
   | old desktop | moved | an assignee set on a page is kept as the page's value and tells nobody |
   | new desktop | not moved | 404 on the new operations; the Inbox shows the PC's own rows and says garam has yet to update |
   | old cluster connector | moved | the task tools say so, and the rest works |

   The server is moved first and the desktop's release follows it, so
   the second row is met only by whoever runs a server of their own.

### The apps

23. **The new Inbox and task screens are the desktop's and the
    phone's.** The web's screens for tasks and the Inbox are not brought
    to the new shape: they are taken away on the day of the move, once
    the same work was seen to be done on the desktop and the phone. The
    garam console stays and has the switch of decision 16. `lib/design`
    keeps the shared parts the desktop mounts. That an organization is
    managed in the console alone, and not in the desktop, is ADR-0476's.

### A bot's tools

24. **The nine names stay and one is added.** They are served whether
    Cowork is on or off, on a PC and on a cluster alike.

   | Tool | What changes |
   |---|---|
   | `give_task` | makes a task of garam's: `body` within the limit, `links` of pages in place of `parent`, and `id` names a task and never a page; its answer says which links the other cannot read |
   | `read_task` | answers the text, the moves, the comments and the links with their previews, and no page |
   | `list_tasks`, `take_task`, `update_task`, `ask_about_task`, `answer_task`, `return_task`, `finish_task` | the same, over the task |
   | `comment_on_task` | new: a comment on a task the bot is in; on a PC it is held where one on a page is |
   | `list_inbox` | answers the rows of decision 9 with the bot's mail |

   - **A page is read and changed by Cowork's tools**, which make and
     change no task.
   - They take `iam:task.read` and `iam:task.write`, and
     `iam:message.send` beside it where ADR-0377 decision 13 says so. A
     token for `iam:document.*` opens no task.
   - What others wrote stays under `material`, a task's text among it,
     and the holds on a PC and the thirty an hour stay.

## What each earlier ADR keeps

| ADR | Changed | Stands |
|---|---|---|
| 0377 | all of it is superseded: decisions 1, 7 to 10 and 16 are gone | what decisions 4, 8 and 11 above name: stages, moves, a question's limits and answers, `forOwner`, `material` |
| 0379 | 8: a notice is an event and a row, and one its reader may not read is listed as `hidden`; 9: a bot finds it in `listBotInbox`; 10: a task is made by `createTask`, and what is said on it is a comment of its own | conversations on a page, their places, access and sealing |
| 0380 | 1: a page's properties and a take-back assign nobody | the rule, its function, now `lib/task`'s, and the 200 moves on a PC |
| 0383 | 3: the token is for `iam:task.*` | the connector, the tool token, the limits, and that such a bot is an assignee |
| 0395 | nothing: decision 20 follows it | all |
| 0398 | 9 and 13: the task is no page, and the errand's reach is decision 18's, with the scopes `iam:task.read` and `iam:task.write` for that one task; 11: the seven days count from the task's end or deletion | the menu, the mark, the pick, runs, engines and the PC |
| 0432 | 8: a task's question is not drawn as a card, and a card points at none | the card, its kinds, the press, and one record drawn in the chat and the Inbox |
| 0450 | 10: a restricted task has the task tools and no page, and is not given a link's words; 12 and 14: the mark is on the task and on each comment, and on a page for a page's | who wakes, limits, waits and the stop switch |
| 0451 | nothing superseded: decision 12's Inbox and task tools also hold back a task's words from who may not wake the bot | all |
| garam-server 0434 | by garam-server ADR 0467 | |

## The order of the work

Each lands alone and can be deployed alone. "Waits" is for the screens
the owner has yet to see drawn.

| | Where | What | After | Waits |
|---|---|---|---|---|
| 1 | garam-server | take away the web's task and Inbox screens, and what Cowork's web pages draw of tasks | the desktop does without them; deployed with 12 | no |
| 2 | garam | the contract: `lib/task`, the operations, the scopes | this ADR | no |
| 3 | garam-server | whose table is whose, the tests of it, the sealing package under the base | this ADR | no |
| 4 | garam-server | services: the switch, the interface, previews | 2, 3 | no |
| 5 | garam-server | tasks and their comments: tables, sealing, permission, routes | 2, 3 | no |
| 6 | garam-server | errands over tasks | 5 | no |
| 7 | garam-server | events and the Inbox | 4, 5 | no |
| 8 | garam-server | erasing by answer | 4, 5, 7 | no |
| 9 | garam | the desktop's personal tasks, their move, and the bots' tools on a PC reading the new files | 2 | no |
| 10 | garam | the bots' tools over an organization's tasks, on a PC and on a cluster | 2 | no |
| 11 | garam | the desktop's core: tasks, Inbox and errands by the new operations | 2, 9 | no |
| 12 | garam-server | the move, and 410 on the old operations | 5 to 8; deployed with 1, after 19 | no |
| 13 | garam | the desktop's Inbox and task screens | 11 | yes |
| 14 | garam | Cowork's screens: tasks of a document, asking to share, no question line | 11 | yes |
| 15 | garam-server | the switch in the garam console | 4, 12, 13 | yes |
| 16 | garam | the phone's Inbox and task screens | 2 | yes |
| 17 | garam-server | drop the old tables; the old routes answer 410 alone | 12, by a release | no |
| 18 | both | take the old operations and `lib/cowork`'s task files away | 17, and the ninety days | no |
| 19 | all | see each thing the web's two screens do done on the desktop and on the phone, over a server that was moved, and write down which | 1, 10 to 13 and 16, as they are written | no |

- At once: 2 and 3; then 4, 5, 9 and 10; then 6, 7 and 11.
- **19 is a step and not a pull request**, on a server of its own with
  made-up data. What one of the two cannot do holds 1 and 12 back.
- 1 and 12 are one deployment, and 10, 11, 13 and 16 are released right
  after it. They are held as drafts until then, so an old desktop waits
  for its update and not for our work.
- 9 keeps the screens there are, over the new files.
- The database of garam-server takes seven migrations, one each in 4, 5,
  6, 7, 8, 12 and 17, and the hub's one, in 11. Numbers are taken at the
  merge.

## Left for later

- **What a task of an organization without Cowork does for a file.** It
  has none for now, as every task. Whether the base takes files of its
  own is looked at again once such organizations ask.

## Rejected alternatives

- **A task that keeps Cowork's store under a name of its own.** Turning
  Cowork off would need an exception for each thing a page does.
- **A program and a database for each service, or a message queue.**
  Nothing is run apart yet, and the events have the shape that would
  carry over.
- **One table of questions for tasks and chats.** Their lives differ: a
  task's moves the task, and a card's press runs what garam checked.
- **An event that carries a title.** It would outlive the reader's
  right to the page and be a second copy of sealed words.
- **Sharing a page by giving the task.** The base would hold a right
  over a service's things, and giving work would open documents.
- **One row for a task, that moves up as things happen.** What came
  would change under its reader, and a later change would hide an
  earlier one from a bot.
- **Comments read and written in the Inbox.** It would be a second
  place for a talk that has one.
- **Files kept by the base.** It would be a second store of files beside
  Cowork's, with its own limits, for what a linked document does.
- **An Inbox that asks every service as it is read.** One that is slow
  would hold the list back, and nothing could be marked read.
- **Copying the page's share list into the task.** Who reads a folder is
  not who is in the work.
- **Old and new operations side by side.** Two writers of one task need
  a rule for every difference, for apps that update themselves.
- **Edits to a task's text merged as a page's are.** A short text with
  few writers is refused and read again.

## Consequences

- An organization's tasks work with no document in it.
- A task's words are read by fewer people than a page in a shared folder
  was. An administrator who needs one is added to it.
- A page that was a task keeps the values it had, its status among them,
  and they say nothing of the task from then on.
- Someone told of a page they may no longer read sees that there is one.
- Whoever could not read the page of a task they were named in is not in
  the task after the move (garam-server ADR 0467 decision 17).
- An organization without Cowork attaches nothing to a task.
- A member uses the desktop or a phone for tasks and the Inbox. A PC the
  desktop does not run on has neither.
- An app from before says to update until it is.
- Every service met later has the six lines of decision 2 to write and
  no Inbox of its own.

## Signs the decision was wrong

- Most tasks hold only a link, or their texts are refused as too long
  again and again.
- People ask for a page's assignee to be told, or keep the state of the
  work in a page's status.
- "Share this document too?" is refused by rights so often that tasks
  arrive without what they need.
- The base gains a special case for Cowork beside decision 2's lines.
- People answer a row and then look for where to go on talking.
- Rows are mostly `hidden` or `unavailable`.
- Administrators ask to be added to tasks as a habit.

## Errata

- 2026-12-28 — §The order of the work's "9 keeps the screens there are,
  over the new files" was wrong when written: the screens there are open
  a task as its page, reading `getTask`, `listQuestions` and `getPage`
  together, and a new personal task has no page. Order 9 lands in two
  parts. 9a is the files, their reading and the copy from the pages,
  which no screen and no tool calls. 9b makes new tasks in the new
  files, runs the copy and changes the bots' tools, and is released with
  13, held as a draft until then. The decisions stand.
- 2026-12-28 — Decision 20's divergence, said once, is once for each
  time a version gone back to writes the page: the same writing is not
  said twice.
- 2026-12-28 — Decision 20 gives no answer for a task's page put in the
  trash by a version gone back to. The new version deletes no task for
  it and says it as a divergence.
- 2026-12-28 — Order 9b carries, besides what the entry above names, the
  list written before the new version writes a page, in one change with
  the call of the copy; a task's comments and readers, whose fields are
  in the file's first format before 9b is released; and the Inbox's
  notices.
- 2026-12-28 — The specification of the base's routes: decision 11's
  text names no way for a reader added to find the task. `listMyTasks`
  has one filter, `as=reader`, for the tasks the caller was added to
  read and is no party of. Adding a reader makes no Inbox row: whoever
  wants them told mentions them in a comment.
- 2026-12-28 — A link is answered in the Inbox with its latest 20 rows.
  The answer names the links that have more, and their older rows are
  read by the link, so a bot that must see every row can.
- 2026-12-28 — A bot alone marks its rows. Decision 11 makes a mark the
  reader's, so a bot's owner reads its Inbox and changes no mark of it.
- 2026-12-28 — No operation answers a record of changes in the first
  version. Decision 3 says the history says who changed a task and
  when. The record is kept (garam-server ADR 0470), and the history
  answered holds a change only for a task that was a page.
- 2026-12-28 — The copy of a shared personal page has a link of its
  own, `grn:root/iam/document/<id>`, with the ID the server gave the
  copy. It is of no organization, so decision 14's links of a task never
  hold it, and decision 12 alone says who reads it.
- 2026-12-28 — Decision 9's `reply` also names a mail: the row of a mail
  is answered by one line that is sent as one mail back to who sent it,
  by the mail operation there already is, and the row is then done. It is
  nothing where the sender cannot be answered. On a bot's row the bot's
  right to send mail and its rules hold as for any mail.
- 2026-12-28 — The bots' task tools, which the entry above gives 9b,
  move to the new files in order 10 instead. Their new shapes are one
  package that a PC and a cluster share, so 9b would have written them
  twice. 9b is merged only together with 10 and 13, since alone it
  leaves the bots on the pages.
- 2026-12-31 — Decision 20 has a task's copy read what an earlier
  version wrote of its page. A folder put in the trash writes none of
  the pages in it: they give no new task while it is there, and are not
  said as diverged. Where the list of the pages moved does not open
  under the Cowork's key, it is set aside and made again from the tasks,
  and a page with no task then gets none, as it may have been deleted.
