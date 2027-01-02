# ADR 0510: A turn marked by one repository's writers alone makes the ordinary writes to that repository

> Status: accepted, not built; amends
> [ADR-0506](./0506-a-bot-reads-and-writes-github-by-garams-tools-and-the-shell-of-a-turn-nobody-asked-for-does-not-reach-it.md)
> (decision 4)
> Date: 2027-01-02

## Context

A bot that reads a pull request and is asked to comment on it, or that
fetches a branch, fixes it and opens a pull request, does both in one
turn. Decision 4 of ADR-0506 counts the narrow mark as the mark of
outside words wherever it is not named, so what was just read holds the
write back.

## Decision

1. **A turn whose only outside words bear the narrow mark of one
   repository makes the ordinary writes to that repository** by garam's
   tools: an issue, a comment, a review that is no approval, a pull
   request, a push to a branch of the bot's own, and a CI run run again.
   The words are what garam's tools give as theirs, and what they bring
   about is written only to the repository those people may write to.
2. **Whose turn writes is as decision 5 of ADR-0506 has it.** What came
   of a turn with the mark of outside words, work that others asked for
   and a restricted task gain no write by this.
3. **For every other act the narrow mark is the mark of outside words:**
   a heavy write, a forced push, a write to another repository, the same
   owner's among them, and every send outside these tools. A wait and
   the wake it brings take it as decision 4 of ADR-0506 has it.
4. **The mark is read again right before a write,** which is refused
   where other outside words were added meanwhile. A repository is told
   by GitHub's number of it and not by its name.

A turn whose shell reached GitHub bears the mark of outside words
(ADR-0506 decision 7) and is none of decision 1's.

## Consequences

- Reading and then writing in one repository takes one turn.
- A turn that reads two repositories writes neither.

## Signs the decision was wrong

- Work that spans two repositories stops at the second write.

## Options considered

| Option | Why not |
|---|---|
| The narrow mark as any outside words for writes | reading what is to be answered would end in no answer |
| Writing every repository the turn read | one repository's writers would choose what is written to another |
