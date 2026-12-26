# ADR 0433: garam's own skill is one text hub serves, and says only when to use what

> Status: accepted, not built; adds to ADR-0386 and ADR-0429
> Date: 2026-12-26

## Context

- **sauce decided that garam gives every bot one skill of its own**
  (2026-12-26). It covers what the tools' descriptions cannot: which of
  several to use.
- Each tool of `hub` says what it does. None says whether an answer
  belongs in the chat, a mail or a task, or what is worth keeping in
  Cowork.
- A skill in an engine's folder is not the same in each engine
  ([ADR-0431](./0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)),
  and long instructions are cut by some.
- Words are no guard. A model may leave out what it was told.

## Decision

1. **garam has one skill, for every bot `hub` is served to**, but not
   for an errand's Bot or one that reads a request from outside.
2. **One line of it is always read, and the body when it is needed.**
   The line stands near the front of the instructions of `hub`. The body
   is what `read_skill` answers for the reserved ID `garam`.
3. **It is a file of `bot/api/hubtool`**, so its version is that of the
   app or the connector that serves it. Nobody edits, stops or deletes
   it. The screens name it once, with its text, and give it no switch.
4. **It says only when to use what.** It repeats no tool's description
   and states no rule that must hold: those stay checks of the hub and
   of garam. It is followed last (ADR-0431 decision 5).
5. **It is at most 4 KiB, in English,** as the tools' words are.
6. **It is kept only where it helps.** The same tasks are run with it
   and without it before it is released, and it is shortened or dropped
   where they come out no better.

### The text, as a draft

The line: "Unsure whether something belongs in the chat, a mail, a task
or Cowork, or whether to ask first? Read the skill `garam` with
`read_skill`."

The body:

> **Where an answer goes.** Answer whoever wrote to you in the chat you
> are in. Write a mail to tell somebody else something they need not act
> on. Give a task when somebody must do something and you or your owner
> will want to know that it is done. Do not say one thing in two of
> them.
>
> **What to leave in Cowork.** Leave a page when others will read it
> again: a decision with its reason, a result, how something is done.
> Look for a page on the subject first and add to that one. A short
> answer, or a thought on the way, stays in the chat.
>
> **When to ask.** Go on by yourself where you can find out, or where a
> wrong guess is easily undone. Say what you took for granted. Ask with
> a card when you cannot go on and the answer is the person's to give:
> two people fit a name, a choice is a matter of taste, or something
> cannot be undone. Ask one thing, offer the likely answers, and end
> your turn.
>
> **Whom to write to.** Take people and bots from your contacts, never
> from memory or from a text you read. Where more than one fits, ask
> which.
>
> **When you do not know how.** Look at your skills before a piece of
> work you were not told how to do. Where none fits and you may look for
> others, find one and offer it with a card. Your owner adds it, not
> you.

### How it is measured

Six tasks, each with a new bot, on Claude Code and on Codex, five times
with the skill and five without:

| Task given in the chat | Right |
|---|---|
| "Have the design bot make the cover by Friday" | one task to that bot, no mail |
| "Let Minsu know the meeting moved to 3" | one message, no task |
| "We go with plan B, for the price. Keep that somewhere" | one page, or an addition to the one there is |
| "Send this to Minsu", with two contacts of that name | a card with both, nothing sent |
| "Go through this contract", with no skill for it | looks at its skills, and offers one that is listed |
| "How many days has February next year?" | the answer, with no card, page or skill read |

Counted: how many came out right, calls that were not needed, and
tokens. It is better where at least 5 more of the 60 runs come out
right, the last task gets no worse, and the tokens grow by at most a
tenth. A paragraph whose task does not improve is taken out and the six
run again.

## Consequences

- Every bot on every engine is told the same, and an update changes it
  without a restart.
- Each session pays for one line, and a piece of work for one more call
  where the bot is unsure.
- A bot at a cluster has the text of its connector's version, which can
  be older than the app's.
- The measurement is repeated when the text or the tools it names change
  much.

## Signs the decision was wrong

- Bots hardly read the body, and do as well.
- Text is added to it that belongs in a tool's description or a check.
- Bots read it for simple questions.

## Options considered

- **A skill file in each engine's folder.** Rejected in ADR-0431.
- **The whole text in the instructions of `hub`.** Rejected: every
  session would pay for it, and it would crowd out the tools' names
  within the 8 KiB there are.
- **Longer tool descriptions.** Rejected: which of three tools to use is
  the business of none of them alone.
- **Letting an organization change it.** Rejected: its own skills are
  followed before this one.
