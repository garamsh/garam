# ADR 0389: A bot on a cluster sends, reads and writes by the hub tools a registered bot of a PC has, from one package of bot/api

> Status: accepted
> Date: 2026-12-22

Adds to
[ADR-0383](./0383-a-bot-declared-on-a-cluster-works-tasks-through-its-places-connector-which-holds-its-garam-token-and-gives-the-workspace-a-tool-token.md)
decisions 2 and 6, and to the exception of
[ADR-0381](./0381-the-two-paths-of-the-desktop-and-its-hub-may-import-one-package-of-bot-api-the-task-tools-which-uses-the-standard-library-alone.md)
decision 1.

## Contents
- Context
- Decision
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

ADR-0383 gave a bot declared on a cluster the nine task tools. A bot
registered from a PC has these beside them, and a cluster's bot had
none:

| Tools of a PC's hub | On a cluster before | Now |
|---|---|---|
| the nine task tools | yes | yes |
| `send_chat`, `send_mail`, `list_inbox`, `read_mail` | no | yes |
| `find_in_cowork`, `read_node`, `create_page`, `edit_node`, `schedule_meeting`, `write_meeting_notes`, `post_in_room` | no | yes |
| `recall`, `read_memory`, `remember`, `revise_memory`, `forget` | no | yes |
| `list_comments`, `comment_on_page`, `resolve_conversation`, `mark_notices_read` | no | yes |
| products, orders and app connections | no | no, not decided |
| `list_participants`, connectors, secrets, `ask_owner`, applying to an organization, the hub's documents | no | no: a PC's hub does not serve them to a registered bot, or they are the PC's own |

A tool that makes a bot is not decided here.

garam's routes for these exist. Two rules of the server's stood in the
way: a bot mailed only the members who had mailed it, and the exchange a
connector makes granted no `iam:document.comment`.

## Decision

1. **`bot/api/hubtool` holds the tools beside the tasks**: their names,
   schemas, descriptions, what a call does, the form of its answer and
   the words of each refusal. The desktop's hub and the cluster's
   connector each give it a way to garam as one bot and hand it the
   call. It imports the standard library and `bot/api/tasktool` alone,
   and `internal/account` and the hub's packages may import it, by its
   exact name, as ADR-0381 lets them import `tasktool`.
2. **The same examples hold both programs to one behaviour**: the same
   call makes the same requests, under tokens of the same scopes, and is
   answered the same words. Messages are outside them, since a PC's bots
   mail through their PC.
3. **A cluster's bot has them under the entry `hub`**, by the path of
   ADR-0383: the connector's own key, one exchange, the tool proxy's
   relay. No bot image changes, and no garam command is in one.
4. **Each tool asks for the scopes its routes need, and no more**:

   | Tools | Routes | Scopes |
   |---|---|---|
   | `send_mail` | the other bot's mail; `mail/{mail}/reply` with `replyTo` | `iam:message.send` |
   | `send_chat` | the bot's `chat/messages` | `iam:message.send` |
   | `list_inbox`, `read_mail` | the bot's `mail` and `taking`; its Cowork notices | `iam:message.send`; `iam:document.read` |
   | finding and reading pages, comments and memory; marking notices read | the Cowork's reads, the bot's notices | `iam:document.read` |
   | writing pages, meetings, rooms and memory | the Cowork's writes | `iam:document.write` |
   | commenting and resolving | the comment routes | `iam:document.comment`; `iam:document.read` too for a comment on words of the page and for resolving or reopening, whose answers tell what the page says; and `iam:message.send` where a comment mentions someone else |

   A token is asked for each tool call and kept for none after it, so a
   bot deleted or switched off is refused at its next call.
5. **Mail to a bot is the registered bots' mail**, and not the instance
   mailbox (`postMessage`): that one hands a cluster's bot a task to
   run, and no message wakes a bot
   ([ADR-0321](./0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)).
   garam-server ADR-0388 opens the mail route to a bot of the
   organization with `iam:message.send`, the action it held already, and
   grants the exchange `iam:document.comment`. Nothing else is widened.
6. **What a bot reads is the narrower of two rights**: what its
   organization and owner may read, and what the bot is granted. garam
   decides both at each route, and the connector decides neither. A bot
   reads its own mailbox, notices and memory alone, and writes to its
   own organization alone.
7. **Nothing waits for approval on a cluster.** A PC holds some messages
   for its owner; an organization has no such chat, so garam allows a
   call or refuses it, and a refusal is final. Everything that reaches
   someone counts to the one limit of thirty an hour: a task or a
   question to someone new, mail, an answer to mail, a chat, and a
   comment that brings someone into its conversation.
8. **What others wrote is material**, quoted line by line and marked
   with where its writer stands, as the task tools do. A refusal garam
   codes is told in the shared words, and any other by its status with
   garam's words quoted.
9. **The document tools keep their names and the one-edit rule**: an
   edit replaces a body over the version read, and garam merges it with
   what others wrote since
   ([ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)).
   A write nothing settled is told so and is never sent again by the
   connector.

## Rejected alternatives

- **A garam command in the bot's image.** The workspace would hold a
  token of garam's (ADR-0383), and a change of image makes the Pod
  again.
- **A second list of tools in the connector.** The words and the quoting
  would drift, and the quoting is a security boundary.
- **Sending by `postMessage`.** The bot it reaches begins to work on it.
- **A hold for an organization's administrator.** Nobody has decided who
  would answer it, and what a bot may send is IAM's already.

## Consequences

- A bot on a cluster lists the mail it has not read. Once read, mail
  leaves the list and can still be answered by its id.
- Until garam-server ADR-0388 is deployed, mail to another bot and
  comments from a cluster are refused; the rest works.
- A person is mailed only in answer to their mail; `send_chat` is how a
  bot of a cluster begins with one.
- The hour's count is in the connector's memory and starts again with
  it.
- `read_node` reads at most fifty of the nodes a page links, at every
  place, since each is a call of its own.

## Signs the decision was wrong

- An organization asks to approve what its bots send.
- A bot loses mail it read and did not finish with, which would ask for
  a list of read mail.
- The two programs need tools of different meaning under one name.
