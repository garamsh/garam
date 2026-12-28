# ADR 0475: An organization turns Cowork off, and its tasks and its bots' memory stay served

> Status: accepted, not built (`api/openapi.yaml` states the contract;
> garam-server serves none of it and no screen offers it)
> Date: 2026-12-28

## Context

- Cowork is one product of an organization among others. An
  organization may want its tasks and its bots without the pages,
  folders, rooms and files around them.
- Tasks are Cowork pages with an assignee (ADR-0377), and a bot's memory
  and an organization's skills are kept as pages too (ADR-0295,
  ADR-0429). Closing every Cowork route would end all three.
- A screen that hides Cowork does not refuse a tool, a stream or a
  link.

## Decision

1. **A service is on or off for an organization.** `cowork` is the one
   service now, and another is added to the same list. A service never
   turned off is on. Turning one off moves and deletes nothing.
2. **A person who may update the organization turns it on and off.** A
   bot does not. Each change is recorded with who made it and when, and
   the organization's events answer it. Members and bots read what is
   on, so that screens and tools offer what is served.
3. **The server refuses.** A route of the organization's Cowork that is
   not served while it is off answers 403 `cowork.off`, after admission
   and permission and before the rest of its work. Someone with no
   membership or permission, or who may not see the page, gets the answer
   given while it is on, and nothing a conflict or a bad request would
   carry is told.
4. **Every route says what it does while Cowork is off.** One that says
   nothing is refused. This holds for every way to the same data: the
   live stream, downloads, export, public links, search, chat, a bot's
   tools, a share and the first page's lists.
5. **A task stays whole.** Reading and changing its body, comments,
   questions, moves, status, errands, live editing and versions stay,
   for done tasks too, with the permissions it has. The routes by node a
   bot's tools read and write with stay for a task, and its backlinks
   hold tasks alone. A change that reaches the pages under it, a revert
   with them or its sheet, is refused. That a page is a task is checked
   in the change's own transaction.
6. **A task's file is a page of kind `file` directly under it.** It
   stays; any other page under a task is refused. Whether the body links
   the file is not asked: a file just sent, one taken out of the body
   and one an older version names stay readable. A task's files and
   subtasks are listed under it, and the tasks in the trash are listed so
   that one can be restored. Nothing else is listed.
7. **A task is made at the top or under a task,** and nowhere else.
8. **Who a task is shared with is read and changed,** the task's own
   shares alone, so that who sees it can still be checked and taken
   back. The answer names no page above it. A task's file is not shared.
9. **The bots' memory stays, and so do the skills applied,** read and
   switched. A skill's text is not changed, applied, made or deleted.
10. **A task's answer says nothing of what is around it,** an older
    version's too: no page above it that is not a task, an empty
    position, no siblings, and of its parent the property definitions it
    draws with alone, to a caller who may read the parent. The body is
    kept as written; a line that links another page is drawn by a screen
    as one that cannot be opened. The node shape says no folder's name:
    its parent is empty and its path the task's name, and it is never a
    drawer, since a bot's tool lists a drawer by its path.
11. **A task does not stop being one.** A write that would leave it with
    no assignee is refused. Where the server itself would take the
    assignee off, because the seat or its bot is gone, the task goes to
    whoever gave it. It stays as it is where no one did, and where that
    person has left the organization or may not be given it.
12. **A task goes to the trash with what is under it,** pages that are
    neither tasks nor tasks' files included. The answer counts those, so
    that a screen says so. Restoring brings them back.
13. **A public link answers as one that is not there,** a task's too,
    and the same address works again once Cowork is on. A person's own
    copies belong to no organization and do not change.
14. **Off takes effect at once for writes.** A write reads the state in
    its own transaction, and none that ends after the change is answered
    takes effect, on any server instance. A write and the change wait for
    each other in an organization never turned off too. An open live
    stream and a file being read end within 10 seconds.
15. **A seat gives no new share of a page that is not a task.** A bot
    that takes a seat is given the rest, and that entry is left out, as
    one that may not be given is. The seat's list names no such page.
    Taking back what was given stays.
16. **Unsaved words are kept by who holds them.** The refused write
    changes nothing on the server, and the browser and the app keep what
    they could not save (ADR-0440, ADR-0455).

## Consequences

- Every new Cowork route states what it does while off before it is
  served.
- An organization that turns Cowork off keeps the storage its pages
  take.
- A task's body may link pages that open for nobody until Cowork is on.
- People who reach a task through a folder above it keep reaching it,
  and the sharing answer names none of those folders.

## Signs the decision was wrong

- Organizations turn Cowork on again to read one page a task links.
- Tasks move under folders to be found, and off leaves them with no
  order a person can follow.
- A second service needs a state other than on and off.

## Options considered

- **Hide Cowork on screens alone:** a tool and a link still reach it.
- **Close every Cowork route:** it ends tasks, bot memory and skills.
- **Move tasks out of Cowork first:** it moves data and takes a
  migration the switch does not need.
- **A file stays only while the body links it:** it closes a file just
  sent and the files of older versions, and refuses nothing permissions
  do not.
