# ADR 0141: A chat on a PC is one conversation its client names, and one that cannot go on begins from what the client remembers

> Status: accepted
> Date: 2026-12-27

Adds to ADR 0110, whose rules a daemon's Bot now follows too, and to ADR 0113. It differs from ADR 0110 decision 7 in what forgetting leaves (decision 5). The desktop's part is garam ADR-0446.

## Context

- A message a client gives through interface 12 is one task, and each task was a conversation of its own. A person who said "that one" to a Bot on their PC was not understood, while a cluster Bot's chat has gone on since ADR 0110.
- ADR 0110 rejected putting the latest messages in each prompt, since the harness's calls and their results are lost and the chat is sent again with every turn. Where the harness cannot go on, though, the alternative is to know nothing. That is so for every chat older than this release, after the Bot's engine changed, after its record broke or was deleted, and with an engine that loads no conversation.
- A harness keeps a conversation as one record. None of the three removes some of its messages.
- ADR 0113 removes a task's records by their files, while the Bot is stopped too.
- Each engine a PC runs was run against a stand-in of its provider, with the adapter's process ended between turns. Claude Code 2.1.354 and 2.1.358 go on by `--resume`, Codex (codex-acp 2.13.0) and opencode 1.19.6 by `session/load`, which ADR 0110 decision 8 had left unverified. Each goes on after a turn was stopped while it was answered. A session of another engine's is refused by both ACP engines, so the conversation begins anew. Claude Code goes on with one it summed up.
- Each turn of Claude Code sends the whole of what the turn before sent and adds to its end. With a real login and its smallest model, two messages that each were a conversation of their own had the second read 20,359 tokens from the provider's cache and write 3,982; as two turns of one conversation, the second read 24,365 and wrote 131.

## Decision

1. **The client names the conversation**, with a random name of its own, in a message's `conversation` (interface 12, release 0.46.0, MSG-16). The daemon keeps the name with the message's record, and the host gives it to the adapter as a cluster's is (CONV-1). A message that names none stays a conversation of its own, so mail, tasks, automations and requests from outside change nothing. Only the client knows whose words a message holds, so keeping them apart is its duty, and the specification says so.
2. **The client sends what was said earlier with every turn, and the harness is given it only where the conversation begins anew** (`earlier`, interface 2, release 0.19.0, CONV-4). Only the adapter learns that a conversation cannot go on, and it learns it while the turn runs, so asking the client then would need a way back that no interface has. A turn that goes on costs none of its tokens.
3. **An adapter before 0.19.0 is given no `earlier`, and one before 0.13.0 no name.** A daemon's Bot in hand over an update runs on as before.
4. **A confined Bot's conversation stays the one its place names** (ADR 0115), and it is given no `earlier`.
5. **Forgetting any message of a conversation removes the harness's record of all of it**, by ADR 0113's removal of files and not by `Driver.ForgetConversation`. That one needs a running workspace and an adapter, and interface 9 has no way to ask for it; the daemon's works for a stopped Bot and is one path for tasks and conversations. What the conversation's tasks made in their folder and its branch stay: on a PC they are the person's files, and a person who deletes words does not ask for their work to go. The Bot's next turn under the same name works in the same folder.
   - The other messages of the conversation that wait lose their `earlier`, which may hold the words forgotten.
   - The name of the session is removed last, so a removal cut short is found again.
6. **A message says that its conversation began with it** (`conversationStarted`). Whether that lost anything is the client's to tell, since only it knows how much it sent as `earlier`.

## Rejected alternatives

- **The daemon keeps what was said, for `earlier`.** It would be a second copy of the chat, to be deleted as well.
- **One conversation for the Bot.** Mail and requests from outside would be in it.
- **Removing single messages from a harness's record.** The records are the harnesses' own forms, and what a later message quotes or a compaction summed up would stay.

## Consequences

- A turn costs more model input as its conversation grows, most of it read from the provider's cache. The Bot's memory stands in the instructions, before the conversation, so a turn after `MEMORY.md` changed, or after the cache's time ran out, writes the conversation to the cache again.
- An ACP engine takes no system prompt with `session/load`, so each turn carries the Bot's instructions once more, about 3 KB, until the engine sums the conversation up.
- A Claude Code Bot suggests what to say next after a plain answer too, from the second turn on (ADR 0118 had none for a daemon's Bot, whose tasks were a session each). The request that makes the suggestion is not in the conversation's record, and a tool the model asks for in it does not run (`TestEngine_ASuggestionLeavesNothingInTheConversationAndUsesNoTool`).
- opencode's records stay where ADR 0113 says the daemon cannot remove them, and the answer names it.
- A conversation nobody deletes keeps its folder and records on the PC.

## Signs the decision was wrong

- People with long chats meet their usage limits much sooner than before.
- A Bot takes a quoted message of `earlier` for an instruction.
- Chats begin anew often with nothing having changed.
