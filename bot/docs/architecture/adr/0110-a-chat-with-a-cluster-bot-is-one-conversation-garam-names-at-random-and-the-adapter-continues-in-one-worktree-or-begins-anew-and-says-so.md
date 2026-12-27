# ADR 0110: A chat with a cluster bot is one conversation, garam names it at random, and the adapter continues it in one worktree or begins anew and says so

> Status: accepted
> Date: 2026-12-23

Decided for garamsh/garam#3400. It changes ADR 0059 decision 5 for a task that names a conversation, and adds to ADR 0105. A chat on a PC follows it by ADR 0141, but for what forgetting leaves.

## Context

- A chat turn is one task (ADR 0105), and under a home each task was a new conversation (ADR 0059 decision 5), so a cluster bot did not know what the person had said a moment before. In 0.1.1 a bot asked to remember a word answered that it had, and on the next turn that it was never told one.
- One bot is chatted with by several people, and also takes mail and tasks. What one person said must not be in the conversation another has.
- Claude Code 2.1.329, the image's release, run against a model server of the test's own: `--resume` continues a session after the process ends; it also finds a session begun in another worktree of the same repository, so the working directory separates nothing by itself; a session it has no transcript of ends `No conversation found with session ID`; one its compaction cannot bring within the model's context ends `Prompt is too long`; `claude project purge` removes what it keeps of a folder.

## Decision

1. **garam names the conversation.** `pollBotChat` answers a turn's `contextId`, a random identifier garam-server keeps for one person and one bot, and `continued`, whether the bot answered a turn of it before. The Bot's process passes the name on as it is, and reads neither the sender nor the text for it. A mailbox message, an inbox message and any other task name none, and stay a conversation each. Only one-to-one chats reach a bot now; a group's chat, once it does, is one conversation of the group's, named the same way.
2. **Interface 2, release 0.13.0,** adds a task's `conversation` (CONV-1), the event `conversationStarted` (CONV-2) and the operation `forget` (CONV-3). The name is sent only to an adapter of 0.13.0 or later, and a garam that names none leaves each turn a conversation of its own. So the server, the connector and the workspace image are released in any order.
   - A turn already given with no name, and handed out again with one after an upgrade, is taken as the same turn: the caller gives it again without the name where the adapter answers 409.
   - The other way is not covered. Where the server or the connector is taken back to a release that names none while a named turn runs, that one turn is refused and answered as failed; the next ones run.
3. **The home keeps a conversation in `/workspace/conversations`.** Each has a worktree on a branch of its own, and beside it a record of the harness's own session identifier. Both are named by a hash of garam's name, and the record carries an HMAC under that name, so the harness is not shown the name, and a record changed or copied from another conversation is no record.
4. **Turns run one at a time,** in the order garam hands them out, as all of a Bot's tasks do (TASK-1).
5. **A conversation that cannot be continued begins anew, and the person is told in one line.** That is where the home has no record, or the harness has no transcript, cannot fit it in the model's context, or names one of the three faults of its form it tells apart: a tool call without its result, a result without its call, and a repeated call.
   - A refused signature of an earlier thinking block is Claude Code's to mend, and needs no new conversation. Such a signature can be refused once the bot's route to its model changes, from Anthropic to OpenRouter for one. Release 2.1.329 takes the thinking blocks out, asks again, and leaves them out of later turns. It does so too where the API's words come inside another error, as in a `metadata.raw`. Only where the request is refused for a signature even then does the conversation begin anew.
   - Any other refusal keeps the conversation and fails the turn. The model's API answers 400 for an account's limit or credit too, so the status says nothing of the conversation.
   - A harness that ends with no word is given the same conversation once more. If it ends so again by itself, the conversation begins anew; if a signal ended it, as for want of memory, the conversation is kept and the turn fails.
   - The turn is run again, in the same conversation or a new one, only where the model had answered nothing. Where it had, a second run could repeat what it did, so the turn fails; the next one begins anew where the conversation was the fault, and continues it where the harness died with no word. A line of the harness's output that could not be read counts as an answer, as it may have been a tool call.
   - The new conversation takes the old one's place only once the model answers in it. An account out of credit, a limit or an outage loses nothing.
   - The line is posted only where garam says the bot answered an earlier turn, so a first message is not answered with it.
6. **Length is the harness's to manage,** by its own compaction. Where that fails, decision 5 holds.
7. **Deleting a chat forgets its conversation.** garam-server deletes its name with the chat, so the next message begins another whatever the workspace still holds. The Bot's process has the workspace remove the rest with `Driver.ForgetConversation`: the harness's records by the harness's own command, the worktree, the branch and the record. The Bot's process reads the deleted names from `listBotChatForgets`, calls this between tasks, while idle too, acknowledges each with `ackBotChatForget` only once it answered, and drops a turn of a forgotten name it already holds (garam ADR-0413). The adapter removes the todo lists of the conversation's sessions itself, which the harness's purge leaves.
8. **An ACP harness follows the same rules** with `session/load` and `session/delete`, where it offers them.
   - opencode answers both in `initialize`, and continues a conversation by `session/load` (1.19.6, ADR 0141).
   - Codex's sessions are put on the volume, as its configuration folder is the adapter session's. codex-acp 2.13.0 continues one by `session/load` (ADR 0141); that it honours `session/delete` was not verified. Without the first, a harness's turns each begin anew and say so; without the second, `forget` fails and says why.
   - A failure of such a harness while it answers a loaded conversation, its compaction's among them, is reported as the task's and replaces nothing, as no release's words for it were verified.
   - No image of an ACP harness is built for clusters, so no cluster chat reaches one today.

9. **A stopped run leaves nothing running.** Claude Code starts each shell command in a session of its own, so a signal to its process group does not reach them. A stopped run is asked to end by SIGTERM, on which Claude Code 2.1.329 ends them; after five seconds, or where it ended with no result, what is left is found by a variable each of the run's processes carries, and killed. It is found through `/proc`, so on Linux alone. A process that left both the session and the environment is not found and runs on, but the adapter stops reading the output it may hold, so the next turn is not kept waiting.

## Rejected alternatives

- **A name made from the person's GRN**, as the turn's `conversation` is. The bot is told who writes, so could compute it, and a deleted chat would take the same name again.
- **One conversation for the bot**, as the desktop's. It would give each person what the others said.
- **The conversation's latest messages put in each prompt.** The harness's tool calls and their results are lost, and garam would send the chat again with every turn.
- **Starting anew after any failed resume.** A minute's outage would lose the conversation.

## Consequences

- The conversations are apart in what the model is given, not in what the Bot can read. All of a Bot's tasks run as one user on one volume, so a Bot that is told to can read another conversation's transcript there, as it could each task's before, and its `MEMORY.md` is shared by design (ADR 0059 decision 6). People who must not learn from one another through a bot need a bot each.
- What the Bot can read there it can also write. A Bot that one person's words turn can change another's transcript, and that person's next turn continues what it says. The record's HMAC covers the harness's session identifier, not what the transcript holds.
- A chat no one deletes keeps its transcript and worktree, so the volume fills with them.
- A conversation lives as long as the volume and as the harness keeps its transcripts.
- A turn costs more model input as its conversation grows.

## Signs the decision was wrong

- People are told of a new conversation when nothing was lost, or often enough that they stop expecting to be remembered.
- A harness's release changes the words decision 5 reads, or a fault of form it does not name turns up, so an unusable conversation fails every turn.
- After a bot's route to its model changes, its chats fail every turn with a 400 that does not carry the API's words, such as "Provider returned error" alone. Claude Code does not mend that one, and decision 5 keeps the conversation.
