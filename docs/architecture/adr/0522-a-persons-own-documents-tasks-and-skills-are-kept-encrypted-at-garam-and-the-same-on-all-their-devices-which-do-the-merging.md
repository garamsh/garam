# ADR 0522: A person's own documents, tasks and skills are kept encrypted at garam and the same on all their devices, which do the merging

> Status: accepted, not built; supersedes in part
> [ADR-0299](./0299-a-cowork-page-is-shared-with-people-and-bots-an-organizations-page-is-published-at-a-public-link-a-shared-personal-page-keeps-a-copy-on-the-platform-and-any-page-exports.md)
> (the copy of a shared personal page),
> [ADR-0371](./0371-a-personal-space-keeps-its-cowork-on-this-pc-as-pages-sealed-under-a-key-in-the-keychain-in-files-named-by-id.md)
> and
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (that a personal page and task are on one PC alone) and
> [ADR-0431](./0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)
> (that a person's own skills are); amends
> [ADR-0504](./0504-what-the-owner-does-on-a-personal-task-wakes-their-bot-outside-the-hours-limits-and-is-told-again-at-the-start-where-the-app-died.md)
> (which acts wake a bot). garam-server's ADR-0505 is its other half
> Date: 2027-01-02

## Contents

- Context
- Decision: what is kept (1 to 4), how two devices agree (5 to 8), marks
  and bots (9 to 11), limits (12), accounts (13), turning it on and off
  (14, 15), sharing (16), deleting and backups (17), the opening (18),
  what a screen calls it (19), the tests it owes (20)
- Consequences
- Signs the decision was wrong
- Rejected alternatives

## Context

A person's own documents, tasks and skills are files and rows of one PC.
On a second PC and on a phone they are not there, or only while that PC
is on, and a lost disk loses them. sauce decided that they are the same
on all of a person's devices, kept at garam's server so that no one but
the person reads them, and that garam may hold the key at first.

Two things make this more than a copy. A device works without a
connection, so that two can change one thing before either knows of the
other. And a bot lives on one PC, so that a task which is on two PCs
must not start it twice.

## Decision

### What is kept

1. **An item is a page, a task, a comment or a skill.**
   - A page is a document, a canvas, a folder or a file, with its place,
     its values and whether it is in the trash. A task has its moves,
     questions, answers, links and readers. A comment is an item of its
     own under a page or a task, so that two written at once never meet.
     A skill has its text, its source and the bots it is given to; an
     organization's that the person turned on is kept as a reference,
     with none of its words.
   - **These stay on their PC**: a bot's memory and its work folder, the
     values of secrets, sign-ins, a chat and its room, pins, unsaved
     writing, the runs of bots on a page, and the versions of a page,
     which each PC keeps of what it saw.
   - `lib/space` has the form of each. A device keeps and writes again a
     field it does not know, and writes nothing over content of a later
     form.
2. **Each person has one key**, drawn by garam and wrapped by the
   server's root key. An item is sealed under it as an organization's
   page is, in a form that carries its version, so that a later one can
   be sealed on the device and opened by no server. Who it belongs to,
   its kind, its version, its size, what it is under, its file and the
   mark of decision 9 are beside the seal, and nothing of its words,
   its title and its parent is.
3. **A person's app session alone reaches it**, on a computer or a
   phone, bound to its key: no browser, CLI, API key, bot's token or
   delegated token, and no session of garam's staff.
4. **Only the person and whom they shared a page with see it.** An
   organization's administrators have no way to read it and are not told
   that it is there. It is in no download of an organization's data, in
   no organization's access log and in nothing garam's staff can be let
   read.

### How two devices agree

5. **garam orders and the devices merge.** garam gives each write a
   version of its item and a place in the order of the space's changes.
   A write names the version it was made over and is refused as stale
   over any other. A device then merges, by `lib/space`, and writes
   again. Nothing is decided by a device's clock: times are shown and
   never compared.
   - **The same request twice** is one write. The device draws an ID for
     each write, keeps it with what it sent and sends the same again
     until it has an answer, before it sends anything newer of that
     item. garam answers what the first did for 30 days, and after that
     the version tells.
   - **Where garam is brought back from a backup** it draws a new
     `epoch`. A device then reads all of it again, sends what garam
     lost, and asks where it cannot tell which came after which.
   - **A device keeps the content last agreed**, sealed, which is what a
     merge is made over.
6. **What only one device changed is taken. What both changed in two
   ways is asked, at that place alone.**
   - A body is merged block by block, a canvas by its elements, lists by
     what each side added and took away, values by property.
   - While the owner has not answered, the device keeps its own words,
     shows garam's beside them and writes nothing of that item. An
     answer holds for the two versions that were shown.
   - Two places of one page are not asked: the one garam has stands. So
     is no one asked about a time or about who wrote last.
   - A bot is never asked. It writes the PC's store, which refuses a
     write over an old version as it does today, and a clash its words
     come to have with garam's is the owner's to answer.
   - Pages moved under each other, and a page whose parent is gone, are
     shown by one rule on every device and need no write.
7. **A task that two devices moved has garam's moves, and this device's
   are made again over them** by `lib/task`'s rules. One that can no
   longer be made is not: the owner is told, and its words, a note's or
   an answer's, become a comment.
8. **Words outlive a deletion.** What was changed on one device while
   the other put it in the trash comes out of it, and the owner is told.
   Deleting for good is a write over a version too, so that it leaves
   what was changed since. Where a device holds unsent words of what
   another deleted, it writes the item again. garam keeps that an item
   is gone, without its content, while the space is open, so that a
   device that was away for a year learns of it.

### Marks and bots

9. **The mark of outside words is never lowered.** garam keeps it beside
   the seal, a write can only raise it, and garam raises it where
   someone the page is shared with writes. The content says which parts
   bear it, and a merge keeps every one. A PC marks an item before it
   writes the item's words, and gives what came from another device the
   mark that ADR-0450 gives what the owner sent from one.
10. **The owner's bots on a PC read that PC's store, as now**, and what
    one writes is kept in step as a person's writing is. A cluster's
    bot, another person's bot and a request from outside read none of
    it.
    - A skill given to all of the owner's bots reaches those of every
      PC. One given to chosen bots reaches those, each named with its
      PC.
11. **Two PCs never start one piece of work.**
    - **A bot is named with its PC**, and only that PC starts it.
      Another PC shows its tasks, and lets the owner act on them.
    - **One computer acts as a PC.** It holds a lease at garam. Where a
      disk was copied, the second computer starts nothing for what it
      read from garam, says so, and can become a PC of its own.
    - **An act wakes a bot once**, by the act's own ID (ADR-0504). What
      was there when the space reached a PC wakes nothing.
    - **garam's word alone starts no bot.** An act made on another
      device starts one where a device of the owner's own list said so
      in an envelope garam cannot write (ADR-0447). Without that, the PC
      shows the act and the owner's press starts the bot.

### Limits

12. **Each limit is set against an organization's**, which many people
    share, and none needs a paid store.

    | What | Limit | Why |
    |---|---|---|
    | the content of one item | 2 MiB | a task with its 200 moves and its questions; a page's body stays within its 128 KiB |
    | items | 50,000 | comments are items |
    | all contents | 200 MiB | a fifth of an organization's 1 GiB, and twice what shared copies had |
    | one file | 100 MiB | an organization's is 500 MiB |
    | all files | 2 GiB | a fifth of an organization's 10 GiB |

    A deployment sets those of files. What is past a limit stays on its
    PC, which says so at the page and in settings, and goes when there
    is room. Deleting is always taken.
    - **A file is whole or not there.** An item that names a file is
      refused until garam has read the file through and its digest is
      the one the device gave. A device keeps the file it has until the
      new one is whole.

### Accounts

13. **Nothing of one account meets another's.** Each item on a PC bears
    the account it is of, and only those of the account that is signed
    in are sent, shown or given to a bot. Each request names the account
    the items are of, and garam refuses another's.
    - After a sign-out a PC keeps its documents and shows them. They are
      sent to nobody, and another account that signs in does not see
      them. A phone forgets all of it, and first says which words were
      not sent.
    - What was written while no one was signed in belongs to no account,
      and is asked about as decision 14 does.

### Turning it on and off

14. **Nothing a PC already has is sent by itself: it asks once.** The
    question says that documents, tasks and skills are stored encrypted
    on garam's server. Yes sends them and brings the rest. No leaves
    them on that PC alone, and settings can turn it on later. Each PC
    asks for what it holds. A phone does not ask, and does not open the
    space.
    - **A yes holds for one opening.** The PC keeps the `openedAt` it
      said yes to. Where the space is closed, or was opened at another
      time since, it sends nothing and asks again. A backup brought back
      keeps the time, so that the yes still holds.
15. **Turning it off deletes what garam has**, and only where nothing is
    lost by it.
    - The PC first makes sure that it has the last version of every
      document, task, comment, skill and file. garam compares a digest
      of them with its own in the transaction that deletes, and deletes
      nothing where they differ.
    - garam takes this from a computer alone. A phone has no switch.
    - The window says that they will no longer be seen on the phone and
      on other devices, and that sharing ends.
    - Another PC keeps what it has, as a PC that said no does.

### Sharing

16. **A shared page is the item itself, and the copies go.** Whom it is
    shared with read its title, its body and the comments under it, and
    nothing of where it stands or what else is there. They write over a
    version, and the owner's devices merge it as another device's
    writing.
    - A page shared from a PC that said no to decision 14 is sent alone,
      to be shared, and told to no other device. It is withdrawn from
      garam when its last share ends.
    - Each share and its link stay. The PC of the owner sends each page
      that has a copy, naming the copy's version it has merged, and
      garam then lets the item stand in the copy's place. The routes of
      the copies are removed once no supported app calls them.

### Deleting and backups

17. **Deleting the account deletes the space**, its key, its files and
    its shares. Backups hold what was deleted for at most 70 days.

### The opening

18. **One setting of the server says for which accounts it is open**, in
    the form the setting for remote devices has: everyone, no one or a
    list. Elsewhere the routes answer as ones that do not exist, and an
    app shows nothing of it. It opens to others no earlier than seven
    days after the privacy policy that tells of it is posted.

### What a screen calls it

19. **"Only me" is the name of the person's own space and of nothing
    else.** A page of an organization that only its writer reads now is
    shown with the organization's name, and as one that only they read
    now, since the organization's administrators can change that.

### The tests it owes

20. **Each promise is held by a test that fails without it.**

    | Promise | Held by |
    |---|---|
    | the merge, the steps, the tree, which PC starts a bot | `lib/space/vectors`, read by the Go and the Dart tests |
    | no operation outside the space names it, an organization's and the staff's among them | `api/api_test.go` |
    | not in an organization's download, log or staff access; erased with the account | garam-server's rules over every table, which fail for one that is not placed |
    | an administrator, another person, a browser, a bot and a delegated token are refused | garam-server, each against a space that holds items |
    | the mark never lowered | `lib/space` for the merge, garam-server for a write |
    | turning off deletes nothing where the PC has not everything | garam-server, one item and one file short |
    | another account's items neither sent nor shown | the desktop app and the phone, signing out and in |

## Consequences

- A person's documents, tasks and skills are on every device of theirs,
  and a lost PC loses none of them that were sent.
- garam can open them while it holds the key. The question and the
  privacy policy say so, and an app says nothing else.
- Each rule of `lib/space` is written twice, in Go and in Dart. The
  vectors bind both.
- A task given from a phone to a bot whose PC the phone is not linked
  with waits for a press at that PC.
- The versions of a page are not the same on two PCs.
- After a backup is brought back, an item deleted for good since may
  come back. That is preferred to losing one.

## Signs the decision was wrong

- People are asked about clashes they do not recognize as their own.
- A merge is found to differ between a PC and a phone on content the
  vectors do not have.
- Acts often wait for a press at the PC, though the owner made them.
- Many spaces reach a limit of decision 12.

## Rejected alternatives

- **garam merges, as it does an organization's page.** It would have to
  open every item, and could not be taken away from the server later.
- **The last write wins.** It loses words without saying so.
- **A type of data that merges by itself, kept for each character.** It
  asks nothing, and joins two sentences into one neither person wrote.
  It would also be a third form of a page beside two that exist.
- **The task's own record says which PC started it.** Two PCs without a
  connection would both write it. Naming the bot with its PC needs no
  agreement.
- **Sealing on the device from the start.** A person whose only device
  is lost would lose everything, and sharing would need keys for others.
  The form leaves room for it.
- **Leaving garam's copy when it is turned off.** A switch that says off
  would leave the documents there.
