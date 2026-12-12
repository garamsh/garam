# ADR 0251: A registered personal bot is a record the organization addresses by mail its owner's desktop takes

> Status: accepted
> Date: 2026-12-13

Drafted for #2501, part 1 of 3 (the platform model and routes). Reserves
no number in the issue: 0251 is the next free one on `dev` and in the
open pull requests.

## Context

- **What is decided.** A PC joins an organization and registers its
  representative bot and personal bots with it (ADR-0225, amended by
  ADR-0249). The organization mails them and cannot wake, create or
  change them; its mail lands in the desktop's inbox; the desktop opens
  the connection, never the organization (#2465). Registering follows
  the way a person joins, and ending it is the owner's, at any time.
- **What ADR-0225 decision 7 and ADR-0249 decision 4 left open.**
  Whether garam holds a registered bot as an agent record or as a
  declaration at an instance (ADR-0192, ADR-0194), and how mail reaches
  it.
- **What those two are.** An agent record is an actor an operator
  assigns and provisions, and ADR-0014 keeps it out of the members. A
  declaration is what an instance applies. A registered bot has no
  operator and no instance: it runs on its owner's PC and AI account.
  The queue agents read from (ADR-0013) is fenced by the agent
  execution fence and signed per claim (ADR-0101), for a process that
  garam admitted as that agent.

## Decision

1. **A registered bot is a record of its own,
   `platform/internal/registration`.** It is neither an agent record
   nor a declaration, since each carries what a desktop's bot has no
   use for and lacks what it needs: its owner, its desktop, and why it
   is a member. garam draws its GRN, `grn:<org>/iam/bot/reg-<hex>`,
   under the one identifier space bots of an organization share
   (ADR-0203 decision 4), and keeps the desktop's own identifier to
   find the same bot when the desktop registers its set again.
2. **The owner's membership holds the registration.** The row's key
   includes the organization membership, so a person who leaves or is
   removed from the organization takes their registrations, and the
   mail those hold, with them.
3. **A desktop registers by replacing its set.** `registerDesktopBots`
   makes the request the whole of what one desktop has registered in
   one organization: exactly one representative and any number of
   registered bots, up to fifty. A bot held keeps its GRN, a new one is
   given one, and one left out is removed. `endDesktopRegistration`
   removes the whole set, which is leaving, and is what the owner calls
   to end a registration from garam.sh. Only membership is asked of the
   caller: the organization decides nothing about a bot its member
   registers (ADR-0249).
4. **Mail is a table the owner's desktop reads, not the agent queue.**
   A member mails a registered bot with `sendRegisteredBotMail`,
   authorized as `iam:bot.read` on the organization. The mail waits
   until the desktop takes it. The desktop lists its waiting mail,
   marks it taken and replies over its own session, opening each
   connection itself; garam holds nothing it must dial and wakes
   nothing. A reply is stored for the member who wrote the mail, who
   reads it with `listMyBotReplies`. The agent queue is not used: no
   agent process claims this mail, so the fence and the per-claim
   signature have no one to bind, and the owner's session is the
   credential. Sending asks `iam:bot.read`, the action a member holds to
   see the organization's bots, so a role that may read may also write
   to a registered bot's inbox: this is chosen over a new action while
   mail is the only thing an organization can do to such a bot, and a
   dedicated action, such as `iam:bot.mail`, is what an organization
   that needs to withhold it would ask for. The owner's session is the
   whole credential: a stolen session reads and answers the owner's
   inbox, as it does everything else the owner's account holds.
5. **What a desktop sees is its owner's.** Listing, taking and replying
   are scoped to the signed-in person and the desktop identifier the
   request names, so mail of another person's or another desktop's is
   absent or 404, never refused with a reason.
6. **The organization's screens read owners from the same list.**
   `listRegisteredBots` answers each bot with its owner's GRN and
   name. Showing them, and the roles, groups and lead role a registered
   bot is given, are #2769's.

7. **What one member can store is bounded.** A member registers bots
   from at most ten desktops in one organization, fifty bots each; an
   organization's listing answers its oldest thousand; a bot holds at
   most a thousand mail it has not taken and refuses more with 429
   until its desktop takes some; one piece of mail is answered once;
   replies are read a hundred at a time, older ones by asking again
   with `before`. Mail from a sender who has left the organization is
   not delivered and cannot be answered. A name, a body or an
   identifier holding a NUL character is refused as invalid.

## Consequences

- Nothing in the organization can wake a registered bot: there is no
  route that does, which is ADR-0249's rule held by construction.
- The desktop's side of this (registering on join and when the owner
  changes the set, polling, writing mail into the hub inbox, replying)
  is part 2 of #2501; until then no desktop calls these routes.
- Mail is plain text up to 65536 characters, stored until the bot's
  registration or its sender goes. It is not signed by garam as the
  agent queue's messages are.
- An organization that is deleted takes its registrations and their
  mail by the same cascade as its members.

## Signs the decision was wrong

- A registered bot needs the agent queue's guarantees, such as a lease
  or a signed sender the bot verifies alone.
- The organization needs to give a registered bot a policy or a
  permission as it does an agent, which a record apart from the agent
  domain would have to duplicate.
- Desktops poll often enough for the listing to cost more than a
  held connection would.
