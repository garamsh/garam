# ADR 0411: Mail to a team with no contact stays with who received it when it came, and moving such a team asks the right to add its members

> Status: accepted, built, but for the screens of a person who
> receives; supersedes in part ADR-0396 (of decision 7, that a change
> of contact above moves the waiting mail and that `receivedBy` says
> which reader it is, and of decision 19, that a move can give waiting
> mail to another reader)
> Date: 2026-12-23

Append-only: once merged, the body below is not rewritten. A fact later
found wrong is corrected in an appended note, not edited out; a revised
decision is a new ADR that supersedes this one.

## Context

- By ADR-0396 decision 7 the mail of a team that names no contact is
  read by the contact of the nearest team above, and past the top by the
  organization's owners and administrators. Who that is was worked out
  at each read.
- By its decision 19 who may change two teams may put one under the
  other. So somebody who may change a team with no contact, and is the
  contact of another, could move the first under the second and read
  mail that was written before, to someone else. They needed no right to
  read it, nor to add anyone to the team. The same was had of a team
  with a contact by moving it and then taking its contact away.
- The writer was told in `receivedBy` who receives, and wrote for them.

## Decision

1. **Mail to a team that has no contact who can receive is for who
   receives it when it is stored, and that is kept with it.** A move of
   the team, and another contact in a team above, show it to nobody new.
   - Where that one can no longer receive for the team they were the
     contact of, since they left it, were suspended or were switched
     off, or since that team was deleted, the organization's owners and
     administrators receive. Someone another took over from goes on
     receiving what came to them.
   - Mail that owners and administrators received goes on being theirs,
     whoever they are by then.
2. **A contact the team itself is given reads what waits, but for what
   its writer may not send it.** ADR-0396 decision 7 passes over a bot
   the writer may not write to. That is asked of the writer again at
   every list, taking and answer, so naming such a bot afterwards shows
   it nothing the writer was kept from telling it. A writer is passed
   over as a receiver of their own mail in the same way.
3. **A change of a team's `parent` always asks `iam:group.member-add`
   on that team too, and a change of its `contact` where another
   receives its mail after it**, beside what ADR-0396 decision 19 asks.
   It decides who reads what others wrote, which is what adding a member
   does.
   - A move asks it also where the team has a contact who can receive:
     once that one leaves or is suspended, who stands above by then
     reads what waits. A move to the top asks it as any other.
   - Of `contact` it covers naming one, oneself included, and taking one
     away.
   - **A team beneath with no contact follows the change without being
     asked about**: mail it gets from then on goes to who receives above
     it by then, which is what standing beneath a team means. What waits
     there stays with who received it (decision 1).

4. **`receivedBy` names a team the reader may read, or nothing.** It is
   left out for the owners and administrators and for a team above that
   the reader may not read alike, so it tells nobody that such a team
   is there (garam-server ADR-0409). ADR-0396 decision 7 had it say
   which.

## Rejected alternatives

- **Asking the further right and leaving the waiting mail to move.** Who
  holds the right would still be shown what was written to someone else,
  and the writer was told otherwise.
- **Refusing to move a team while mail waits.** A piece nobody answers
  would hold the team where it is.

## Consequences

- What a contact above received stays theirs after they are replaced, so
  a handover does not carry it. The team below names a contact of its
  own to be given it.
- A change of a team's own contact still moves its waiting mail, and now
  asks the right of decision 3.
- Somebody who may change a team and not add its members can no longer
  choose its contact.
- The contract says so at `sendTeamMail` and `updateGroup`.

## Signs the decision was wrong

- Mail waits with contacts who were replaced and do not answer, and
  organizations ask how to hand it on.

## Note, 2026-12-23: every change of contact asks the right

Decision 3 says that a change of `contact` asks `iam:group.member-add`
"where another receives its mail after it". As built, every change of it
asks: naming another than the team has, and taking one away, whether or
not that one could still receive. Only naming the one it has asks
nothing more.

Whether another receives after a change hangs on who is suspended and
which bots are switched off, which the caller may not be able to see. An
answer that followed it would tell them, and would allow by one minute
what it refuses by the next. For the same reason the right is asked
before anything is said of whether the contact named could receive.

## Note, 2026-12-23: one who holds a piece is always told that they do

A bot lists its mail with a token for `iam:message.send` alone, and who
holds a piece is answered to those who may see that one. So the holder's
own name is answered to them whatever their token carries. Without it a
bot could not tell the piece it took from one another holds, and would
pass its own by.
