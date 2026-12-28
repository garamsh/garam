# ADR 0380: A task that goes to someone else takes back every question still open on it

> Status: accepted; superseded in part by
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (decision 1: a page's properties and a take-back assign nobody, and
> the rule is `lib/task`'s; not built)
> Date: 2026-12-22

Adds to
[ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
decisions 4 and 5.

## Contents
- Context
- Decision
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

ADR-0377 withdraws a question only where its asker takes it back, or
where a task leaves `review` without the answer. Outside `review` the
assignee answers what others asked. A bot that was given nothing could
therefore make itself the assignee of a task whose question its owner
was asked, and answer it, which decision 5 says a bot cannot.

## Decision

1. **A task whose assignee changes takes back every open question**,
   whoever asked it: by an `assign`, a write of the page's properties,
   taking a change back, or taking the assignee off. To ask the new
   assignee, that `assign` carries a question of its own. An `assign`
   to the same assignee leaves the questions as they are outside
   `review`; in `review` it makes the task `planned`, which takes back
   what the assignee asked.
2. **The rule is one function**, `Task.Withdraws` in `lib/cowork`,
   which the server and the desktop call.
3. **The move that takes them back says who made it**, in the task's
   record, as every move does.
4. **The personal Cowork keeps a page's latest 200 moves**, the oldest
   dropped first. Questions and answers are all kept.

## Rejected alternatives

- **Refusing the answer instead.** The question would stay open with
  nobody who may answer it, and would still be drawn as asked.
- **Refusing to reassign a task with an open question.** Handing work
  on would wait on whoever was asked.

## Consequences

- An owner who passes a task on sees the earlier question as withdrawn,
  and asks again where the answer is still wanted.
- A task's history in the personal Cowork does not reach past its
  latest 200 moves.

## Signs the decision was wrong

- Questions are routinely asked again word for word after a handover.
- Someone needs a move that was dropped from a personal task's history.
