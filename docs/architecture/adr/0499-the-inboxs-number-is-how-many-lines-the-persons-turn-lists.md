# ADR 0499: The Inbox's number is how many lines the person's turn lists

> Status: accepted, not built; supersedes in part
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (decision 10, what the menu's number counts) and
> [ADR-0496](./0496-the-inbox-has-three-groups-and-a-persons-turn-lists-their-unfinished-tasks-beside-its-rows.md)
> (decision 2, that the number stays as it was counted)
> Date: 2027-01-01

## Context

ADR-0496 lists the person's unfinished tasks in their turn beside the
rows that wait for them, and left the number counting the rows alone. A
person who sees four lines under a two reads it as a fault.

## Decision

1. **The menu's number, the number beside the person's turn and the
   number on the phone's home are the number of lines the person's turn
   lists.** A bot's Inbox counts alike.
2. **The server counts it**, as `yours` of the Inbox, over what it
   holds. A screen adds only what the server does not hold, as what
   waits on a PC.
3. **The lines are those of ADR-0496 decision 2**: one for a link, and
   one for each further open question or call of that link, over the
   links with a row that waits for the reader and the tasks they are the
   assignee of that are not done, but one another person reviews.
4. **Putting a task's rows away does not take it from the number, and
   putting them off does**, until their time.
5. **A task the reader may not read is not counted.**
6. **That something new calls is said by a notification and by the
   unread dot**, and by no second number.

## Consequences

- The number includes what the person gave themselves and what they
  began, which call for nothing.
- A screen that added those tasks itself counts them twice until it
  stops.

## Signs the decision was wrong

- People stop looking at the number because it never reaches zero.

## Rejected alternatives

- **A number of what calls beside the number of lines.** Two numbers of
  one group read as a fault.
- **Each screen counting its own lines.** A screen holds a page, not the
  whole Inbox, and three would count three ways.
