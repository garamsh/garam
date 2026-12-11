# ADR 0065: The daemon reads a Bot's memory for its owner and changes or forgets one line of it, in the Bot's home through interface 3

> Status: accepted
> Date: 2026-12-12

## Context

ADR 0059 decision 6 gave the place owner two read routes for a Bot's memory, `MEMORY.md` and the files of `memory/`, and left them unbuilt. garam's desktop app (garam ADR-0219) shows the memory in a Bot's Memory tab and lets its owner correct a line or have the Bot forget it (garam#2489). garam ADR-0219 decision 6 and D7 say the app writes neither `MEMORY.md` nor `memory/`, and that a Bot's data volume cannot be written by the app (ADR 0059): the volume is the Bot's, and only the daemon, which holds the workspace's provider, reaches it.

Three ways to change a line were weighed: a tool the Bot calls to edit its own memory, which an app cannot call; the app writing the volume, which the Bot's ownership of it refuses; and the daemon writing the file through interface 3 on the owner's request.

## Decision

1. **Interface 12 release 0.7.0 adds the memory's read and change routes.** The two read routes of ADR 0059 decision 6 stand. `POST .../memory/edit` and `.../memory/forget` replace or drop one line of `MEMORY.md` or of a file of `memory/` (MEM-1 to MEM-8).
2. **The daemon changes a file, and the app asks it to.** The daemon reads the file with interface 3's `ReadFile`, replaces or drops the line and writes the file whole with `WriteFile`. The app writes nothing in the Bot's volume, so garam ADR-0219 D7 holds.
3. **A change names the line and what the client read there.** The request carries the line's number and its text, and the daemon refuses with 409 `memory_changed` where the file no longer holds that text at that number. A client that read an older file, or a Bot that wrote in between, changes nothing it did not see. The daemon orders its own changes, and does not lock the Bot out: a write of the Bot's own between the daemon's read and its write is lost, the window of one file's round trip.
4. **A change reaches the Bot's next task.** The adapter gives the harness `MEMORY.md` at each conversation's start (ADR 0059 decision 5), and each task starts a conversation, so the file the daemon wrote is the memory the next task starts from. A task already running keeps what it read.
5. **The owner alone is served,** as ADR 0059 decision 6 says: `--login-uid`'s uids, and any other admitted peer is 403 `memory_forbidden`. The writes are the owner's alone for the same reason the reads are.
6. **The routes answer what the home holds.** A Bot with no workspace the daemon serves, or none made yet, is 404 `no_home`; a stopped one is 409 `workspace_stopped`; a `MEMORY.md` the Bot has not written is empty. Nothing writes a Bot's memory until the adapter's home is built (ADR 0059 decisions 4 and 5; garam#2557), so every Bot's memory is empty until then, and the routes fake nothing meanwhile.
7. **This amends ADR 0059 decision 6 until garam#2562 bounds `ReadFile` itself.** Decision 6 requires a read that follows no link and stops at 1 MiB, and interface 3's `ReadFile` has neither, and no bounded `Open`. Until it does, the daemon sizes the file before it reads: it asks the workspace for `env LC_ALL=C stat -L -c '%F|%s'` through `Exec` (the locale fixed, so stat's words are the same in any image), refuses a file past 1 MiB with 413 `memory_too_large` without reading it, and only then calls `ReadFile`. A size bounds a read of a regular file alone: stat gives 0 for a link to `/dev/zero`, a `/proc` file or a FIFO, which `ReadFile` would read without end. Anything but a regular file is refused with 404 `not_found` and not read. A workspace whose image cannot size the file is refused (`not_kept`), not read unbounded. One race remains: the Bot can grow the file between the size and the read, so `ReadFile` may buffer more than 1 MiB once; the daemon refuses what it then holds. The link rule is not amended in this ADR: it waits on garam#2562, and the routes are served meanwhile, since a link inside the Bot's workspace reaches only what the Bot reaches.
8. **An edit never leaves a file past 1 MiB.** A replacement whose result is past 1 MiB is refused with 413 `memory_too_large` and writes nothing. A forget only shortens a file, so the owner can always forget a line of a file at the bound. A file already past 1 MiB is refused for every change, since the daemon will not read it.

## Consequences

The app reads and corrects a Bot's memory through the daemon, and no path writes the volume outside it. A line the owner changes is the line the Bot reads next. The daemon holds one more thing of the workspace's files, in the same places the access server already reaches through its providers.

A write of the Bot's that overlaps the daemon's change is lost. The memory has no history, so a correction cannot be undone by the daemon.

## Signs the decision was wrong

Owners edit memory while Bots run tasks often enough that a write is lost, and a lock the adapter honours, or a change the adapter applies itself at a task's start, replaces the daemon's write.
