# ADR 0274: An organization has a chat between its members and bots that the console shows first in its menu

> Status: accepted
> Date: 2026-12-13

Drafted for #2816, under #2809 and the owner's mockup 8 (`OChat`). It
amends
[ADR-0260](./0260-the-console-shell-is-a-rail-of-organizations-and-a-list-column-that-drills-from-the-organizations-menu.md)
decision 3 in one place: what the organization's menu lists.

## Context

The desktop hub already has a chat: a message is `{sender, recipient,
group, body, repliedTo, sentAt}`, a conversation is a peer with the last
message, and a person and a bot are the same participant
(`garam-desktop/internal/message`). The organization's data is checked
by the organization server (#2481), so the platform needs the same chat
as an API of the organization, and the web console needs a screen for it.
ADR-0271 left Chat out of Admin because it had no API.

## Decision

1. **A message is kept by the platform in `org_messages`,** with the
   desktop's fields: sender, a recipient that is a participant or a
   group, a body of up to 32 KiB of text without control characters, the
   message it answers and the time. The kind is `chat`: mail has its own
   queue (`registered_bot_mail`) and is not an organization's chat. A
   row belongs to one organization and is deleted with it.
2. **A participant is a member, an agent or an active registered bot of
   the organization,** and a group is one of its groups. A recipient of
   any other organization, or none at all, is refused alike, so the
   answer names nothing of another organization.
3. **A direct message is visible to its two participants and to no one
   else,** administrators included. A group's message is visible to the
   group's members. A group the caller is not in answers as one that does
   not exist.
4. **Unread is a mark per reader and conversation** (`org_chat_reads`):
   the number of messages from others after the mark. Reading moves the
   mark forward only, so a late request cannot make read messages unread.
5. **Two permissions decide, `iam:chat.read` and `iam:chat.post`,**
   granted to owners, administrators and members in every organization
   and checked per organization by the organization server. A reader who
   is not a member holds neither.
6. **The API is four routes under `/orgs/{org}/chat`:** the caller's
   conversations (`listChats`), the latest 200 messages of one
   (`listChatMessages`), a post (`postChatMessage`) and a read mark
   (`readChat`). The browser's caller is always a member, so the sender is
   the caller and a request never names one.
7. **The console lists Chat first in the organization's menu,** ahead of
   Bots, People, Products and Admin, where it is read with
   `iam:chat.read`. Its page lists the caller's groups and direct chats
   with an unread count on each, opens one beside the list with its
   messages and a composer (Enter sends, Shift+Enter breaks the line),
   and marks the open conversation read. A person and a bot are drawn
   alike: only Admin says which is which.
8. **A read that was refused or never answered is said,** and is never
   shown as an empty chat. A name that no list gave is shown as the last
   segment of its GRN.
9. **Every word is from the catalogue** (ADR-0256), in English and
   Korean: `chat.*`, `nav.chat` and `shell.chat.*`.

## Consequences

- **The bot's side is not built.** A message to a bot is kept with the
  conversation, but the machine API through which a bot reads and
  answers is a separate piece of work (#2846), so a bot does not yet
  reply from the console.
- **Where the screen differs from the mockup, on purpose.** The list of
  conversations is inside the page, not in the list column, which carries
  the menu and an entry's items (ADR-0260); and the mockup's floating
  Chats dock is not drawn (#2847).
- **The feed does not watch the chat tables,** so `postChatMessage` and
  `readChat` are classified as writes no trigger watches.
- **An organization's chat is as long as the organization:** deleting it
  deletes its messages and read marks.

## Signs the decision was wrong

- **Administrators need to read a conversation they are not in.** That
  would be a permission of its own with an audit record, not a change to
  decision 3.
- **A conversation outgrows 200 messages in a sitting.** The read would
  need a cursor.

## Declined

- **Reading the desktop's chat from the platform.** The desktop hub is a
  person's own machine; an organization's chat is the organization's, so
  it is kept where the organization server can check it.
- **One conversation per organization.** A member would see everything
  said to a bot they do not own.
