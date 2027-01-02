# ADR 0521: A task has up to five helpers who work on it and never finish it, and every organization has Cowork

> Status: accepted, not built; supersedes ADR-0475 in part (decision 16,
> and the words "is on or off" wherever another of its decisions has
> them)
> Date: 2027-01-02

## Context

A task has one assignee, so work that takes two bots is two tasks, or
one task that only one of them can read and write. Cowork draws a piece
of work with whoever is responsible for it and whoever works on it
beside them.

A list of assignees would leave open who finishes, returns or gives the
work on, and whether it is done when one of them says so.

ADR-0475 decision 16 lets an organization turn Cowork off. Tasks of a
document, teaching a bot from one and the screens drawn for them all
assume documents, so every one of them would need a second shape for an
organization without them. No organization in production has it off.

## Decision

A task keeps its one assignee, who is responsible for it, and may have
up to five helpers, people or bots, who work on it and decide nothing
about it. Every organization has Cowork, with no switch.

### Helpers

1. **Who adds and takes off a helper** is who may give the task on: the
   assignee, whoever asked for it and whoever is accountable. A helper
   may take themselves off. The assignee is no helper, and a task given
   to one of its helpers has them as its assignee alone.
2. **Naming one is asked what naming an assignee is**, for each: the
   organization's rules for who may be given work, and for a bot the
   guardrail of a chat and the approval that giving it work needs.
3. **A helper is in the task.** They read it, comment on it, write its
   progress and ask. They do not finish, return, give on, put to
   waiting or take it up.
4. **A helper changes nothing of where the task stands.** Their progress
   and their question leave its status and whose turn it is. Their
   question goes to the assignee alone, who answers it at any status but
   done, and it is taken back when the asker stops being a helper.
5. **Each bot works in a turn of its own with its own rights.** Helping
   gives no bot another's rights, documents, secrets or connections to
   apps. The mark of outside words is the task's, so it holds for every
   bot in it. The limits on starts, on depth and on work a bot starts by
   itself count each bot's turns as before, and comments between bots of
   one task meet the limits that already end such a loop.
6. **One turn runs for a task and a bot**, where one ran for a task.
   When the task is done, given on or deleted every turn of it stops,
   and a helper taken off has theirs stopped at once.
7. **The errand stays the assignee's.** A person's own bot does a task
   its owner is the assignee of (ADR-0398); a helper who is a person
   sends no bot to it.
8. **The Inbox tells a helper of what is theirs.** Being made a helper
   is one row and wakes a bot. After it come the comments, the questions
   put to them and the answers to theirs, and no move of the assignee's.
   A task counts in a helper's number only while a question waits for
   their answer.
9. **A bot is told in garam's words** that it helps with the task and
   who finishes it. It adds helpers where it makes or changes a task,
   and what it reads of a task says who is responsible and who helps.

### Cowork

10. **The operations that read and set an organization's services are
    removed**, with the refusal `service.off`, the console's switch and
    the link preview's `off`.
11. **What keeps tasks and documents apart stays**: the base knows no
    service, each keeps its own tables, and a service still declares
    what of its own is erased (ADR-0475 decisions 2 and 17).

## Consequences

- Who finishes a task, and whom a return reaches, have one answer.
- A helper bot that needs a page it may not read says so; nobody's
  rights are lent to it.
- The store of running turns, on the server and on a PC, is keyed by the
  task and the bot.
- A helper that finishes its part can only say so; the assignee ends the
  work.
- An organization cannot be given tasks without documents.
- A task made before helpers has none, and nothing is moved.

## Signs the decision was wrong

- Helpers are made assignee only so that they can finish their part.
- A task's helpers wait on a question of one of them that the assignee
  never sees.
- Tasks with helpers reach the limits on starts where tasks without
  them do not.
- An organization asks for tasks and refuses documents.
