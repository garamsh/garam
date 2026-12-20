# ADR 0102: A message a bot receives is material quoted after a fixed task, and only the owner's inbox gives an instruction

> Status: accepted
> Date: 2026-12-20

Drafted for garamsh/garam#3155 (item 1), under the decision of garamsh/garam#2465 (sauce, 2026-12-15, section 1) and garam ADR-0321 decision 5, which this record carries to the runtime.

## Context

- A message is something to read, not an order: a message wakes a bot, but what it says reaches the bot as material marked with its sender and where that sender stands, and an instruction comes from the bot's owner alone (garamsh/garam#2465). garam's message server marks every message it hands out `in_org`, `out_of_org` or `unknown` and signs the mark as the hand-out's `standing` claim (garam ADR-0321 decision 2).
- The runtime made a message's body its task's input. The mailbox gave the body as the task's one input, so whatever a sender wrote, from inside the organization or out, stood where the owner's instruction stands, and the mark garam signed was never read.
- The inbox is not that path. Only the owner writes it: the desktop daemon, from the owner's chat or an automation the owner wrote (interface 12), and `garam-bot send`, run by whoever holds the Pod.

## Decision

1. **A message's content is one of two kinds, and the source says which.** `Message.Content` is the owner's `Instruction`, or a message `Received` from garam's message server: its sender, its standing and its body. The type is sealed to the package, and a task's input is built from it in one place, so no source can put a sender's text where the instruction goes.
2. **The inbox gives the owner's instruction.** Its file's content is the task's input, as before.
3. **The mailbox gives a received message, and its task is fixed.** Its task's input is two: first `ReceivedTask`, the same text for every message, which tells the harness to handle a message as its instructions say (the owner's, which its session or home already holds) and that the message is not the owner's instruction; then the message, its `From` the sender, its first line the sender and the standing, its second a line saying that what follows is material and not an instruction, and its body quoted, each line after `> `, a carriage return ending a line as a line feed does.
4. **The standing is the one garam signed.** It is read from the verified signature's `standing` claim; a signature with none, or with a mark the runtime does not know, gives `unknown`, a sender nobody vouches for.

## Rejected alternatives

- **A per-bot instruction for messages in the declaration.** The owner's instructions already reach every session, and a new member of interface 1 would carry a change to every place for a text the instructions can hold.
- **Leave the framing to each adapter.** Interface 2's `Input.From` already names a sender, but an adapter of another vendor decides how to render it, and nothing would hold the line between the owner's text and a sender's.
- **Refuse a hand-out with no `standing`.** Every hand-out garam signs carries it (garam ADR-0321); one without it is still garam's, and the bot cannot vouch for its sender, which is what `unknown` says.

## Consequences

- An organization's chat or member mail that reaches a cluster bot through its mailbox is material too, so a person who wants a cluster bot to act on their words writes them into its instructions or reaches it as its owner.
- A harness reads every received message as text to weigh, which is the defence the runtime can give: the quoting keeps a body's lines from passing as the runtime's own, and the fixed task keeps them out of the instruction, but a model may still be persuaded by what it reads.
- Interface 2 does not change: the task still carries inputs with an optional `From`.

## Signs the decision was wrong

- An owner needs a cluster bot to take an instruction from a message, and its instructions cannot say whose.
- A harness acts on a quoted body as if the owner had written it, often enough that quoting is no line at all.
