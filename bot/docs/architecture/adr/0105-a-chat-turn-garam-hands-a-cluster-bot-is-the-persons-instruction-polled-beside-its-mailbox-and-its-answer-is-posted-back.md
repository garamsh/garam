# ADR 0105: A chat turn garam hands a cluster bot is the person's instruction, polled beside its mailbox, and its answer is posted back

> Status: accepted
> Date: 2026-12-21

Drafted for the first release's blocker that a bot an organization placed on a cluster answers no chat, under garam-server ADR-0360, which this record carries to the runtime. Decided by Theo on 2026-12-21, Cupa's confirmation pending.

## Context

- A person chats with a bot their organization placed on a cluster where garam's `iam:bot.chat` allows them (garam-server ADR-0303). The runtime of such a bot had one source, its mailbox (ADR 0101), and garam put nothing of the chat there, so the bot answered nothing.
- Chat and messages are two paths (garamsh/garam#2465, 2026-12-15; Cupa's condition of 2026-12-21): a chat is a person instructing a bot, a message is mail a bot reads. ADR 0102 makes every mailbox hand-out material quoted after a fixed task, and the instruction the owner's inbox alone; that stays.
- garam-server ADR-0360 keeps a person's message to a cluster bot as a chat turn in a queue of its own, served by `pollBotChat`, and takes the bot's answer by `replyBotChat` into the same conversation.

## Decision

1. **A Bot of a controller binding polls its chat beside its mailbox.** Its source asks both at once, on the binding's origin, trust and token, and gives the first message either answers; one answered after the other was taken is kept for the next ask, so neither is asked twice at once. The mailbox's failure is the source's, as before; the chat's is logged and retried after its own back-off, so a garam that serves no chat holds up no mailbox message. A chat poll whose ask ends, because the mailbox answered first or the Bot drains, is not cut short: garam may already have claimed a turn for it and spent one of its attempts, so the poll runs on and the next ask gives what it answered, making no second poll meanwhile.
2. **A chat turn is the person's instruction.** Its task's input is what the person wrote, as written, from the person's GRN: no fixed task before it and no quoting. A mailbox message stays as ADR 0102 decision 3 gives it.
3. **A turn's answer is posted back.** When its task ends, the text its message events said, joined, is posted to the turn with `replyBotChat`, before the turn is acknowledged; a task that said nothing is answered with how it ended. A post that fails is tried three times in all, then logged, and the turn is acknowledged all the same. A mailbox message posts nothing.
4. **A turn is acknowledged as a mailbox message is**, by the cursor of the next chat poll, and its task's identifier is derived from the turn's identifier as a message's is.

## Rejected alternatives

- **Read the chat through the mailbox with a kind of its own.** A field a sending bot could write would decide what is an instruction, which is the line ADR 0102 holds.
- **One source per Bot, the chat in place of the mailbox.** A cluster bot takes both mail and chat.

## Consequences

- A person who may chat with a cluster bot instructs it in Chat and reads its answer there; ADR 0102's consequence that such a person had to write into the bot's instructions no longer holds.
- A Bot's runtime holds one poll of its mailbox and one of its chat open at garam at once.
- Interface 2 does not change: the task still carries inputs with an optional `From`.

## Signs the decision was wrong

- A harness treats a turn from a person the organization allowed to chat as less than an instruction, so the chat gets no work done.
- Waiting on the chat delays mailbox messages measurably, or the other way round.
