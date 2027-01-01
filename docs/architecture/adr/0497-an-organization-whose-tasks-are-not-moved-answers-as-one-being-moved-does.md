# ADR 0497: An organization whose tasks are not moved answers as one being moved does

> Status: accepted, built on the desktop; supersedes in part
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (that a new desktop meets 404 on the new operations of a server not
> moved yet, and says garam has yet to update)
> Date: 2027-01-01

## Context

ADR-0475 has a new desktop meet 404 on the new operations where an
organization's tasks are not moved yet. The platform moves one
organization at a time, and an app that meets one not moved and one
being moved can do the same with both: wait and ask again.

## Decision

1. An operation on a task of an organization whose tasks are not moved
   yet answers 503 `cowork.tasks_moving` with the time to ask again, as
   one being moved does.
2. The lists under `/v1/me` say such an organization is `unavailable`.
3. The app asks that organization's own path, and where the answer is
   `cowork.tasks_moving` it says the organization's tasks are being
   moved and to open it again shortly, and reads again after the time
   named. Any other failure is said as a read that failed.

## Consequences

- The app needs no answer of its own for a server not moved yet.
- An organization listed as unavailable costs one more request.
- A person on a server that never moves reads that its tasks are being
  moved.

## Signs the decision was wrong

- People wait on an organization that no one is going to move.

## Rejected alternatives

- **404, as ADR-0475 has it.** It says the operation is not there, which
  an app cannot tell from a task that is gone, and it names no time to
  ask again.
