# ADR 0520: A bot's question carries its situation and what each choice brings about, and a person decides from the card alone

> Status: accepted, built in part (the values, what the bots' tools
> refuse and what a PC keeps); amends
> [ADR-0432](./0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)
> decision 1 (what a card holds and takes) and
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (what a task's question holds)
> Date: 2027-01-02

## Context

A person reads a bot's question in the Inbox or on a phone, often
without the conversation before it. A question and the labels of its
choices do not tell them what is going on or what a press leads to.
sauce decided the shape (2027-01-02): the PC and the phone draw one
card, with the question, the situation, links to documents, and the
choices below them, one under another.

## Decision

1. **A question, in a chat or on a task, holds more.**
   - `context`: the situation, 1 to 400 characters of plain text, with
     no markup and no link.
   - `multiple`: more than one choice may be taken.
   - On a chat card's choice, `recommended`. On a task question the
     button of kind `primary` already says it, so no second field does.
   - On an answer, `picks`: the choices taken of several.
   - What a choice brings about is the `note` a choice already has.
2. **The bots' tools require what the person needs.** `ask_in_chat` and
   every tool a bot asks by on a task require `context`, and a `note`
   on every choice. Without one no question is made, and the bot is told
   in one sentence what is missing and how to write it. The tools say
   that the person decides from the card alone, in their Inbox.
3. **The public API takes all of it as optional.** An app already
   shipped, and a question a person writes, keep working, and a card
   without `context` is read and drawn.
4. **A recommendation is the bot's word, on a choice alone.** At most one
   of one choice, and any number of several. A card whose press is a
   permission (a send, an app's call, a skill, a connector) or picks a
   person takes none and draws none, and preselects nothing.
5. **What the person read is what they answer.** `context`, `multiple`
   and `recommended` are part of a card's revision, so an answer to a
   card that changed is refused. `context` is the bot's words: drawn
   apart from what garam checked, and marked as outside words, sealed,
   exported and deleted with an account as the question's text is.
6. **Several answers.** An answer that takes none is refused. One choice
   sent by an app that does not know `multiple` is taken. A task's
   answer keeps `button` beside `picks`.
7. **Links to pages.** The bot gives at most three page IDs that it can
   read, garam fills in each title, and a viewer who cannot read a page
   is shown no title, as a task's link does. This is built last.
8. **The card is drawn as one part**, in the chat, the Inbox and a task:
   question, situation, links and choices inside it, the whole face of a
   choice pressed, a suggested one tinted and read out as suggested, and
   once answered only the question and what was taken.

## Consequences

- A bot's question takes more words to write, and one call more where it
  left them out.
- `ChatCardDraft` refuses unknown fields, so garam-server takes the new
  ones before a cluster's connector that sends them is deployed.
- A question asked before this has no situation and is drawn without.

## Signs the decision was wrong

- People open the conversation before they answer a card.
- Bots fill `context` with the question again, or with one fixed line.
- People take the suggested choice without reading the others.

## Options considered

- **Requiring the values in the public API.** Rejected: it breaks shipped
  apps and the questions people write.
- **A `recommended` field on a task's buttons.** Rejected: `primary`
  means the suggested one already, and two fields could disagree.
- **Markup and links inside `context`.** Rejected: a bot's text would
  then choose where a press on the card leads.
