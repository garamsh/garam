# ADR 0472: What keeps a workspace runs outside the conversation's group, and the engine joins it

> Status: accepted, built; supersedes in part
> [ADR-0469](./0469-a-bots-conversation-and-its-commands-are-limited-apart-each-command-in-a-group-of-its-own-that-is-ended-first.md)
> (decision 1: what starts in the conversation's group; decision 3: what
> stays there)
> Date: 2026-12-28

## Context

- ADR-0469 has the whole sandbox start in the conversation's group: the
  sandbox's own processes, the helper that answers the runner, the
  adapter and the engine.
- A workspace ends when its sandbox, its helper or its entrypoint ends.
  A turn that fails for memory is to leave the conversation going
  (decision 17).
- The kernel chooses among the processes of the group that is past its
  limit. While one it chose is still being freed, another allocation can
  have it choose again, and it then takes the next in size, whatever
  that process is for. A score orders the choice and removes no process
  from it.
- Measured on Linux 7.3, two CPUs, one process allocating past the
  conversation's limit: twice in fifty the helper was ended 1 ms after
  that process.

## Decision

1. **A unit has a group for the sandbox,** with no limit of its own: the
   runner, the sandbox's own processes, the helper and the entrypoint,
   which is the adapter.
2. **The conversation's group holds what they start to do a turn's
   work:** the engine, what it starts, and what the helper runs for the
   runner.
3. **Each joins it before it becomes its program,** asking on the
   runner's socket. The runner moves the process that asked, and only
   from the sandbox's group: a process of a command's group stays in it.

## Consequences

- What the conversation's limit ends is never what keeps the workspace,
  where the engine is what grew.
- The memory of the sandbox, the helper and the adapter is bounded by
  the bot's limit alone, and no longer counts against the
  conversation's.
- A process that could not join runs under the bot's limit alone.
- An adapter has its engine join. Claude Code's does; the other engines
  have no groups.
- The bot's limit and the limit of all bots still reach the sandbox's
  group.

## Signs the decision was wrong

- A workspace ends with a turn that reached the conversation's limit.
- An adapter's own memory grows with a conversation.

## Options considered

- **A higher score for the engine than for the helper:** it orders the
  first choice and not the ones after it; where the engine is gone, the
  next is the adapter or the helper all the same.
- **The helper alone in the sandbox's group:** the adapter is then the
  next chosen, and the workspace ends with it.
