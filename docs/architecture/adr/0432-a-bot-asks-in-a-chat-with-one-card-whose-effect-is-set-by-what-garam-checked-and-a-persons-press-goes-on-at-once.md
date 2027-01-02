# ADR 0432: A bot asks in a chat with one card, whose effect is set by what garam checked, and a person's press goes on at once

> Status: accepted, not built; supersedes in part ADR-0377 (decisions 5
> and 15); decision 8 superseded in part by
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (a card points at no task's question); decisions 3 and 9 amended by
> [ADR-0483](./0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)
> (a sixth kind, for one call of a connector, asked of who answers for
> the bot); decision 1 amended by
> [ADR-0520](./0520-a-bots-question-carries-its-situation-and-what-each-choice-brings-about-and-a-person-decides-from-the-card-alone.md)
> (a card's context, suggestion and several answers)
> Date: 2026-12-26

## Contents
- Context
- Decision
- The same everywhere
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **sauce decided the shape** (2026-12-26): a bot asks the person in the
  chat with one kind of card, whose contents alone differ. The press is
  the answer and the bot goes on at once. One question is not drawn as
  two.
- **A bot asks its owner in several ways today.** `ask_owner` puts a
  question into a task and wakes nobody
  ([ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)).
  `ask_for_connector` leaves a request for a grant. A send that needs
  the owner's word is held. Each waits in the Inbox, and the chat shows
  none. A bot on a cluster has only words.
- **Two standards say how a program asks a person:**
  - MCP's
    [elicitation](https://modelcontextprotocol.io/specification/2026-07-28/client/elicitation)
    (2026-07-28): a message and a flat schema of the answer, and one of
    `accept`, `decline` and `cancel`. The Agent Client Protocol took the
    same model
    ([elicitation](https://agentclientprotocol.com/protocol/v1/elicitation.md)).
  - ACP's
    [`session/request_permission`](https://agentclientprotocol.com/protocol/v1/tool-calls.md):
    options of the kinds `allow_once`, `allow_always`, `reject_once` and
    `reject_always`, about one tool call.
- **Both answer inside a running call, and a person may take a day.**
  Codex ends a tool call after 60 seconds by default, Claude Code has no
  dialog outside a terminal, and a bot does one task at a time, so one
  that waits does nothing else.

## Decision

1. **A question is a card, kept by the hub or by garam-server, in the
   standards' terms.** It has a message, a flat schema whose choices are
   `oneOf` with `const` and `title`, and an answer that is `accept`,
   `decline` or `cancel`. The kinds of ACP name the buttons of a send.
   Only the data is theirs: no call stays open for it.
2. **One tool, `ask_in_chat`, for every bot.** It says at once that the
   person was asked and that the bot should end its turn. It takes the
   place of `ask_owner` and `ask_for_connector`. An automation that
   allowed one of those allows it, for what that one did.
3. **Five kinds, in one list in the code:**

   | Kind | The bot gives | A press does |
   |---|---|---|
   | `choose` | up to 6 labels | tells the bot which |
   | `contact` | IDs of up to 6 of its contacts | tells the bot which one |
   | `skill` | IDs of up to 3 skills it found | adds that one to this bot |
   | `connector` | the ID of one | gives it to this bot |
   | `send` | nothing: garam makes it of what it holds | sends, allows from now on, or refuses |

   A new kind is an entry of that list: what is checked, what facts are
   shown, what a press does and how it is drawn. An app that does not
   know a kind shows the message and says that it needs a newer version,
   with no button.
4. **A press does what garam checked and never what the card's words
   say.**
   - The bot gives IDs and its own words. garam looks each ID up as that
     bot, refuses one it may not name, and fills in the name, the
     picture and where it is from itself. Those are drawn apart from the
     bot's words, which are marked as the bot's.
   - The card has a digest of what it does and of the facts shown. A
     press names the card and that digest. Where a fact has changed, the
     press is refused and the card drawn anew.
   - The answer holds a place in the card and no target. What it does is
     read from garam's own row, and asks the permission it would ask on
     its screen, for the person pressing, at that moment.
   - A `send` card shows the recipient and the whole of what is sent. A
     `skill` card shows where it is from, the line of
     [ADR-0431](./0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)
     decision 7 and a way to the text, and adds the version and SHA-256
     it showed.
   - No card asks for a password, a key or a token.
5. **An answer goes on in the same conversation, at once.**
   - Keeping the answer, doing what it does and adding the person's
     message are one step: all or none. The message says in words what
     was chosen, so an app that knows no card still reads right.
   - The new turn is held to what the turn that asked was held to: the
     same automation's allow list, and the same rule for what is held
     before it is sent. A press gives the bot no more than that, but for
     what the card itself says it does.
   - Choosing a contact lifts no hold: who chose has not seen what will
     be sent. Where the bot's sends are held, the one that follows is
     held too, and its `send` card shows the whole of it.
   - The first answer stands. A second device is shown it.
6. **A person's press is not the bot acting by itself.** It starts one
   turn of the person's, as a sent message does, so it works for a bot
   signed in with a subscription. ADR-0377 decision 12 already has it so
   for "Check tasks now". Nothing starts without a press, and no card
   answers itself after a time.
7. **One ask waits in a conversation.** A turn makes at most one card of
   its own, and a new one takes back the one before. Held sends are
   counted apart: the bot goes on when the last card of the turn is
   answered.
   - A person can always answer in their own words, on the card. A
     message written beside it leaves the card open, and the bot is told
     that one still waits.
   - Deleting the chat deletes its cards.
8. **One question is one record, drawn where it is looked for.**
   - The chat draws the card under the turn that asked. The Inbox lists
     the same record while it is open, and an answer in either is the
     answer. No task is made for a question any more.
   - Where the bot asks about a task it has in hand, the task's question
     (ADR-0377 decision 4) is the record. The chat draws it as a card,
     answered by the task's own operation, after which the bot goes on.
   - A held send and a request for a connector stay the rows they are,
     and the card points at them.
   - What is asked outside a chat stays as it is: a request for a secret
     or a site, an application for a seat, and what an errand asks.
9. **It is asked of the person of the conversation.** On a PC that is
   the bot's owner. On a cluster it is who wrote the turn the bot is
   working on, and garam-server finds that turn itself. Without such a
   turn the tool is refused. Whoever answers must still be allowed to
   chat with the bot.
10. **At garam-server a card is sealed as a chat's work is**, under the
    organization's space key. Its kind, state, times and who are in
    plaintext. No word of one is in a log or a trace.

## The same everywhere

| | Desktop, personal bot | Desktop, a seat's bot | Cluster bot, desktop and web |
|---|---|---|---|
| Kept by | the hub | the hub | garam-server |
| Drawn by | `lib/design` | `lib/design` | `lib/design` |
| `choose`, `contact` | yes | yes | yes |
| `skill`, `connector` | yes | no: neither is the owner's to add there | no: an administrator does it in the settings |
| `send` | yes, where something is held | yes, where something is held | no: garam allows or refuses, and holds nothing |
| Goes on after a press | yes | yes | yes |

The engine makes no difference: Claude Code, Codex and opencode all call
the same tool of `hub`, and a press is a message to each. An errand's
Bot and one that reads a request from outside are not served the tool.

## Consequences

- A bot that needs a word gets it where the person is, and does not wait
  in a call.
- An answer costs a turn.
- A question that waited in a task of its own is no longer in Cowork.
  The ones asked before stay as they are and are answered as they were.
- Desktop and server share the rules of a card in one package of `lib/`,
  and each keeps its own rows.
- The apps come before the bots' tool in a release, or a bot would ask
  with a card nobody sees.

## Signs the decision was wrong

- Bots ask with a card where they could have gone on, more than once in
  ten chats.
- People press and then write what they meant, so that the choices were
  no answer.
- A kind is added that the five parts of decision 3 cannot hold.
- Both standards come to allow an answer hours later, and engines take
  it up. The card can then be sent through them.

## Options considered

- **Elicitation itself.** Rejected for now: the answer returns to a call
  that stays open, which ends in a minute in one engine and has no
  screen in another. The words of the model are kept so that it can be
  served later.
- **The question stays in a task, and the chat links to it.** Rejected:
  the person is sent to another screen, and the bot waits to be told.
- **The bot writes its buttons into its message.** Rejected: the bot's
  words would say what a press does.
- **Going on by a timer, or as soon as the bot looks.** Rejected: a bot
  on a subscription does nothing by itself.
- **Counting every press as the owner's own instruction.** Rejected: the
  bot wrote the label, so a press in an automation's turn must not free
  it of that automation's limits.
