# ADR 0496: The Inbox has three groups, and a person's turn lists their unfinished tasks beside its rows

> Status: accepted, built on the desktop; supersedes in part
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (decision 9, that the Inbox is one list of rows); superseded in part
> by [ADR-0499](./0499-the-inboxs-number-is-how-many-lines-the-persons-turn-lists.md)
> (decision 2, that the number stays as it was counted)
> Date: 2027-01-01

## Context

ADR-0475 makes the Inbox a list of rows, and beginning a task makes no
row. A person who began a task, or put its row away, no longer saw it
there unless a separate group of work in progress listed it, and that
group held bots' and others' work beside the person's own.

## Decision

1. The Inbox has three groups: the person's turn, news and done. The
   desktop's, the phone's and a bot's Inbox are alike.
2. The person's turn lists the Inbox's rows and, beside them, every task
   they are the assignee of that is not done, but one another person
   reviews. One that waits on something outside stays.
   Such a task is read from the tasks and is not stored as a row. Where
   a row of the task is listed, the task is listed once, by the row. The
   number stays as ADR-0475 decision 10 counts it: only what calls.
3. A task the person began stays until it ends, and says only that it is
   in progress, or waiting, where its row or its line says what
   happened.

## Consequences

- The Inbox reads the person's tasks with its rows.
- The group can list more lines than the number says: a task begun, and
  one a person gave themselves and has not begun, call for nothing.
- What others and bots do that waits for nothing of the person's is in
  the tasks alone, until it asks or ends.

## Signs the decision was wrong

- People take the number to be wrong because the group holds more lines.
- People put the same task off again and again to clear the group.

## Rejected alternatives

- **A group of work in progress.** It held the same task as the person's
  turn under another name, and what others do beside it.
- **A row for each task begun.** A row is a thing that happened, and one
  stored for as long as a task is open would be a second record of the
  task's state.
