# ADR 0413: A chat is named, archived and deleted where it lives, and deleting it removes the engine's record

> Status: accepted; adds to
> [ADR-0264](./0264-the-you-space-screens-are-one-chat-for-each-bot-or-person-a-mailbox-with-what-needs-the-owner-and-a-tree-of-documents-with-search.md)
> and [ADR-0274](./0274-an-organization-has-a-chat-between-its-members-and-bots-that-the-console-shows-first-in-its-menu.md);
> superseded in part by
> [ADR-0417](./0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
> (decision 7)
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
   either. A message a person or a bot writes in an archived chat takes
   it out of the archive; a notice garam-server writes does not.
3. **Deletion is real**: the words, the attached files and the engine's
   records of the conversation. The bot, its memory and Cowork documents
   stay. The next message begins a conversation that resumes nothing of
   the old one.
4. **Deleting refuses new answers first**, then removes what was said.
   A screen does not send a deletion again by itself: the person does,
   and an answer of no such chat then means it is done.
5. **For an organization's chat garam-server removes all it holds in one
   transaction**, taking locks in the order a reply takes them: the
   chat's turns, then the organization's chat; then it deletes the words
   and moves the conversation's name to the names to forget. A turn
   taken at the same time cannot then be given a name that outlives the
   chat. It keeps only that name, until the bot's process acknowledges
   it (`listBotChatForgets`, `ackBotChatForget`).
6. **The bot's process forgets between tasks**, through the workspace's
   own forget (bot ADR-0110 decision 7), and asks while it is idle too,
   each time it polls. It acknowledges only once the workspace answered
   that the conversation is forgotten. A turn of a forgotten name that
   the process already holds is dropped and not run, so that it writes
   no record again; the change that builds this is tested for it. A bot
   that is off or out of reach forgets when it next runs. The workspace
   removes a session's files under `todos/` itself, which the engine's
   purge leaves; that comes with a bot's next image, and nothing else
   here needs one.
7. **A turn a cluster bot is answering is not stopped, for now.** Its
   answer is refused, the tools it runs go on until it ends, and its
   records go with the forget that follows. Stopping it can be added
   later.
8. **A forget that fails holds no other back**: the names are read in
   pages. A harness that removes no conversation acknowledges none; no
   image of such a harness is built for a cluster.
9. **A PC bot's chat is forgotten through the daemon**, one message's
   run at a time: interface 12 gains the operation, decided in the bot's
   own ADR with the change that builds it. The desktop removes its words
   and files only once the daemon says the records are gone, the
   session's files under `todos/` among them, and keeps the deletion
   pending where the workspace cannot be reached. Where the engine keeps
   a record the daemon cannot remove, the screen says that it stays
   rather than that the chat is deleted.
10. **A chat with a bot that is gone** is deleted by removing the words
    and files. Deleting a bot offers to delete the person's chat with
    it, chosen unless they say otherwise, and does so before the bot
    goes; a chat kept is archived and read only. Another person's chat
    with it is theirs, and stays, read only.
11. **A gone bot's chat is shown by the name the bot had**, marked as a
    deleted bot, and as a deleted bot alone where no name was kept.
12. **A person deletes their own chat alone.** Another's answers as one
    that is not there.

## Rationale

Keeping each in its place adds no copy of a chat to either side. Asking
for forgets by a route of its own leaves `pollBotChat`, which processes
already deployed read, answering only turns. Stopping a running turn
would need the process to watch for it while the task runs; refusing its
answer keeps the words from coming back.

## Consequences

- garam-server holds a deleted conversation's name, and nothing said in
  it, until the bot's process acknowledges. A bot it no longer has asks
  nothing, and the name is dropped.
- Not removed by a deletion:
  - records made before garam-server named conversations (its migration
    000201), or by an adapter before interface 2's 0.13.0, which no name
    leads to;
  - what database backups and the model's provider keep;
  - what the bot itself wrote in its work folders or its memory;
  - a session's hook environment, which holds what a hook set, and shell
    snapshots, which hold the shell's functions, aliases and `PATH` as
    they were before any command of the conversation; Claude Code
    2.1.329's purge removes neither, and neither holds its words;
  - a session's `todos/` files in the workspace of a bot on an image
    older than the one that removes them.
- A deleted bot's volume goes only where its StorageClass's reclaim
  policy is Delete.
- An organization chat's records stay in the workspace of a bot whose
  process predates these routes until it is replaced.
- A chat between two members, kept from before chats were between a
  person and a bot, can be archived and named but not deleted: its words
  are the other's too.

## Errata

- 2026-12-23: decision 9 says the desktop keeps the deletion pending
  where the workspace cannot be reached. Nothing is kept pending: the
  deletion answers a failure, the words and files stay, and the person
  deletes again, as decision 4 has it.
- 2026-12-23: decision 9 says the daemon forgets one message's run at a
  time. Interface 12's operation takes a chat's messages together.
- 2026-12-23: the line under the title names garam-server's part its
  ADR-0412. It is garam-server's ADR-0413.
- 2027-01-02: a deletion that was cut off before it answered is kept on
  the desktop and finished later. It takes what the chat held when it
  was asked for and what bots answer to that. A deletion that answers a failure is still not kept.
