# ADR 0413: A chat is named, archived and deleted where it lives, and deleting it removes the engine's record

> Status: accepted; adds to
> [ADR-0264](./0264-the-you-space-screens-are-one-chat-for-each-bot-or-person-a-mailbox-with-what-needs-the-owner-and-a-tree-of-documents-with-search.md)
> and [ADR-0274](./0274-a-member-reads-their-own-organization-chats-through-the-browser-api-with-a-read-state-and-group-messages.md)
> Date: 2026-12-23

This is the whole decision, garam-server's part (its ADR-0412) and the
bot's included; their own changes build their sides.

## Context

A person cannot rename, put away or remove a chat. A chat is in one of
two places: this PC's store, for the bots the PC runs, and garam-server,
for the bots an organization placed on a cluster. Its words are also in
the records of the engine that answered, in the bot's workspace.

## Decision

1. **Name, archiving and deletion are kept where the chat is**: the
   desktop's store for a PC bot's chat, garam-server for an
   organization's, through `setChatSettings` and `deleteChat`.
2. **A name and an archiving are the person's own.** A chat with an
   organization's bot is one for each person, and nobody else is shown
   either. A message of an archived chat takes it out of the archive.
3. **Deletion is real**: the words, the attached files and the engine's
   records of the conversation. The bot, its memory and Cowork documents
   stay. The next message begins a conversation that resumes nothing of
   the old one.
4. **Deleting refuses new answers first**, stops one in hand where it
   can, then removes the engine's records, then the words and files. A
   deletion that failed part way finishes when done again, and a screen
   shows a chat as gone only once all that it can reach is gone.
5. **For an organization's chat garam-server removes all it holds in one
   transaction** and keeps only the deleted conversation's name, until
   the bot's process says it forgot it (`listBotChatForgets`,
   `ackBotChatForget`). The process calls the workspace's own forget
   (bot ADR-0110 decision 7) between tasks, so no workspace image
   changes. A bot that is off or out of reach does so when it next runs.
6. **A turn a cluster bot is answering is not stopped**: nothing reaches
   into a running one. Its answer is refused, and its records go with
   the forget that follows.
7. **A PC bot's chat is forgotten through the daemon**, one message's
   run at a time: interface 12 gains the operation, decided in the bot's
   own ADR with the change that builds it. The desktop removes its words
   and files only once the daemon says the records are gone, and keeps
   the deletion pending where the workspace cannot be reached.
8. **A chat with a bot that is gone** is deleted by removing the words
   and files. Deleting a bot offers to delete the person's chat with it,
   chosen unless they say otherwise, and does so before the bot goes;
   a chat kept is archived and read only. Another person's chat with it
   is theirs, and stays, read only.
9. **A gone bot's chat is shown by the name the bot had**, marked as a
   deleted bot, and as a deleted bot alone where no name was kept.
10. **A person deletes their own chat alone.** Another's answers as one
    that is not there.

## Rationale

Keeping each in its place adds no copy of a chat to either side. Asking
for forgets by a route of its own leaves `pollBotChat`, which processes
already deployed read, answering only turns. Stopping a running cluster
turn needs a channel to a busy process that does not exist; refusing its
answer keeps what matters to the person.

## Consequences

- garam-server holds a deleted conversation's name, and nothing said in
  it, until the bot's process acknowledges. A bot it no longer has asks
  nothing, and the name is dropped.
- An organization chat's records stay in the workspace of a bot whose
  process predates these routes until it is replaced.
- A chat between two members, kept from before chats were between a
  person and a bot, can be archived and named but not deleted: its words
  are the other's too.
