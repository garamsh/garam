# ADR 0486: Who is accountable for a task is changed by whoever asked for it or is accountable, and not by its assignee

> Status: accepted, not built in garam-server; supersedes in part
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (decision 4, that `accountable` is changed by whoever may assign)
> Date: 2027-01-01

## Context

ADR-0475 lets whoever asked for a task and whoever is accountable for it
delete it, and lets whoever may assign it, its assignee among them,
change `accountable`. An assignee could name themselves accountable and
then delete the task, so the limit on deleting held nothing.

## Decision

Who may delete a task is decided by those who may delete it.
`accountable` is changed or taken off by whoever asked for the task and
whoever is accountable for it, and by nobody else: an assignee who does
is refused with `task.party`. The assignee still writes the task's other
fields and still hands it on. `lib/task` carries the rule.

## Consequences

- A screen shows `accountable` as read-only to whoever may not delete the
  task.
- An assignee who needs somebody else to answer for a task asks whoever
  may name them.

## Signs the decision was wrong

- Tasks stay under an accountable person who has left the work, because
  only that person and the requester can name another and neither does.

## Rejected alternatives

- **Deleting left to the requester alone.** Whoever answers for a task
  would no longer be able to end one that should not exist.
