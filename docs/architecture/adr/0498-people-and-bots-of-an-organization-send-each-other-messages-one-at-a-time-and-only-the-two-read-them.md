# ADR 0498: People and bots of an organization send each other messages one at a time, and only the two read them

> Status: accepted, not built; supersedes in part
> [ADR-0321](./0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)
> (decisions 1 and 6, that members of an organization reach each other
> by member mail)
> Date: 2027-01-01

## Context

- A member writes to a bot by mail, to a team at its address and,
  as an administrator, to every member. Nothing writes to one other
  person, and no bot writes to a person first.
- Chat is between a person and a bot (ADR-0321), and stays so.
- The desktop's "New message" window and the Inbox exist, and the Inbox
  already has a row of kind `mail` that nothing makes for a person
  (ADR-0475 decision 9).
- The product's terms already say what becomes of messages between
  members when an account is deleted, and the data export leaves chats
  out.

## Decision

### Sending

1. **A person or a bot sends one message to one person or bot of the
   same organization, by one operation** (`sendDirectMessage`). A team
   is still written to at its address, and nobody of another
   organization is written to.
2. **To a bot it is the bot's mail.** The server keeps it where a mail
   to that bot is kept, with the same refusals, marks and wake rules,
   so a bot reads and answers it with what it has.
   `sendRegisteredBotMail`, `sendSeatMail` and `replyRegisteredBotMail`
   stay, and what they send or answer between the two is part of the
   same conversation.
3. **A send is made once under its `requestId`**, as a chat post is.
4. **To a person it takes `iam:message.send`**, asked on the
   organization, which the role of a member holds and an organization
   can forbid.

### Reading

5. **Only the sender and the recipient read a message.** No owner,
   administrator, member of the staff or download of the
   organization's data does, and no organization event holds its words
   or its first line.
6. **A conversation is all the messages between the caller and one
   other**, read in pages. The caller names the other, never a pair.
7. **Who can be written to is the server's answer**: one list over all
   the caller's organizations, the latest exchanged first and then by
   name. An organization that cannot be read is said, and the others
   are answered.
8. **A conversation is one line of the Inbox.** Its rows have one link,
   each title is the first sentence of its message, read as the list is,
   and an answer marks the conversation's rows done.

### Leaving and deleting

9. **A message between two people stays with the one who stays.** One
   who left the organization, or is suspended, is answered as one who
   cannot be written to, with no reason. A deleted account has no name.
10. **A conversation with a bot goes as the bot's mail goes**: with the
    bot's registration or declaration, and with the account of the
    person who wrote to it (ADR-0420 decision 8).

### Bots

11. **A bot sends by `iam:message.send`**, asked as for any send of its
    work: of the bot, its owner and who asked (ADR-0481 decision 7).
    What it sends to a person counts in the thirty an hour of what
    reaches someone. Its hub tool `send_mail` takes a person's address
    for it.
12. **A message of work that began in outside words says so.** A
    restricted task writes to no person but the one whose message
    started it, and a run that an email started sends none (ADR-0482
    decision 21).
13. **To a bot that receives one it is material, never an
    instruction** (ADR-0321 decision 5). Another person's bot is woken
    by it only where its owner turned that on.

### Limits and keeping

14. **A person sends at most 120 messages to people in an hour.**
15. **Every send is recorded with who, to whom and when, and no
    words** (ADR-0106).
16. **The words are kept encrypted until the organization is deleted**,
    but for decision 10. Nobody edits or deletes a sent message.

## Consequences

- garam-server keeps a new store for messages to people; messages
  between a person and a bot stay in the bot's mail.
- What a bot sends and receives is in its runs and workspace, which
  whoever holds that bot reads as today. Only the words between two
  people are kept from everybody else.
- An organization cannot recover what two members wrote, for a dispute
  or a request, except from one of them.
- No typing mark, read receipt, presence in the conversation, group,
  attachment or message to another organization.

## Signs the decision was wrong

- People ask an administrator to read or restore a conversation.
- People use tasks or comments to talk because one message at a time
  is too slow.

## Rejected alternatives

- **Chat between people again.** It is live talk with read marks and
  waiting, and ADR-0321 took it out for that.
- **Organization mail to one member.** An administrator's right, and
  nobody answers it.
- **A route for each kind of recipient.** Every screen would pick one,
  and a conversation with a bot would be two lists.
- **Moving the bot mail into the new store.** Released programs read
  and answer it where it is.
- **Showing the reason somebody cannot be written to.** It would tell
  every member who is suspended.
