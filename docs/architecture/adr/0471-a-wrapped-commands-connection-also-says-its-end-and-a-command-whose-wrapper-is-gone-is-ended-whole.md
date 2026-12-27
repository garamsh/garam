# ADR 0471: A wrapped command's connection also says its end, and a command whose wrapper is gone is ended whole

> Status: accepted, built; supersedes in part
> [ADR-0469](./0469-a-bots-conversation-and-its-commands-are-limited-apart-each-command-in-a-group-of-its-own-that-is-ended-first.md)
> (decision 2: that the socket does one thing)
> Date: 2026-12-28

## Context

- ADR-0469 decision 2 has the runner's socket do one thing, move the
  process that connected.
- Decision 16 has the bot read which limit ended its command, which only
  the runner, outside the sandbox, can tell.
- A wrapper that stays to say it is a second process of the command. It
  cannot tell a signal sent to it alone from one sent to its process
  group, so passing signals on to a command in that group delivers some
  of them twice.
- A command in a process group of its own is not reached by the SIGKILL
  an engine sends the wrapper's group to cancel it.

## Decision

1. **The connection of a moved command is kept** until the command is
   over. The first byte its caller sends says that it is, and the runner
   answers with the limit that ended it, or closes where none did.
2. **A connection that closes without that byte** is a wrapper that was
   ended with its command running: the runner ends what is left in that
   command's group. The group that commands past the bound share is not
   ended so.
3. **The command has a process group of its own,** and every signal the
   wrapper receives is passed on to it, once.
4. **The caller still chooses nothing:** not the group, a limit or a
   score. What it can end is the group it was moved into.

## Consequences

- A cancelled command ends with what it started, also what left its
  process group. A command that ended keeps what it left running.
- On a kernel without `cgroup.kill`, and in the shared group, a
  cancelled command's own children can outlive it.

## Signs the decision was wrong

- A cancelled command leaves processes behind, or a command is ended
  while its wrapper still runs.

## Options considered

- **The command in the wrapper's process group,** passing nothing on: a
  signal sent to the wrapper alone would not reach it.
- **The command in the wrapper's place,** with a second process to
  report: what it writes after the command's end may not be read.
