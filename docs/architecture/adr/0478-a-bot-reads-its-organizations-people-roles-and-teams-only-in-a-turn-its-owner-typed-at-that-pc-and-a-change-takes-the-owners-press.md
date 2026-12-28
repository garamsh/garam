# ADR 0478: A bot reads its organization's people, roles and teams only in a turn its owner typed at that PC, and a change takes the owner's press

> Status: accepted, not built; settles what
> [ADR-0476](./0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
> decision 8 left open; supersedes in part ADR-0123 (decisions 3, 4 and
> 6, for what manages an organization); garam-server's part is its
> ADR-0471
> Date: 2026-12-28

The owner (sauce) decided that a bot with the right may do by its tools
what the console does, no further than the person who asked it, that a
change applies only when that person presses, that both are recorded,
and that reading comes first (ADR-0476). The app loses its screens for
managing, so the bot is to find and go on from what it found: "put
Jimin in the development team". The owner also decided that the bot is
given what it reads, and that this is guarded as an organization's
document that a bot reads is.

## Contents
- Context
- Decision
- What guards it once it is read
- The order of the work
- What each earlier ADR keeps
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

- **No bot has a tool that manages an organization**, and no route that
  manages takes a bot's token.
- **A bot's token says whose bot it is and not who asked.** Its `sub` is
  the bot's owner (garam-server ADR-0372) in a turn the owner wrote and
  in one that a schedule or a wake began alike.
- **A registered bot can already find who is there.** `find_contacts`
  answers it people, teams and bots by name, with the teams each is in,
  in any turn (ADR-0396). It answers no role.
- **The hub's check for the owner's own chat asks less than is needed
  here.** It takes what the owner wrote on another device, the press of
  a card and a turn that read outside content for the owner's chat, as
  its other uses need.

"What manages an organization" is what the garam console shows of it
(ADR-0476 decision 5).

## Decision

### The first step: reading

1. **A bot is given the names of people and teams, the roles people hold
   and the teams they are in, and nothing else.** Not given are an
   e-mail address, a rule, a description or another text somebody wrote,
   an access record, a secret, a key and a link that admits somebody.
   The owner reads those in the garam console.
2. **Each bot has a switch for it, off at first.** The bot's owner turns
   it on in the app, on the bot's profile, and no bot does. garam keeps
   it and asks it at every read. Beside it stands: "When you ask in this
   app, this bot can look up names, roles and teams in your
   organization. What it reads goes to its AI's company and stays with
   it, as a document it reads does."
3. **Which bot.** A bot of the owner's PC that is registered with the
   organization, on Claude Code with a personal plan or a model key the
   gateway puts in (ADR-0419 decisions 2 and 5). It reads that
   organization alone.
   - Not a personal bot in no organization, a bot in a seat, an errand's
     bot or a confined Bot. A cluster's bot comes later (§Later).
   - **Not on a PC with a bot that runs without isolation**, unless the
     organization allowed that PC, by the rule and the allowance there
     are for a seat's bot
     ([ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)
     decisions 8 and 28 to 31).
4. **Only in a turn that began with words the owner typed in the app at
   that PC.** The hub asks all of these at every call, from its own
   records, and refuses where one does not hold or cannot be told:

   | | The turn |
   |---|---|
   | a | is the one the bot has in hand, as the daemon names it. The bot names none |
   | b | began with a message in the owner's chat with that bot |
   | c | whose words the owner typed in the box of the app at this PC. The hub keeps that with the message as it takes it |
   | d | which is not from a phone, another PC or a browser |
   | e | and is not the press of a card or a button, nor a suggested reply sent as it was offered, whose words a bot or an engine wrote |
   | f | was not begun by an automation, a wake, a wait, a meeting, a mail, a task, another bot or a request from outside |
   | g | bears no mark of outside content or of another device (ADR-0450 decisions 12 and 13) but the one these reads gave it |

   - The mark of g is told apart by the hub: what these tools answer
     marks the turn (§What guards it once it is read) and does not
     refuse the next read. Outside content that any other tool gave
     refuses it from then on.
   - The check there is for the owner's chat (Context) is not used.
   - The right ends with the turn. The owner's next message begins one
     of its own.
5. **garam asks both, at every request**: the policy service, with the
   owner as subject and the bot as actor, for the action of each read.
   A right that is taken away is gone at the next request.
6. **What is given is found and not listed:**

   | Tool | Asked with | Answers | Actions |
   |---|---|---|---|
   | `find_people_and_teams` | at least 2 characters of a name, and whether people or teams | at most 20: the GRN and the name; of a person the role in the organization; of a team the one above it; and whether there are more | `iam:org.member-list`, `iam:group.read` |
   | `read_person_or_team` | one GRN it was given | of a person, the roles and the teams; of a team, the one above it and at most 20 of its people, with how many there are | the same, and `iam:group.member-list` |

   - One message is answered 100 rows at the most.
   - **What is not in the table is not answered**, and garam holds the
     table and not the PC alone. A column or a row is added by a record
     that says why.
   - They are tools of `bot/api/hubtool` (ADR-0389), served over MCP.
7. **Of two with one name the owner chooses, and not the bot.** The
   names are compared without regard to case, width or spaces.
   - The bot is told that there is more than one and is given none of
     them. garam draws a card in the chat with each one's photo, name,
     role, teams and the day they joined.
   - The press gives the bot the one that was chosen, and opens no other
     read, by e of decision 4. The owner types to have it go on.
   - A name is the person's own to set, so what a tool does it does to a
     GRN and never to a name.
8. **garam draws one line in the chat for each read**: whether people or
   teams were looked up, what was searched for or read, and how many
   were given. It stands apart from the bot's words. The bot does not
   write it and cannot change or delete it.
9. **A read's token is bound to a row for the one message.** The app
   begins the row at garam with its own sign-in, naming the bot and the
   message, and garam gives a token that names the row.
   - The hub alone holds the token and its key, in memory, and ends the
     row with the turn. It lives 10 minutes at the most and opens the
     two reads of decision 6 alone.
   - Any other token of a bot is refused on what manages an
     organization: the one its other tools use, the one the PC's gateway
     gets for its workspace, and one a command line would present. A
     bot's own policies do not change that.
10. **Every read is recorded at garam**: the organization, the owner,
    the bot, the sign-in and its PC, the message's identifier, when,
    each request and whether it was allowed, and the GRN of what was
    found.
    What was asked for and not found is not written, since a bot could
    write the owner's words there. No name is in it. It is kept as long
    as a denial is in the access records, and whoever holds
    `iam:audit.read` reads it, in the console alone.

### The second step: a change, by a press

It is built after an organization's tasks were moved (ADR-0475) and
after a security review of its own. A record of garam-server's holds its
tables and routes.

11. **The bot proposes a change in the turn that found it, and never
    makes one.** Decision 4 holds for a proposal as for a read, with a
    tool for each row of decision 13. The owner who typed the message is
    who asked, and that person alone is asked, sees the proposal and
    presses.
    - garam keeps the proposal: the operation, its whole body, the facts
      it rests on, a digest of all of it, the owner, the bot, the
      message, and how it ended.
    - The card shows what garam read itself, by GRN, apart from the
      bot's words, which are marked as the bot's (ADR-0432 decision 4).
      It is drawn in the chat and in that person's Inbox as a request.
    - A person is shown with their photo, their e-mail address, which
      the owner sees and the bot does not, and the day they joined, and
      it says where another has the same name. An invitation shows the
      whole address.
    - What is lost is shown where a change takes something away.
    - **Each change is confirmed.** Whether an organization may have a
      switch by which a bot changes people, teams or rights with no
      press is being asked of the owner (sauce). Reading does not wait
      for that answer.
12. **All is decided at the press.** The press comes from that person's
    signed-in session, on an operation of its own that takes no bot's
    token, and sends the digest of what was shown.
    - Under one lock with the write garam asks again whether the person
      may, whether the bot may, and whether the facts still hold. A fact
      that moved refuses the press and draws the card anew. A right that
      is gone ends the proposal.
    - What the policy service holds is in another database. It is fenced
      by the lock and the count of writes of garam-server ADR-0392
      decision 5.
    - It is applied once and lapses after 24 hours.
    - The record of decision 10 holds the proposal too: its digest, the
      facts shown, who pressed, by which sign-in and device, and each
      refusal and lapse.
13. **What may be proposed is a list, and what is not in it is
    refused:**

    | Change | Held to |
    |---|---|
    | invite a person | by e-mail, as `member` alone |
    | take back an invitation | one made as `member` |
    | make a team | one with no team above it |
    | rename a team | a team of the next row's kind; the card shows the old name and the new |
    | add a person to a team, take one out | a team that holds no role, stands in no project, has no seat and is named by no rule, by itself or by a team above it |

    - **What a switch of ADR-0393 lets a bot do to other bots is outside
      this list**, and goes by ADR-0393: a bot does not ask where the
      switch is on.
    - **An invitation is allowed**, which ADR-0123's floor refused. That
      floor kept a bot from an answer that admits somebody. An
      invitation by e-mail answers no link to anybody but the mailbox,
      and a person has read the address and pressed. One that answers a
      link is not on the list.
    - A person added to a team gains what was given to the team. The
      card says how many pages are shared with it, whether they will
      read its mail, and which bots and connections it was given. They
      are among the facts that are read again at the press.
    - Who gives such a team a right later is shown who is in it.
    - A body that holds a secret is refused.
14. **These are never put on the list**, but by a record that supersedes
    this decision:
    - rules of any kind: a role link, a permit, a guardrail and a trust
      policy;
    - making anyone an owner or an administrator, by a role or an
      invitation, handing the organization over and deleting it;
    - sign-ins, sessions and anything of a person's own account;
    - operators, clusters, app and instance keys, connections'
      credentials, and the right to operate for another;
    - whether a bot runs isolated, and which PC is allowed one that does
      not;
    - what widens the right of the bot, of its owner or of another bot
      of that owner, by a role, a team, a project or a rule.

### Later

15. **An organization's bot on a cluster comes later.** It is left out
    of the first step, because two things that hold on a PC do not hold
    there. On a PC one person talks with the bot and the hub knows the
    turn in hand. On a cluster every member may talk with it, one
    workspace and one memory serve them all, and the connector proves
    the bot and not the turn a call came from. Before it is opened,
    garam has to:
    - find the one turn itself, refuse with none or with two, and ask
      for the person who wrote it beside the bot;
    - run that turn where nothing of another person's turn is and
      nothing of it stays for another: a workspace for the turn, or for
      that person;
    - answer that person alone.
16. **From a task: later too.** Whoever asked for a task may not have
    written what it says. Before it is opened:
    - garam finds the one task the bot has in hand itself, and refuses
      with none or with two. A name the bot gives is only compared;
    - whoever asked for it, gave it, or changed its title, text or links
      or answered in it since the version last confirmed has to hold the
      right each request asks. The rows of garam-server ADR-0470 say who
      they are, and a row with no known writer counts as one who does
      not. Otherwise it stops until somebody who does confirms that
      version;
    - a task that began in a turn decision 4 refuses is not the owner's
      asking;
    - what was read and what is proposed is shown to the person asked
      alone. The others in the task are told that something waits, and
      no content or fact.
17. **A command line comes later.** A command the bot runs may do the
    same only by calling the hub for the turn in hand, under every
    decision here. It holds no token.
18. **Until its step is built each is refused**, and a bot that is asked
    says that the garam console does it.

## What guards it once it is read

**What an organization's document that a bot reads is guarded by today,
and nothing less.** What these tools answer comes from garam-server, so
it is outside content (ADR-0450 decision 9) and marks the turn. From
then on what the turn writes by a tool of the hub's bears the mark: a
message, a task, a page, a comment and what it remembers. The mark
passes on at each further send. What bears it does not wake another bot
with its own tools, such a turn makes no wait, and a turn that garam
started is not given what bears it. The mark holds back nothing the bot
sends in its owner's own turn. Each send is held to what the owner and
the organization allow that bot, as after a document. The answer is
quoted under `material`, as others' words are (ADR-0377). No mark or
rule of its own is made for it, so what is later made stricter for a
document is made so for this.

## The order of the work

| | Where | What | After |
|---|---|---|---|
| 1 | garam | the contract: the switch, beginning and ending a read, the two reads, the record's list | this ADR |
| 2 | garam-server | the same, its token and the record (its ADR-0471) | 1 |
| 3 | garam | the hub keeps with a message whether it was typed at this PC, and tells the marks of g apart | this ADR |
| 4 | garam | the two tools, decision 4's table, the choice between two of one name, the line in the chat, the switch | 1, 3, the drawing |
| 5 | garam-server | the record in the console | 2, the drawing |
| 6 | both | proposals, the press and decision 13's list | 2, 4, ADR-0475's order, a record and a security review |
| 7 | | a cluster's bot, a task, a command line | a record of its own each |

2 and 3 can be made at once. A test holds each row of decision 4's table
and each column of decision 6's. The first step has a security review of
2 to 4 together before it is released.

## What each earlier ADR keeps

| ADR | Changed | Stands |
|---|---|---|
| 0123 | 3, 4 and 6: no token of a bot's, from a command line or elsewhere, manages an organization by the bot's own policies; a read has its own token and a change a press | the rest, for what does not manage an organization; not built |
| 0476 | nothing: its decision 8 is settled here, and does not reach 0393 (its Errata) | all |
| 0393 | nothing | all |
| 0396 | nothing: contacts are found in any turn as before | all |
| 0450 | nothing: its mark is used as it is | all |

## Rejected alternatives

- **A hidden run that reads, with the answer shown to the owner alone.**
  Nothing would stay with the bot. But it could not go on from what was
  found, and the owner would write each name again.
- **Guards of its own, stricter than a document's.** Names, roles and
  teams are not more than what an organization's documents hold, and two
  measures for what a bot reads would each have gaps the other has not.
- **Rules and access records too.** They say more than the work needs,
  and the console shows them.
- **Whole lists, with the bot told to take what it needs.** More would
  stay with it than was asked for.
- **The bot choosing between two of one name.** It would guess, and a
  person can take another's name.
- **Opening the console's own reads to the bot's token.** They answer
  more columns than decision 6, and a column added for a screen would
  reach the bot.
- **A list of what may not be proposed, with the rest allowed.** Every
  new operation would be open until somebody thought of it.

## Consequences

- "Who is in the development team" is answered by the bot, and "put
  Jimin in it" becomes, in the second step, a card the owner presses.
- **The company of the bot's engine reads what the bot reads**, as it
  reads the chat.
- **What a bot was given is not taken back.** It stays with the bot as
  what it read in a document does. A right that is lost, or the switch
  turned off, stops the next read.
- **A name can be written to deceive a bot.** Quoting it as material
  makes that less likely and does not rule it out. It gains nobody a
  right: the reads are bounded by what the owner may read, and a change
  takes a press.
- **Which rows are needed is the bot's to judge.** garam holds how many
  and which columns.
- **garam takes the PC's word that the owner typed the message.** It
  checks the sign-in, the bot, the switch and the rights. A bot without
  isolation can act as the person at that PC, which is why decision 3
  keeps reads off one where the PC says so.
- A turn that first read its Inbox, a page or its memory at garam, or
  that found contacts, reads nothing here, since each gave it outside
  content. The tools say so, and that they come first in a turn. The
  owner writes again.
- A bot on Codex or opencode, or on a phone's words, has it not yet.

## Signs the decision was wrong

- A read is refused often for a turn that read something else first, or
  for words written on a phone.
- Owners turn the switch on and then ask the console all the same.
- Bots reach the 100 rows of a message in ordinary work.
- Columns are asked for the table faster than they are decided.
- Proposals lapse, or are pressed without being read.
