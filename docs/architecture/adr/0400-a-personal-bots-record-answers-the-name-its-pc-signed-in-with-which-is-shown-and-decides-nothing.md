# ADR 0400: A personal bot's record answers the name its PC signed in with, which is shown and decides nothing

> Status: accepted, not built; adds to ADR-0398 (decisions 8 and 15)
> Date: 2026-12-23

## Context

- ADR-0398 decision 8 shows each personal bot in "Assign to my bot" with
  its PC, so that two bots named alike on two PCs are told apart.
- Its decision 15 gives the record the ID of the PC, which names no
  person and no machine. Nothing garam answers says what to call the PC.
- A native client may send a `device_name` when it signs in, and garam
  shows it on the session. The record of a bot outlives that session.

## Decision

1. **`PersonalBot.pcName` is the `device_name` of the session that last
   declared the bot with its `pc`.** It is kept beside the bot's record,
   so it stays when the session ends.
2. **It is absent where that session gave no name, or the record has no
   `pc`.** A screen leaves the place empty and shows no ID in its stead.
3. **It is told to the bot's owner alone, and nothing is decided by
   it.** Which PC a bot is of is `pc`'s to say. The ID itself still has
   no name, as ADR-0398 decision 15 has it.

## Consequences

- The person reads the name they know from their list of devices.
- Two PCs that signed in with one name are shown alike, though their
  bots stay apart.
- A PC that is given another name shows it once it has signed in and
  declared its bots again.

Rejected: a name sent with each declaration, which would be a second
place for a PC to say what it is called; and reading the name from the
session when it is asked for, which loses it when the session ends.

## Signs the decision was wrong

- People have several PCs shown under one name and pick the wrong bot.
- A screen or a server is found to choose a bot or a PC by the name.
