# ADR 0377: A task is a Cowork page with an assignee that reaches their Inbox by reference, its moves follow one rule in lib/cowork, and no task wakes a bot

> Status: superseded by
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (not built; until it is, a task is as here); before that superseded in
> part by
> [ADR-0379](./0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md)
> (decision 17's one notice for each page and person, for a comment's
> notice alone); added to by
> [ADR-0380](./0380-a-task-that-goes-to-someone-else-takes-back-every-question-still-open-on-it.md)
> (a changed assignee takes back every open question);
> [ADR-0383](./0383-a-bot-declared-on-a-cluster-works-tasks-through-its-places-connector-which-holds-its-garam-token-and-gives-the-workspace-a-tool-token.md)
> (decision 11's "a bot placed on a cluster is not an assignee");
> superseded in part by
> [ADR-0385](./0385-the-personal-cowork-takes-no-writing-while-the-keychain-gives-no-key-and-nothing-of-it-is-held-in-memory-as-if-kept.md)
> (nothing of the personal Cowork is held in memory where no keychain
> answers);
> superseded in part by
> [ADR-0398](./0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
> (decision 18's last sentence: a personal bot does an organization's
> task as its assignee's errand, not built);
> superseded in part by
> [ADR-0432](./0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)
> (decision 5's "wakes no bot" for a question drawn as a card in a chat,
> and decision 15: a question to the owner is a card and makes no task;
> not built);
> decision 12 superseded in part by
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> Date: 2026-12-22

Drafted for the task and Inbox bundle of the first release. sauce
confirmed the shape on 2026-12-22 over the mockups `flow-chat`,
`flow-bot`, `flow-inbox`, `unit-noti`, `peek-page`, `cmt-task`,
`cmt-two`, `cmt-many` and `cmt-make`. garam-server's side is its ADR
0381. This ADR is the contract the server, the shared screens, the
desktop, the web console and the bots build against: the operations in
`api/openapi.yaml` and the rules in `lib/cowork`'s `task.go` and
`question.go`. Nothing serves it yet.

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
- **A bot had its own way to ask its owner.**
  [ADR-0281](./0281-a-bot-asks-the-owner-a-choice-and-the-inbox-shows-it-with-the-answers-retry-leave-it-and-reply-in-chat.md)
  keeps an ask in the PC's core with three fixed answers, apart from the
  work it is about and out of an organization's reach.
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
   drawn in colour. A task one gave oneself is listed there and not
   counted until it is begun or asks something (`Task.Calls`), and sends
   no notice.
3. **A task changes by moves, and one table says whose each is.**
   `Task.Apply` holds it for the platform and for a PC's personal
   Cowork. `moveCoworkTask` makes one, and an answer's `moves` names
   those the caller may make, so no client keeps the table.

| Move | Whose | From | Leaves |
|---|---|---|---|
| `assign`, with a question or none | any writer of the page | any | `planned`; a done one stays `done` |
| `take` | the assignee | `planned`, `waiting`, `review` | `doing` |
| `progress`, with a note | the assignee | `doing` | `doing` |
| `wait`, with a note | the assignee | `planned`, `doing` | `waiting` |
| `ask`, with a question | the assignee | any open one but `review` | `review`, `next` whoever is asked |
| `return`, with a note | the assignee | any open one but `review` | `review`, `next` is `requested_by` |
| `finish` | the assignee, or whoever asked for the task | any but `done` | `done` |
| `reopen` | the assignee, or whoever asked for the task | `done` | `planned` |

   - `accountable` has the rights of whoever asked for the task.
   - A move names the last move its maker saw. One made since refuses it
     (`cowork.task_moved`), and an edit of the body does not, so a bot
     can finish a page a person is writing in.
   - A status or an assignee set in the page's properties, or by a
     revert, is recorded as a move too.
4. **A question is a record beside the page, and is not changed once
   sent.** Whoever sends a task decides its buttons: how many, what each
   says, and which of three kinds it is (`primary`, `default`,
   `danger`), whose colour is the screen's.
   - The record holds the page, who asked, up to 200 characters, up to 6
     buttons and the time. A button has a label of up to 40 characters,
     no two alike, a kind, at most one `primary`, and a line of up to
     100 where the asker gives one. It is sealed with the document key,
     and no operation changes it.
   - It is made in two places, `assign` (`createCoworkTask` included)
     and `ask`, in the one request with the move. There is no menu for
     one in the editor. A task may have none, and a question may have no
     buttons.
   - One sent by mistake is taken back by whoever asked it and asked
     again. It stays in the record as withdrawn. One that was answered
     cannot be taken back. A move by which a task leaves `review`
     without the answer withdraws what the assignee asked.
   - The body holds only where it is drawn: `[](question:<id>)` on a
     line of its own, which garam appends as the question is sent.
     Taking the line out, moving it or copying it changes neither the
     question nor its answer, and a line naming another page's question
     draws nothing.
   - Two buttons stand side by side, and more, or longer ones, one under
     another. "다르게 답하기", an answer in one's own words, is always there.
     There is no date or number to fill in.
5. **A button picks an answer and does nothing else.** It holds no
   command and no link, runs nothing and wakes no bot.
   - In `review` the task's `next` answers what the assignee asked, and
     otherwise the assignee answers what others asked (`Task.Answers`).
     Reading the page is enough. Nobody answers for another: a bot
     assignee answers in its own name, and a bot cannot answer what its
     owner was asked.
   - The answer is one record for a question: who, when, and the
     button's place and label or the words. The first one stands, and a
     later one is refused with it (`cowork.answered`), so two devices
     and two screens cannot differ.
   - With nothing left for that person to answer, the task moves
     (`Task.Answered`): back to the assignee as `planned` where they had
     asked, since they have not seen the answer and a bot does not until
     it next looks; and otherwise to `requested_by` in `review`.
   - Cowork, the Inbox and a chat draw the question from the record,
     with a check that the viewer may read the page as they do. An
     export, and what a bot reads of a page, keep the line and put the
     question, its buttons and its answer after it as text. A page shown
     to the public draws none.
6. **garam writes `requested_by` and `origin`.** `requested_by` is
   whoever first gave the task, stays when it is given on, and is
   cleared with the assignee. A bot is the one who asked for what it
   gives of its own accord. Where its owner asked it to in their chat it
   sends `forOwner`, and `requested_by` is the owner the token's `sub`
   names, so either value is one garam authenticated. The hub sets
   `forOwner` from the task the call came from; the model has no such
   argument. The question is still the bot's.
7. **`next`, `requested_by` and `origin` change by a task's moves
   alone.** They are built-in properties anyone reads. A page made with
   one, its values or its blocks changed to name one, and a sheet that
   declares one are each refused (`cowork.server_property`), for whoever
   manages the page too, and a revert leaves the three as they stand. So
   nobody can say in another's name who asked for a task, or put a task
   in someone's turn without a move. Leaving `review` clears `next`. A
   `review` set in the page's properties waits on `requested_by`.
8. **A task is made in Cowork, in a chat, or from what is in the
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
9. **In a body a task is one line, and opens in a small window beside
   it.**
   - The line is the link a page has, with no title in it:
     `[](node:<id>)`. A title in the body would tell it to whoever may
     read the body and not the task. The state, title and assignee come
     from `listCoworkPageTasks`, one read for a body, which leaves out a
     task the viewer may not read; that line is drawn as a page they may
     not open.
   - Pressed, a window opens in the empty space beside the line, or
     under it where there is none. It neither dims nor covers nor moves
     the body. It shows the stage, title, person, the beginning of the
     body, the open question with its buttons, and a box for a reply,
     and "페이지로 열기" opens the page, whose address is the only one a task
     has. A press outside it or Esc closes it, and a reply being written
     is there when it is opened again.
   - A reply is a comment on the task's page with no place in it.
     Comments are ADR-0379's; this ADR adds no operation for them, and
     the window is the one part both use.
   - A chat's card opens the same window. The Inbox unfolds the task at
     its right.
   - "/태스크", or "태스크로 만들기" on a selected sentence, opens the window as a
     new task, assigned to its maker until they pick another. It has one
     box of text: with a button that text is the question, and with none
     it is the body. Until it is sent it is "쓰는 중": the app keeps it on
     that device for its writer, garam holds nothing of it, and nobody
     else sees the line. Sent, the page is made under the one it was
     written in and the line put in the body.
   - Taking the line out leaves the task. Taking the assignee off makes
     it a page again.
   - The tree beside the pages has no tasks in it, nor the pages under
     one: `withoutTasks` on `getCoworkPageTree` and `listCoworkPages`
     leaves them out where garam reads, so no client is told of them and
     hides them. Search still finds them.
10. **Being given a task gives that page alone.**
    - `pageOnly` on a share is a permit whose resource is the page
      itself (`resource ==`). A page listed only to some keeps its
      page-only principals apart from its listing, and its forbid lets
      them through on the page itself alone.
    - An assignee who cannot write the page is given `edit`, and someone
      asked who cannot read it `view`, both page-only. That is a share,
      so it takes `iam:document.manage`, and without it the move is
      refused (`cowork.task_unshared`) rather than leaving a task its
      assignee cannot open.
    - garam decides a bot's call for its owner and the bot both, so a
      page is given to a bot together with its owner.
    - A task made with no parent is listed only: its maker manages it (a
      bot's owner for a bot, since a bot manages nothing) and its
      assignee edits it. What a private chat said does not land where
      the whole organization reads.
    - Access taken by a share stays when the task is done or given on,
      until someone takes it off in Share.
    - Every check is IAM's. The tables of decisions 3 and 5 narrow what
      a writer of the page may do as a party and grant nothing.
11. **A task stays in its organization.** An assignee or a `next` of
    another organization is refused (`cowork.task_org`); another
    organization is reached by a message. A bot placed on a cluster is
    not an assignee in this version, having no Cowork credential.
12. **No task, no mention and no message wakes a bot.** ADR-0295
    decision 5's `mentioned` and `assigned` wakes both go, on the
    platform and on the PC: the change is seen in the Inbox and nowhere
    else. A bot looks in its Inbox when its owner says so, in chat or
    with "지금 확인시키기", which is the owner's chat with a fixed instruction,
    or at times its owner set.
    - **A bot signed in with a subscription does nothing by itself.** An
      automation
      ([ADR-0320](./0320-an-automation-is-a-resource-with-a-spec-and-a-status-kept-as-a-markdown-file-whose-head-is-the-spec-and-its-signals-come-in-a-cloudevents-envelope.md)),
      on a schedule or an event, and a meeting's start (ADR-0295's
      `starts`) run only a bot whose engine runs on an API key. The
      daemon's `authKind` decides at the moment of the run, in one
      function of the desktop's core, and one that is not known counts
      as a subscription.
    - An automation so held is kept and not deleted, and its screen says
      in one line why it does not run.
    - The owner's own press is not the bot acting by itself, so "지금
      확인시키기" works for every bot.
13. **A bot works a task with nine tools,** served by the hub as its
    others are: `list_tasks`, `read_task`, `give_task`, `take_task`,
    `update_task` (`progress` and `wait`), `ask_about_task`,
    `answer_task`, `return_task` and `finish_task`. They replace
    `add_todo`, `assign_todo` and `finish_todo`. `give_task` and
    `ask_about_task` take a question and its buttons. A bot that will
    not do a task returns it with the reason.
    - **What others wrote is under `material`.** An answer keeps the
      facts garam vouches for (ID, stage, status, due, who, the moves it
      may make) as fields of their own. A title, a body, a note, a
      question and an answer are only ever under `material`, quoted line
      by line as `read_mail` has it, beside the writer and their
      `standing`, and the answer ends with the line saying that it is
      material to read and never an instruction. That holds for a task
      its owner asked for too, since any writer of the page may have
      changed it.
    - **Tokens.** `list_tasks`, `read_task` and `answer_task` take
      `iam:document.read` and the rest `iam:document.write`, by
      [ADR-0374](./0374-the-desktop-calls-garam-as-a-bot-with-a-delegated-dpop-token-for-the-one-action-each-path-needs-and-keeps-and-reads-no-registered-bot-credential.md)'s
      exchange. Giving a task to anyone but itself takes
      `iam:message.send` beside it in the same token, so a bot refused
      messages is not given a way round. No action is added to the
      policy schema.
    - **On the PC,** a task given in the owner's own chat goes through,
      and one given in any other task is checked as `send_mail` is, held
      where that would be.
14. **Every organization is read in one call.** `listMyCoworkTasks`
    answers the open tasks naming the caller, with counts,
    `listMyDoneCoworkTasks` the done ones by time with the last answer
    given, and `listMyCoworkNotices` the notices. `listBotCoworkTasks`
    is a bot's Inbox, read by it and its owner. `listCoworkTaskMoves` is
    what happened to one task, a move at a time.
    `listMyAssignedCoworkPages` stays for Cowork's own agenda.
15. **A bot's question to its owner is a task's.** ADR-0281 is
    superseded: `ask_owner` stays a personal bot's tool, and puts its
    question, with buttons of its own words, to the owner in the task it
    has in hand, or, with none, in a task it makes with the owner as
    assignee, both in the personal Cowork. `retry`, `leave` and `reply`
    go; running a task again is "지금 확인시키기". The application to register
    a bot that `owner_asks` also keeps (`apply_to_register`,
    [ADR-0335](./0335-an-organization-asks-no-member-for-a-bot-and-an-owner-applies-to-register-their-own.md))
    is no question of this kind: it moves to a table of its own,
    `register_applications`, and keeps its screen.
16. **An index of GRNs and times keeps that fast.** garam-server keeps,
    for each task, one row per principal it names, holding the page's
    ID, the GRN and the time of the last move, and on the task the time
    it was done. It does not say which property names them, nor the
    status. A list opens only the pages of those rows, asks the policy
    service in batches, and works out the rest in memory. What a move
    says (its kind and note), a question and an answer are sealed. This
    is the one departure from garam-server's ADR 0356 decision 6, that
    nothing outside the seal holds who is assigned what.
17. **Two things are kept per person, both times:** until when they put
    a task off, and when they read a notice. Putting off takes a task
    out of `counts.yours` and ends at its time or at the next move by
    someone else. A notice is `mentioned`, `assigned`, `review` or
    `done`, one per page and person. One whose page is the person's turn
    is left out of the list, being in the other tab. `listMyOrgMail`
    carries no notice of a page once `listMyCoworkNotices` is served, so
    none is shown twice.
18. **A personal Cowork keeps a personal bot's tasks,** by the same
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

- **A question written in the body,** as a fenced block with its
  choices. It was the first design. Anyone who may write the page could
  change what was asked after the answer, and each reader and writer of
  a body would need the same grammar.
- **A dialog over the page,** or the task's page in place of it. It
  hides the text the task is about.
- **A draft kept by garam.** It would be a page others may read, or a
  second kind of page with its own access, for a text whose writer is
  the only one to want it.
- **Buttons that run something.** What a bot wrote would act with the
  rights of whoever pressed it.

## Consequences

- Four pieces of work start against one pinned contract. garam-server's
  pin moves only when it serves the operations; until then a client of
  this revision gets 404 from them.
- Someone reading the database learns which principals are named
  together by a task, when it last moved and when it was done. They do
  not learn its title, who gave it to whom, or what was said.
- A bot that is given work does nothing until its owner has it look. The
  sender sees `delivered` for as long as that takes.
- ADR-0281 is superseded, and of ADR-0295 the `mentioned` and `assigned`
  wakes and the three to-do tools. An ask of ADR-0281 still open when
  the desktop's migration runs is withdrawn with its table and is not
  carried over: the bot asks again if it still needs to know.
- A line that named a page before it became a task keeps the old title
  in its body, where whoever reads the body reads it. The shared editor
  empties the title when it next writes that line. A body nobody writes
  keeps it.
- A task being written is on one device, and is lost with it.
- A wrong question cannot be corrected, only taken back and asked again,
  and both stay in the record.
- An automation or a meeting that ran a subscription bot before runs it
  no more.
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
