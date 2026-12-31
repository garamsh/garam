# ADR 0113: A place forgets a message with what the workspaces and engines keep of its task

> Status: accepted
> Date: 2026-12-23

## Context

A person deletes a chat with a Bot of their PC, and the words are to be gone ([garam ADR-0413](../../../../docs/architecture/adr/0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md)). The daemon holds a message until a client takes it, and its task leaves more: a worktree, a branch and attached files in the Bot's workspace, and the engine's records of the run there, in the workspace's engine folder or in the person's own. A client cannot reach those, and interface 2's forget is of a cluster Bot's conversation.

## Decision

Interface 12 removes the records of one Bot's messages (MSG-13), all those of a chat in one request, so that the Bot's folders are walked once. The daemon ends the waiting messages, then has the workspace provider remove its task's folders, branch and the files Claude Code and Codex record a run in, by the working folder and session, following no link out, and only then takes the message. It needs no running workspace.

A stop of a task is no proof that the adapter's run of it has returned: a Bot's stop cancels the activity, and the adapter keeps a run until its harness returns. So where a task began and neither ran to its end nor has a later task run to its end after it, the daemon stops the Bot's workspaces and sees them stopped before it removes anything, and fails where it cannot, or where the Bot works on another task. A message whose task ended is refused at the last call before a task starts (interface 9's ENV-4), so that a host still holding it starts none. While the removal runs, no message of the Bot begins a task, so that none starts between the daemon seeing the Bot idle and the records going.

Codex keeps the words in databases of its own too (0.172.0: `state_5.sqlite` and `thread_history_1.sqlite`, tried against a stand-in of its provider), which the daemon does not open: a Bot's sandbox writes that folder. Where the Bot's engine keeps a record in a store of its own that the daemon cannot remove, the daemon removes the rest and answers the engine's name, so that a client does not say the words are gone.

opencode keeps every session in one database and in files beside it, which only opencode can tell apart, so the place runs opencode itself: in a sandbox of its own on the workspace's folders, with no network, no login and none of the Bot's configuration. The daemon never opens the database. The adapter records every session each task ran in, one more for each time the task began from the start, beside the Bot's work, under a code made with the task's identifier, and the place removes the sessions so recorded and no session an engine or a Bot lists.

The removal of a session takes:

- the session, with the sessions it started, by `opencode session delete`;
- the database's free space and write-ahead log, where the words of a removed row stay: `VACUUM` and a truncating checkpoint, through `opencode db` before 2.0 and through `sqlite3` since, which has no such command;
- every output file that no row left in the database names: those of the removed sessions, and those a subagent or a command cut off at a turn's end left unnamed. The rows of every table are read by SQL, since the database's bytes can cut a name in two. Where they cannot be read, no output file goes;
- the snapshots of the folders the tasks ran in, which are opencode's own record for undoing and not the Bot's files. A conversation's folder is one for all its turns, and every conversation removed takes its snapshots whole;
- every file of opencode's logs, which are one for all sessions and hold commands.

A removal is answered as done only where it is known to be. A recorded session must have been found in a database before it was removed, and no row may name it afterwards, a fork's reference included. A database that is missing or has another name, a session that is in none, a row an earlier version wrote that the delete does not reach, and a session titled as a fork, which opencode 1 links to nothing, each leave the answer naming opencode.

It runs while the Bot has no task in hand, by the records and the workspaces and not only by what a host has reported, so that a restart of the daemon cuts none off; no message of the Bot begins one meanwhile; and it begins once the workspace is seen stopped, since opencode goes on with a subagent and its commands after the turn that started them. What can be known without stopping it, as a missing `sqlite3` or a disk without room to rewrite the database, is asked first, and stops nothing. Only the workspace's own two folders of opencode's data are opened: its engine runs on a key alone (ADR 0138), so no workspace shares the person's.

What is to be removed is written down beside the workspace, out of every sandbox's reach, before the tasks' records go, with the tasks it was recorded for, so that asking again answers the same. A removal that fails or is cut short is done again when the daemon starts and then ever less often, up to once a day, and the answer says that it goes on. What no attempt can complete, a fork, an unreached row or a session that is nowhere, is tried no more.

## Consequences

- A forget that fails leaves the message held, and asking again removes what is left.
- The layout of each engine's records is the daemon's to follow, and a new release of an engine may write one it misses.
- A task that is in hand ends with it, without the Bot being stopped: a person's pending stop stays theirs, and a client that dies leaves no Bot stopped.
- Forgetting a message whose run may remain stops the Bot's workspaces, ending what else runs in them.
- What the Bot wrote in its memory or elsewhere in its workspace stays.
- Codex's databases and antigravity's records stay.
- Removing opencode's records stops the Bot's workspaces, ending what else runs in them, at each attempt. In a run with no sandbox a detached command may outlive the stop (ADR 0149).
- An output file that a remaining session's cut-off run left, which nothing names, goes with the next removal. That session could not read it.
- Once a fork or a row out of reach is found, every later forgetting of that Bot's workspace names opencode.
- A Bot whose database opencode 2 took over from opencode 1 can keep rows of the earlier tables, and is answered so.
- opencode's records stay for a task that ran before its session was recorded, or that failed before it had one.
- The session record is in the Bot's home, so a Bot can remove it or write it anew for its own sessions. It reaches no other Bot's: the removal opens that Bot's workspace alone.
- A task whose words a chat's deletion removes takes all of opencode's logs of that Bot with it.
- A release of opencode may keep words somewhere new; a test runs each pinned release and reads every file of the workspace after a removal.

## Signs the decision was wrong

- A forgotten message's words are found in an engine folder or a workspace.
- An engine's release moves its records and deletions keep answering that nothing is left.
