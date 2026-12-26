# ADR 0425: A failure of the whole app is said in a notice, and one of a field or a screen beside it

> Status: accepted; supersedes in part
> [ADR-0103](./0103-the-console-has-one-design-system-and-asks-the-server-what-a-caller-may-do.md)
> (under "Feedback", that there are no error toasts)
> Date: 2026-12-25

## Context

ADR-0103 decided that an error attaches to the field it is about and
that there are no error toasts, because a toast is gone before it is
read and points at no field. Some failures have no field and no screen:
a place cannot be reached, a task in the background failed. The decided
design of the app's notices shows them in one stack at the bottom
right, over whatever screen is open, and the web and the app take that
stack from the same design package and ship together.

## Decision

1. A failure of the whole app is said in a notice at the bottom right.
   One the person has something to do about stays until they close it.
2. A failure of an input field, or one inside a single screen, is said
   beside it, as ADR-0103 decided.
3. One failure is said in one place, never in both.

## Consequences

- A screen needs no banner of its own for what is not about it.
- A notice that asks something of the person does not leave by itself,
  which answers ADR-0103's reason that a toast is gone before it is
  read.
- Whoever adds a failure decides which of the two it is.

## Options considered

- **Keep no error toasts.** A failure with no field would need a place
  on every screen, or go unsaid on the screens that have none.
