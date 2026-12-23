# ADR 0112: A place forgets a message with what the workspaces and engines keep of its task

> Status: accepted
> Date: 2026-12-23

## Context

A person deletes a chat with a Bot of their PC, and the words are to be gone ([garam ADR-0413](../../../../docs/architecture/adr/0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md)). The daemon holds a message until a client takes it, and its task leaves more: a worktree, a branch and attached files in the Bot's workspace, and the engine's records of the run there, in the workspace's engine folder or in the person's own. A client cannot reach those, and interface 2's forget is of a cluster Bot's conversation.

## Decision

Interface 12 removes a message's records (MSG-13), one message at a time. The daemon ends a waiting message, then has the workspace provider remove its task's folders, branch and the records Claude Code and Codex keep by the working folder and session, following no link out, and only then takes the message. It needs no running workspace. Where the Bot's engine keeps a record in a store of its own, the daemon removes the rest and answers the engine's name, so that a client does not say the words are gone.

## Consequences

- A forget that fails leaves the message held, and asking again removes what is left.
- The layout of each engine's records is the daemon's to follow, and a new release of an engine may write one it misses.
- A task that runs is not stopped by it: the client stops the Bot first.
- What the Bot wrote in its memory or elsewhere in its workspace stays.
- opencode's and antigravity's records stay.

## Signs the decision was wrong

- A forgotten message's words are found in an engine folder or a workspace.
- An engine's release moves its records and deletions keep answering that nothing is left.
