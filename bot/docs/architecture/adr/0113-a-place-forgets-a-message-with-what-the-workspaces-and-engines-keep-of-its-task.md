# ADR 0113: A place forgets a message with what the workspaces and engines keep of its task

> Status: accepted
> Date: 2026-12-23

## Context

A person deletes a chat with a Bot of their PC, and the words are to be gone ([garam ADR-0413](../../../../docs/architecture/adr/0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md)). The daemon holds a message until a client takes it, and its task leaves more: a worktree, a branch and attached files in the Bot's workspace, and the engine's records of the run there, in the workspace's engine folder or in the person's own. A client cannot reach those, and interface 2's forget is of a cluster Bot's conversation.

## Decision

Interface 12 removes the records of one Bot's messages (MSG-13), all those of a chat in one request, so that the Bot's folders are walked once. The daemon ends the waiting messages, then has the workspace provider remove its task's folders, branch and the files Claude Code and Codex record a run in, by the working folder and session, following no link out, and only then takes the message. It needs no running workspace.

A stop of a task is no proof that the adapter's run of it has returned: a Bot's stop cancels the activity, and the adapter keeps a run until its harness returns. So where a task began and neither ran to its end nor has a later task run to its end after it, the daemon stops the Bot's workspaces and sees them stopped before it removes anything, and fails where it cannot, or where the Bot works on another task. A message whose task ended is refused at the last call before a task starts (interface 9's ENV-4), so that a host still holding it starts none. While the removal runs, no message of the Bot begins a task, so that none starts between the daemon seeing the Bot idle and the records going.

Codex keeps the words in databases of its own too (0.172.0: `state_5.sqlite` and `thread_history_1.sqlite`, tried against a stand-in of its provider), which the daemon does not open: a Bot's sandbox writes that folder. Where the Bot's engine keeps a record in a store of its own, the daemon removes the rest and answers the engine's name, so that a client does not say the words are gone.

## Consequences

- A forget that fails leaves the message held, and asking again removes what is left.
- The layout of each engine's records is the daemon's to follow, and a new release of an engine may write one it misses.
- A task that is in hand ends with it, without the Bot being stopped: a person's pending stop stays theirs, and a client that dies leaves no Bot stopped.
- Forgetting a message whose run may remain stops the Bot's workspaces, ending what else runs in them.
- What the Bot wrote in its memory or elsewhere in its workspace stays.
- Codex's databases and opencode's and antigravity's records stay.

## Signs the decision was wrong

- A forgotten message's words are found in an engine folder or a workspace.
- An engine's release moves its records and deletions keep answering that nothing is left.
