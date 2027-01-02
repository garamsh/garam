# ADR 0505: Each piece of a bot's work has processes and rights of its own, so a bot has several chats and workers at once

> Status: accepted, built in part (workers, and further chats of a bot
> of this PC; the chats of an organization's bot take turns as the bot);
> supersedes
> [ADR-0265](./0265-a-bot-has-one-chat-and-its-screen-shows-the-chat-beside-its-work-and-settings.md)
> (decision 1, that a bot has one chat) and in part
> [ADR-0219](./0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)
> (decision 9, one task at a time for a bot) and
> [ADR-0446](./0446-the-owners-chat-with-a-bot-on-their-pc-is-one-conversation-and-goes-on-from-the-chats-latest-messages-where-the-engine-cannot.md)
> (decision 1, one conversation for a bot); amends
> [ADR-0302](./0302-the-work-tab-lists-the-items-of-a-bots-workers-and-subagents-as-the-daemon-reports-them.md)
> (what a worker is) and
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> (decisions 1, 14, 17 and 18, for a bot's own workers); decision 8
> amended by
> [ADR-0506](./0506-a-bot-reads-and-writes-github-by-garams-tools-and-the-shell-of-a-turn-nobody-asked-for-does-not-reach-it.md)
> (a worker's shell reaches no GitHub)
> Date: 2027-01-02

Decided by the owner (sauce) and the COO on 2027-01-01 and 02: a bot on
a PC starts workers, goes on talking to them and dismisses them; a bot
has several chats whose work goes on at the same time; both stand on one
base, where processes and rights belong to a piece of work and not to
the bot. The daemon's part is bot ADR 0158.

## Contents
- Context
- Decision
- What the screens are given
- The order of the work
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **A bot works at one thing at a time.** The hub gives it one task, and
  the daemon, its host and its adapter each hold one. A long task keeps
  the owner's next word waiting.
- **The rule that a run's processes and rights end with it must stay**
  ([ADR-0480](./0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
  decision 12, bot ADR 0149). It rests on a workspace with one adapter
  that runs one task.
- **An errand is work apart already.** It runs in a hidden Bot of its
  own at the daemon, stopped between runs, with its owner's bot's model
  keys by a link and nothing else of it
  ([ADR-0419](./0419-an-errand-runs-in-a-hidden-bot-of-its-own-on-a-personal-plan-or-a-key-behind-the-gateway-and-says-in-a-line-why-it-cannot.md)).
  So is a restricted task. Two such Bots run at once today.
- **A worker differs from an errand** in that it has a shell, that
  another bot gives it its work, that its end matters to that bot, and
  that its files matter after it.
- **How it is used:** one lead bot with about ten workers a day, each
  with a copy of a repository, for minutes to hours.
- garam-server lets a session hold 100 open runs of one registered bot
  (`beginBotRun`). The desktop ends those whose turn is over as it
  begins one.

## Decision

### The unit

1. **A piece of work is a conversation that runs by itself: a chat, or a
   worker.** Each has a Bot of its own at the daemon, a **side Bot**,
   but for the bot's first chat, which stays in the Bot there is. So one
   Bot at the daemon is still one workspace, one adapter and one run at
   a time, and everything that is bound to those is bound to the work.

   | Bound to the work | Stays the bot's |
   |---|---|
   | the sandbox and every process in it, its memory groups | its name, role, SOUL, instructions and skills |
   | a run's way to the hub and its tokens, new for each turn | `MEMORY.md` and `memory/` |
   | the run at garam | the logins in its home folder |
   | the secrets a worker was given | its secrets, connectors, switches and limits |
   | `/tmp`, sockets, the adapter's own files, the engine's record | its browser, and its registration |
   | the worktree of a chat, the whole work folder of a worker | the files in its work folder |

   - **A turn ends as it does now.** Each turn of a side Bot is a run:
     its processes end before the next begins, and its way ends with it.
     Nothing of ADR-0480 decision 12 is loosened, since nothing that
     holds it is shared by two pieces of work.
   - A side Bot is hidden: no list, state, contact or count of bots has
     it. To the hub, garam and the owner it is its bot. A call from it
     is a call of that bot in that chat, or of that worker.
   - What is neither a chat of its own nor a worker, such as a task, an
     automation and another bot's message, takes its turn in the first
     chat's Bot as today.
2. **It widens how an errand runs and not the errand.** The hidden Bot,
   the copy of the owner's bot's fields one by one, the link to its
   model keys and the stop between runs are made common to both. The
   errand's own service stays: what it starts, its tools, its token and
   its end are garam's, and a worker's are the lead bot's.
3. **Its first place is the host sandbox of a PC.** A bot in a container
   or a virtual machine has no workers yet, and its chats take turns in
   its one workspace. Nothing is decided for a bot on a cluster, and
   nothing here stands in its way: a side Bot is a declared Bot that
   names the one it works for.

### Several chats

4. **A bot has any number of chats with its owner,** each with its
   messages, name, archive, unread mark, engine's conversation and its
   turn in hand. Turns of two chats run at the same time, and those of
   one in order.
   - A chat is made by its first message. Its name is the name the bot
     gives its first work (`name_work`), else the first words of that
     message, until the owner names it. Nothing is asked before.
   - A chat's own side Bot is made with its first turn, holds the bot as
     it is at each turn, is stopped after 10 minutes without one, and
     goes with the chat. The first chat of a bot needs none.
   - **What wakes a bot goes to the chat it is about**: a wait, a card's
     answer and a worker are turns of the chat they were made in, and
     all else is the first's. What an automation sent is shown in the
     chat it was made in.
   - Deleting a chat stops its turn, dismisses its workers, and deletes
     its messages and the engine's record. What it made in the work
     folder stays, as ADR-0446 decision 5 has it.
   - The bot's mark says it works while any of its chats does.
5. **All chats share the bot's memory and its home as they are, live.**
   There is no copy and no merging.
   - A chat reads `MEMORY.md` as each turn begins, so what another wrote
     meanwhile is there at the next turn.
   - The bot is told that its other chats may be writing: one subject is
     one file in `memory/`, and in `MEMORY.md` it changes its own line
     by a small edit and never writes the whole file again. An engine's
     edit tool refuses a file that changed since it was read.
   - **A hole stays:** a program of the bot's that reads the file, waits
     and writes the whole of it back loses what was written between.
6. **Each chat has its own worktree of the bot's repository**, as each
   conversation has now, so two chats do not change the same files by
   starting to work. A folder the bot made elsewhere in its work folder
   is one folder for all of them, and the bot is told to take a worktree
   of a repository there and not to work in the other chat's. Git's own
   locks keep the shared repository whole.
7. **The browser, the phone and the desktop of a bot are one each.** The
   turn that uses one holds it until it ends. Another is told that the
   bot's other chat is using it. A worker has none.

### Workers

8. **A lead bot starts a worker by a tool,** with a short name, the work
   in words, the copies and secrets it needs (decisions 13 and 15), and
   a model of its own engine if not the usual one. It says more to one,
   answers it, reads how it stands, stops, takes its files, and
   dismisses it. No switch turns workers on.
   - A worker is no bot of the owner's: it has no name among them, no
     memory, chat, Inbox, screen or automation. So ADR-0393's switch for
     making bots is not asked.
   - It is given garam's rules for a worker, the lead's skills and the
     work, and neither the lead's SOUL, instructions nor memory, which
     speak to the lead. What it has to know the lead writes.
   - Its tools of garam are `ask_lead` and those of the connectors it
     was given. It reaches the sites the lead reaches.
   - **A worker starts no worker.** The daemon refuses a Bot that works
     for a side Bot, and the tools are not offered to one.
   - A chat's workers are that chat's. Another chat neither sees nor
     names them.
   - **Rights are judged at every use of a worker and not only at its
     start.** A worker remembers who began the turn that started it, one
     of these, and no other turn starts one:

     | Who began the turn | |
     |---|---|
     | the owner | a turn of their chat, or what they did on the bot's task (ADR-0504 decision 2) |
     | an automation | where its list names the tool |
     | another bot of the owner's on this PC | by a message or a task |
     | the owner, in their organization | given work that the owner alone asked for (decision 22) |

     A wake by a worker, or by a wait the bot made, counts as begun by
     who began the turn that started the one or made the other.
   - A turn the owner began in a chat uses any worker of that chat. Any
     other uses those that the same one began: the same automation, the
     same bot, the same given work.
   - Of the rest a turn **sees the name, the state and the times, and
     may stop one.** It neither reads a worker's words, nor tells,
     answers, takes from or dismisses it. Decision 17 has a marked
     turn's part.
   - An automation gives a worker the connector tools its list names and
     no others, and no secret, since no list names one.
   - **A turn that may not start one is told so by the tool at once,**
     with the reason and that the bot goes on alone. It waits for
     nothing, and its work does not fail by it.
9. **The end of a worker's turn, a failure and a question wake the
   lead,** in the chat that started it, with one line that names the
   worker and says which. A turn that ends without a question is done,
   and its last words are the result. To be stuck is a question.
   - The lead does not wait in a tool. It ends its turn, and garam's
     line begins the next. What piled up while it worked is one line.
   - `ask_lead` ends the worker's turn. The lead's answer begins its
     next one in the same conversation.
   - **The owner talks with the lead and not with a worker.** What they
     say about one carries which, and garam tells the lead by the
     worker's ID. Two who direct one worker would leave the lead with a
     result it cannot place.
   - **A wake by a worker is garam's line and never the owner's word.**
     It is a wake by every rule of ADR-0450 and has the tools of one,
     with two things more: the tools for workers, and the words of the
     workers it names (decision 17). Where an automation began the work
     it has that automation's list alone. What is allowed for the
     owner's own words, for their being at this PC, or for a person's
     having written is not allowed in it, however the first turn began.
   - One line joins workers whose starting turns had the same beginner.
     A worker that bears the mark has a wake of its own.
   - It wakes a registered bot too: no one else's message is in it.
   - A worker the owner stopped wakes nobody. The lead is told in its
     next turn.
10. **Turns wait for room, by the memory of the PC.** The PC has one
    place for each 2 GiB of the limit of all bots (ADR-0469 decision
    10), at least two. Every bot's turn in hand takes one. A chat's turn
    never waits for one. A worker's begins only where one more would
    still be free after it, or where no other worker is at work.

    | PC memory | Limit of all bots | Places | Workers at once, nobody else at work |
    |---|---|---|---|
    | 8 GiB | 4 | 2 | 1 |
    | 16 GiB | 8 | 4 | 3 |
    | 32 GiB | 16 | 8 | 7 |
    | 64 GiB | 32 | 16 | 15 |

    - Waiting turns begin in the order they came, one lead after the
      other. The worker reads as waiting, with the reason.
    - Each side Bot has the ceilings of ADR-0469, and a build inside one
      waits for room as any does. A worker yields the processor to
      chats.
11. **Limits of workers**, in one place of the core: 30 a bot holds at
    once, 6 hours for one turn, 60 starts an hour for a bot, and 200
    wakes of a lead by its workers since the owner last wrote in that
    chat. Those wakes are counted apart from ADR-0450 decision 17's, and
    add no step to the chain: a day's work of a lead is more than twenty
    rounds. At a limit nothing is dropped, and the owner is told once.
12. **How long it lives.** Until the lead dismisses it, its chat is
    deleted or its bot goes. Between turns it has no process and no
    secret.

    | What happens | The worker |
    |---|---|
    | the lead's turn ends | goes on |
    | nobody speaks to it for 7 days | is dismissed, and the lead's chat says so |
    | the app is closed | its turn goes on at the daemon; what needs the app fails as a chat's does |
    | the app starts again | the hub reads how each stands and wakes the lead once for all that ended |
    | the PC or the daemon starts again | its turn is taken up as a chat's is |
    | the lead bot is stopped | is stopped with it, and waits; the lead is told as it starts |
    | the stop switch is turned on | is stopped and begins no turn; off again, the lead is told once |
    | the lead bot is deleted | is stopped, its secrets end, and its folders go as the bot's own do, into the trash |
    | the owner presses Stop on it | its turn ends, and its files stay |
    | the owner stops the lead's turn at the PC | goes on: the PC shows it, with a Stop of its own |
    | the owner stops the chat from another device | is stopped too, as that device shows no worker |

    The same holds for a chat's side Bot in the rows of the lead bot,
    the app and the PC. The owner's own turn in a chat is not stopped by
    the stop switch.

### Files

13. **A worker has a folder of its own and, for each repository the lead
    names in its own work folder, a clone.** garam makes it of one
    branch and its history, by a file that holds commits and no setting,
    hook or other branch. What the lead has not committed is not in
    it. It shares no object or setting with the
    lead's, and its `origin` is the lead's address without any user or
    password in it.
    - The worker works on a branch of its own, named after it.
    - **What it made comes back two ways**: it pushes where it was given
      the secret for that, or the lead takes its branch and named files.
      garam brings a branch as commits under `worker/<name>`, with a
      part of the worker's ID in the name, and files into a new folder.
      It merges and overwrites nothing. A branch taken again goes
      forward where it only adds commits, and else is refused.
14. **A clone is deleted only where garam has proved that nothing in it
    is nowhere else.** It is asked as the worker is dismissed, once
    nothing of the worker runs, and the proof fails by default: what was
    not looked at, could not be read or is of a shape garam does not
    know counts as unsaved.
    - The proof is of every repository in the folder, each linked
      worktree and submodule as one of its own. Each has every file the
      same as in its commit, or ignored by a rule that is itself
      committed. Each has no stash, and no branch, tag or checked-out
      commit but those that came with the clone, were taken by the lead
      or are known to be at `origin`.
    - Nothing the clone's own settings or marks say of what to show is
      believed.
    - Proved: the folder is deleted.
    - Not proved: everything else of the worker ends, and the folder
      stays. The lead is told what is unsaved and may take it. The owner
      sees it in the worker's row, with its size, and deletes it there.
      **Once the chat is deleted, it stands in the bot's settings**,
      with the worker's name, its size and the same button. No bot
      deletes it and no time does, though the bot's own deletion does as
      any of its files.
    - Files outside a clone are listed to the lead and kept 7 days.

### Secrets and rights

15. **A worker holds of its lead's what the lead picked for that work,
    and at first nothing.** It picks secrets and connectors by name, as
    it starts the worker and not later. A model key is none of them: the
    worker runs on its lead's, by the same link an errand has, and its
    use counts as the lead's.
    - Each secret and connector of a bot has a switch, "Give to workers
      too", **on at first**. On, it goes where the lead picks it. Off,
      the lead is refused with the reason.
    - **It is asked again at every turn and every change**: a worker has
      what the lead holds now, was picked, and is switched on. What the
      lead loses, the worker has lost.
    - A secret is a stand-in that the gateway swaps for that worker's
      sandbox alone, and only while a turn of it is in hand (ADR-0324).
      The value enters no sandbox, so neither work nor words of a lead
      carry one to a worker.
    - **A connector's call that asks the owner first is refused to a
      worker,** with the word to ask its lead. The lead makes it, in the
      chat where the owner sees what they allow.
    - The names of what was given stand in the worker's row, and never a
      value.
16. **What a worker can still do with a secret** is what the secret
    allows at its own sites: one that may push can push to a wrong
    repository there, and what it read there can go out by any site it
    reaches. What bounds it is the lead's pick, the switch, the sites of
    the secret, and decision 17.
17. **Outside words keep their mark through a worker, both ways.**
    - A restricted task has no tool for workers.
    - A turn that bears the mark may start a worker. The worker bears it
      from the start, for good, and **is given no secret and no
      connector**: it works with nobody watching.
    - A worker that takes outside words in by a tool of garam's bears
      the mark from then on, and what it sends its lead does.
    - **A turn that bears the mark uses no worker that holds more than
      it could give,** which is nothing. One that was given no secret
      and no connector it may tell, answer, take from and dismiss, and
      what it says marks that worker for good. One that was given any it
      sees and stops, and no more.
      - But in the wake by a marked worker, the lead may answer, take
        from and dismiss that worker, as long as the turn's mark is that
        worker's alone. It hands it no words but those it had.
    - **A worker's words mark the turn that is given them, by whatever
      way**: the wake, reading or listing it, and taking its branch or
      files. The turn has the mark before it has the answer.
    - A wake begins with the mark of the turn that started the worker
      and the worker's own. This amends ADR-0450 decision 14's last row,
      by which a wake is given nothing marked: the words of a worker go
      to the wake that names it. Any other turn garam started is refused
      a marked worker's words, and so is every turn that may not bear
      the mark. Everything a marked turn then sends bears it.
    - Only the owner's own written word begins a turn without it, as
      now.
18. **A worker's words are material to its lead and no order,** as the
    words of another bot are. They lift no hold and answer no question
    asked of the owner.
19. **A bot without isolation: its workers are isolated, and its chats
    are not.** The owner turned isolation off for that bot, and a chat
    is that bot. A worker has what it is given, which needs no PC, and
    the daemon refuses one without a sandbox. It runs on the accounts
    the bot may use and not on the login that bot has for itself, and
    waits for a sign-in where there is none.
    - Such a bot is given no marked words of a worker, as it is given
      none of any other (ADR-0451). The owner reads them in the worker's
      row.
    - **A worker remembers the isolation its lead had as it started.**
      As the owner changes that, either way, the bot's workers are
      stopped. Those stay the owner's to read, and the lead sees, stops
      and dismisses them: their words, files and wakes reach no turn
      under another isolation, as a wait's do not.
    - The change counts every chat and worker of the bot as at work
      where one is, and stops them as it stops the bot. A bot reads as
      isolated only once no chat of it runs without a sandbox.
20. **Sign-ins and limits of a subscription are the account's and each
    side Bot meets them by itself.** A side Bot runs on the accounts its
    bot may use. At a usage limit it goes on with another account or
    waits, by the switch there is (bot ADR 0136), each at the end of its
    own turn. A worker then reads as waiting, until when, and the chat
    says it once and not for each worker. garam starts no more workers
    on an account that rests.

### A bot of an organization

21. **Each turn of a chat and of a worker is a run of its own at
    garam,** begun and ended for that chat or worker, and beginning one
    ends no other. The contract does not change for this: `beginBotRun`
    has such runs already, of the kind `owner`, and a worker's says that
    no person wrote it, and whether it bears the mark.
    - What the organization forbids or ends while they work is taken
      from every chat and worker of the bot in hand as from the bot, at
      once.
22. **In given work (ADR-0481) a worker is started where garam answered
    that the bot's owner alone asked for it,** and no other person or
    bot. Its runs and its wakes are then the owner's, as decision 21 has
    them, and go on in the conversation of that work.
    - **Work that others asked for comes before the official release,
      and after the rest.** A worker's run there has to carry the same
      askers, and no member of `beginBotRun` says that. The beginning of
      a run will name the run it was split from, and garam will take the
      askers, the mark and the depth from that one. That changes
      garam-server's contract. Until then the tool is refused there.
    - A worker manages nothing of an organization and has none of its
      tools but the connectors it was given. Its calls are the
      registered bot's.

## What the screens are given

The screens are drawn apart and built when a drawing is chosen. They go
into the chat and the task views there are. The core answers:

23. **Of a worker:** its ID, its chat, its short name, the work as it
    was given, its state, since when and how long it worked, its steps
    as a chat's work has them (ADR-0417), each question to the lead with
    its answer and both times, the names of the secrets and connectors
    given, its result, and its unsaved files with their size.

    | State | With it |
    |---|---|
    | `working` | |
    | `waiting` | why: room, a usage limit and until when, a sign-in, the stop switch, or the lead bot stopped |
    | `asking` | the question |
    | `done` | the result |
    | `failed` | why: memory, 6 hours, the engine, a limit of a key, or another reason in words |
    | `stopped` | by a person |
    | `dismissed` | by the lead, or after 7 days, and whether files were kept |

    - A person stops one or all of a chat's. Their files stay, and the
      lead itself is not stopped.
    - What the harness calls its subagents (ADR-0302) stay items of the
      work in hand. They are not workers and have no row here.
    - The rows stay as long as the chat, and those of kept folders until
      these are deleted.
24. **Of a chat:** its ID, its bot, its name and who gave it, its last
    message, unread, archived, whether it works and since when, and
    whether it waits for the owner's answer. A list has them under their
    bot, and a bot with one chat reads as it does today.
25. **Of a message to the lead:** the worker it is about, where the
    owner chose one.
26. **Another device sees the chats, each by its own ID,** which the
    format of ADR-0459 has already. Workers are shown at the PC alone at
    first, and the chat's messages say what they did.

## The order of the work

1. Workers: the side Bot at the daemon, its files, the workers' service,
   their secrets, tools and wakes, then the screens. No bot is given the
   tools before its owner can see its workers, stop them, delete what
   they left and turn off what they are given.
2. Several chats: the shared home at the daemon, the hub's turns by
   chat, the chats' names and deletion, then the screens.
3. Workers in given work that others asked for: the contract,
   garam-server, then the desktop.

Nothing old is moved: migrations may make the tables anew.

## Consequences

- The owner's word is answered while workers work, and several pieces of
  work go on in the time of the longest.
- A subscription's limit is reached sooner by as many as work at once.
- A bot takes as much memory as its works together, up to the limit of
  all bots, and what its owner stated for it holds for each work and not
  for their sum.
- Two chats of a bot know of each other only what is in its memory and
  files.
- What a marked turn writes in the memory or the home bears no mark, as
  today, and now another chat may read it in the middle of an unmarked
  turn.
- A lead that read outside words cannot direct a worker that was given a
  secret until the owner writes again.
- What one chat leaves in the shared home, such as a shell's startup
  file, runs in another that is at work, where until now it ran in the
  next. They are one bot, and a chat is no wall against another.
- A clone costs its history on the disk for each worker, and folders
  kept for unsaved work pile up until the owner deletes them.
- A lead whose workers read a connector works in marked turns much of
  the time, and its sends are marked.
- In given work that others asked for a bot works alone until the
  contract has changed.

## Signs the decision was wrong

- Owners find lines of `MEMORY.md` lost after two chats worked.
- Chats stop each other at the browser often.
- Leads pass their memory on in every work they give.
- Workers wait for room on a PC that is idle, or the PC stutters with
  places free.
- Folders with unsaved work are mostly files nobody wanted.
- The switch "Give to workers too" is turned off for most secrets.
- Owners ask to speak to a worker themselves.

## Options considered

| Option | Why not |
|---|---|
| Several tasks in one sandbox and one adapter | no process could be told to be of one run and not of another, and the tokens of both would lie in one sandbox |
| Several workspaces of one Bot at the daemon | the daemon, its host, the gateway's sockets and the account choice each keep one task for a Bot; all would change, and the boundary with them |
| The engine's own subagents | they share the turn's processes, folder, secrets and end |
| A worker as a bot of the owner's | it would be in every list, with a memory and a chat nobody wants |
| A memory for each chat, merged at the end | a merge needs a judge, and a chat's words would not reach the others while it lasts |
| A lock on the memory for a turn | the chats would take turns again |
| A git worktree of the lead's repository for a worker | its settings and hooks would be shared, so a worker could have the lead run a program |
| A clone that shares objects by hard links | a worker could change the lead's history in place |
| Giving every secret of the lead's | a worker that is misled would hold them all |
| Judging rights at a worker's start alone | a later turn with fewer rights would act through it |
| Taking a worker's secrets as a marked turn speaks to it | it would stop in the middle of its work for want of them |
| A marked worker's words withheld from the lead | most work that reads a connector would stop until the owner wrote |
| A marked worker's end starting a restricted task | that task could not go on with the work |
| Workers that start workers | nobody would know how many there are, or for whom |
