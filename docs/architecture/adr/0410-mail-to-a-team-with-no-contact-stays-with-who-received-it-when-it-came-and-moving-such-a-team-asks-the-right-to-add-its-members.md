# ADR 0410: Mail to a team with no contact stays with who received it when it came, and moving such a team asks the right to add its members

> Status: accepted, not built; supersedes in part ADR-0396 (of decision
> 7, that a change of contact above moves the waiting mail, and of
> decision 19, that a move can give waiting mail to another reader)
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
  read it, nor to add anyone to the team.
- The writer was told in `receivedBy` who receives, and wrote for them.

## Decision

1. **Mail to a team that has no contact who can receive is for who
   receives it when it is stored, and that is kept with it.** A move of
   the team, and another contact in a team above, show it to nobody new.
   - Where that one can no longer receive for the team they were the
     contact of, since they left it, were suspended or were switched
     off, the organization's owners and administrators receive. Someone
     another took over from goes on receiving what came to them.
   - Mail that owners and administrators received goes on being theirs,
     whoever they are by then.
2. **A contact the team itself is given reads everything of the team's
   that is not answered**, as ADR-0396 decision 7 has it. Only
   a member can be named, so nobody reads it who was not added to the
   team.
3. **Moving a team with no contact who can receive under another asks
   `iam:group.member-add` on the moved team too**, beside
   `iam:group.update` on both. It decides who reads the team's mail from
   then on, which is what adding a member and naming them does. Moving
   it to the top asks nothing more.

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
- A team with a contact is not touched by this: a change of its contact
  moves its waiting mail as before.
- The contract says so at `sendTeamMail` and `updateGroup`.

## Signs the decision was wrong

- Mail waits with contacts who were replaced and do not answer, and
  organizations ask how to hand it on.
