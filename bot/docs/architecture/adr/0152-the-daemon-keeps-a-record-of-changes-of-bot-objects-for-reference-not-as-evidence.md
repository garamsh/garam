# ADR 0152: The daemon keeps a record of changes of Bot objects for reference, not as evidence

> Status: accepted
> Date: 2027-01-01

## Context

- A Bot whose isolation is off runs under the person's account and reaches the daemon's socket as that account does, so it can create, change and delete Bots.
- The person had no way to see afterwards what was changed, or that a Bot's run asked for it.
- The daemon reads a peer's account and process from the kernel. An account names no person, and every program of that account reads the same.

## Decision

1. **The daemon records each create, change and delete of a Bot object made through its API** that succeeds, in a file of its state folder of mode 0600, one line each (interface 12 CHG-1 to CHG-4, release 0.63.0). A change that a declaration file makes is not recorded.
2. **A line holds names and no values.** Of a change it holds the paths of the changed fields by the schema's names, and stops at a map and at a list, whose keys and values are what someone wrote.
3. **Who asked is told as far as it can be.** A line holds the peer's account and the object's owner. It names a Bot where the peer is a process of that Bot's run with no sandbox: one in the control group of the run's runner, or one that descends from the runner. The peer is held by the descriptor the kernel gives of its process. A kernel before 6.5 gives none, and its number may by then be another process's, so no Bot is named there. Where the daemon cannot tell, the line names no Bot, and nothing says that a person asked.
4. **The record is for reference and is not evidence.** It is a file of the daemon's account. A Bot that runs with no sandbox under that account can change or remove it, and can leave the run's control group and ancestry so that it is not named, or can move into another run's control group so that another Bot is named. So no screen presents it as proof and no permission is decided by it.
5. **No Bot's lines push out another's.** The latest 200 of each are kept, and the same change repeated by the same subject within 10 minutes is one line with a count. A delete leaves one line in the place of the Bot's earlier ones, which goes after 90 days, and at most 500 such lines are held.

## Consequences

- A record that cannot be written is logged and refuses no change. A record with a line that cannot be read is kept as `bot-changes.jsonl.broken` before it is rewritten.
- What the record cannot show is who changed the file itself. A record that a Bot cannot change needs an account or a machine the Bot does not reach.
- A daemon on a kernel before 6.5 names no Bot.
- A daemon that links no provider that tells a caller's run names no Bot.
