# ADR 0474: The owner makes a one-time automation on a pull request or a CI run, and what starts a bot is read as one list

> Status: accepted, built in part (no screen shows the list or makes
> the automation yet); amends
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> (decision 22: a pull request's title is shown to the owner who picks
> one)
> Date: 2026-12-28

## Context

- What starts a bot by itself is set in three places: an automation on
  a schedule or a request from outside, the setting of what other
  senders wake, and the waits a bot makes, which the owner does not see.
- Only a bot could ask to be started when a pull request or a CI run
  ends (ADR-0450 decision 21).
- To pick a pull request, a person reads its title. ADR-0450 decision
  22 reads the state alone.

## Decision

1. **An automation may wait for a pull request or a CI run.** It runs
   once when the pull request is merged or closed, or when the CI run
   has finished, and turns off. It never repeats.
2. **It ends.** 7 days unless the owner says, 30 at most. When the time
   has passed, when the bot no longer has the GitHub connector or when
   the sign-in cannot read it, it turns off, says why and runs nothing.
   What has happened already cannot be waited for.
   The time of the event decides, not the time the PC reads it: one
   that ended within the automation's days runs although the app was
   closed then, and one that ended later runs nothing.
   It is turned off only where the send can be tried, and one cut short
   between the two says so and is not started again.
3. **It reads as a wait does:** for a bot given the connector, with that
   connector's sign-in, conditional requests and no new permission. The
   stop switch holds it as it holds a wait.
4. **The owner picks from the repositories and open pull requests** the
   same sign-in reads. A title is another person's text: it is shown to
   the owner as text, one bounded line. It is not stored, not logged
   and not given to a bot. No comment or body is shown.
5. **A bot may write a note on a wait,** one line of at most 200
   characters, for the owner to read. It is not part of the wake, and
   no tool answers it to a bot (ADR-0457 decision 22).
6. **What starts a bot is read as one list:** automations, each bot's
   setting of new messages and the waits held. Each stays stored where
   it was. The owner drops a wait from it.
7. **A chat shows what an automation sent as one line** that says an
   automation started it, with the instruction behind it.

## Consequences

- Another person's title reaches the owner's screen.
- A pull request that ends after the automation's time is not acted on.
- An automation's file holds a third way to start.

## Signs the decision was wrong

- Owners make the same pull request automation again and again.
- A title leads an owner to allow what they would not have.

## Options considered

- **The owner's automation as a wait of the bot's:** a wait wakes with
  one line and carries no instruction or allow list.
- **One table for all three:** an automation is a file (ADR-0320), and
  a wait ends with the message server's one transaction.
- **A number typed with no title:** the owner cannot tell that it is
  the pull request they mean.
