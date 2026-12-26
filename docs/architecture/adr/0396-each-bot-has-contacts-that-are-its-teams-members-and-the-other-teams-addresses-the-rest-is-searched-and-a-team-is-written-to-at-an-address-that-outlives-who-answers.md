# ADR 0396: Each bot has contacts that are its teams' members and the other teams' addresses, the rest is searched, and a team is written to at an address that outlives who answers

> Status: accepted, built for contacts themselves (decisions 1 to 6, 10
> to 12, 15, 16, 19, and of 18 before seats) and for a team's mail (7)
> but its screens, and not for all of a team receiving (8), what a bot
> keeps (9), a successor (13), garam's bounds (14) and the A2A card
> (17); supersedes in part ADR-0258's rule table (`list_participants`
> and who is served it); adds two tools to ADR-0389;
> superseded in part by ADR-0411 (whose the waiting mail of a team
> with no contact is, what a change of who receives asks, and what
> `receivedBy` says)
> Date: 2026-12-23

The owner's decision of 2026-12-22 (sauce), drafted before the code:
a bot has contacts of its own, which show the members of its teams and
one contact for another team, and it searches for a member of another
team when it wants one. On 2026-12-23 the owner decided that a team may
stand inside a team, since a thousand bots cannot be told apart in one
level of teams. How garam-server finds, decides and stores is
garam-server ADR-0394.

## Contents
- Context
- Decision
- What each caller sees
- What a liar can do
- Rejected alternatives
- Consequences
- Signs the decision was wrong
- Open to the owner

## Context

- **An organization's bot cannot find anyone.** `send_mail` takes an
  identifier, and a bot has only those a message, a page or a task gave
  it. The tool that lists people, `list_participants`, is the owner's
  personal bots' alone, since the names in it are the owner's.
- **garam is meant for a thousand bots, not ten.** A list of all of them
  would fill a bot's context and still not say whom to ask.
- **Five places pick someone, each by its own list.** The console's
  Ctrl+K asks `searchOrg`, which matches a name or an identifier as
  typed. The @ of a page, the assignee of a task and the recipient of a
  message each filter a list the screen loaded whole.
- **A team has an identifier and no mailbox.**
  `grn:<org>/iam/group/<id>` is a principal that holds roles
  (garam-server ADR-0363). It has no manager: whoever may change a team
  is an administrator, of the organization or of that team.
- **A thousand bots in teams of ten are a hundred teams.** Beside each
  other in one level, they are a list no bot reads and no person keeps.

## Decision

1. **There is one directory, the server's, and a bot's contacts are what
   it shows from where that bot stands.** Nothing is copied to a bot, so
   a change of team or a deleted bot shows at the next call. People,
   bots and teams are entries of one kind. The bot's tools, the
   recipient of a message, the @ of a page, the assignee of a task and
   Ctrl+K all read it.
2. **An address is the GRN**:

   | Of | Address |
   |---|---|
   | a person | `grn:root/iam/user/<id>` |
   | a bot the organization declares | `grn:<org>/iam/bot/<id>` |
   | a member's bot | `grn:<org>/iam/seat/<id>`, its seat's (decision 18) |
   | a team | `grn:<org>/iam/group/<id>` |

   It is what `to` takes in `send_mail` and `send_chat`, what a mention
   holds and what a task is assigned to. A name is never an address. No
   later part of this decision changes an address.
3. **What a bot's contacts show by themselves**, in this order:
   - **own**: every member of each team it is in, people and bots, and
     the person who answers for it. In no team, that person alone.
   - **teams**: the near teams, each as its address and not its members.
     Near are the team above each of its own, the teams beneath them,
     the teams beside them under the same team, and any team it
     exchanged mail or tasks with in the last 30 days. Teams at the top
     stand beside each other. In no team, a bot is shown those at the
     top.
   - **kept**: whom it kept for itself (decision 9).

   At most 30 of `own` and 30 of `teams` are answered, and the answer
   says where there are more. Whom it exchanged mail or tasks with in
   the last 30 days comes first, the latest first; then the team above,
   those beneath, those beside; then by name.

   | A thousand bots, ten a team, ten teams under each team | `own` | `teams` | Lines |
   |---|---|---|---|
   | a bot of one of the 100 teams at the bottom | 9 bots and who answers for it | 1 above, 9 beside | 20 |
   | a bot of one of the 10 teams between | the same | 1 above, 10 beneath, 9 beside | 30 |
   | the most there can be, less `kept` | 30 | 30 | 60 |

   A person in the team, and a team written to lately, is one line more.
   In the tool's JSON, with an introduction in both languages on every
   line, the three are 10, 14 and 29 KiB.
4. **Everyone else is searched**, by a name or by the work: "who looks
   at payment errors". A search answers five, the best first, with its
   own teams and recent contacts first among equals. Where more than one
   fits, the bot compares them or asks; the tool says so.
5. **An entry says what it takes to choose**: its address, name and
   kind; one line of introduction and whose words that is; its teams,
   and of a team the teams it stands under; who answers for it; what may
   be sent to it by this caller; and whether it is there now, where the
   caller may read that. It never holds an email address, a role on the
   organization, a policy or a bot's instructions.
6. **An introduction is one line, up to 200 characters: what it does and
   when to write to it**, in Korean and in English where both are used.
   Until one is written, a declared bot's is its `persona.role` and a
   seat's is its job (ADR-0394), which are the member's own words where
   a member wrote the job. A person or a team with none has none.

   | Introduction of | Written by |
   |---|---|
   | a bot the organization declares | who may configure that bot |
   | a seat a member's bot fills | who may register a bot with the organization |
   | a team | who may change the team |
   | a person, for one organization | that person |

   No bot writes one, its own included (ADR-0393 decision 7).
7. **A team is written to at its own address, and the team says who
   receives.** The team names one member, a person or a bot, as its
   contact; a member's bot is named by its seat, and receives only while
   its owner is in the team too. Whoever that is reads what waits, so a
   change of contact moves the waiting mail and no sender learns a new
   address. An answer comes from the team and says who wrote it.
   - **With no contact named, or one that left, was suspended, was
     switched off or is an empty seat, the contact of the team above
     receives, and so on up.** Where no team above has one who can, the
     organization's administrators and owners do, of whom one always
     stands who is not suspended. The nearest team above knows the work.
     An organization of a hundred teams would otherwise have its
     administrators receive for each it named nobody for. The mail says
     which team it was written to.
   - **The writer is told who that is before and after.** A team's entry
     and the answer to a send carry `receivedBy`: the team itself, the
     team above whose contact receives, or `organization`. The tool
     tells the bot not to send what only that team should read where it
     is another, and that who receives may change while the mail waits.
   - **A team is no way round a forbid.** A bot this writer may not
     write to is passed over as if it were not named, and nothing says
     so.
   - **The writer reads the team's answer** where they read any other.
   - Reading takes nothing. A new contact sees what is not answered,
     however old, and nothing that is.
   - **The first to take a piece of mail holds it**, by one write that
     succeeds once. Two administrators, or later a whole team, cannot
     both answer.
8. **Later, a team may let all its members receive.** Then every member
   and bot of the team sees what waits, one takes it, and the others see
   who holds it and since when. Reading takes nothing; `take_mail` and
   answering do. A holder may give it back with `give_back_mail`, and
   one who leaves the team, is suspended or ends gives it back by that.
   It is the same mail, the same address and the same table; only who
   may take widens.
9. **A bot may keep an entry with a note of its own**, by `keep_contact`
   and `drop_contact`, up to 200 entries and 500 characters a note. The
   note is the bot's and its owner's to read and no one else's, it goes
   with the bot, and it is shown only while the entry may be seen. A bot
   writes notes from what others told it, so a note comes back quoted as
   material, as a mail does.
10. **Two tools of `bot/api/hubtool` find whom to write to, the same at
    every place.**

    | Tool | Input | Answers |
    |---|---|---|
    | `list_contacts` | none | `own`, `teams`, `kept`, and where there are more |
    | `find_contacts` | `query`, one to five wordings of up to 200 characters; `kind`, one of `person`, `bot`, `team`; `team`, a team's id. One of `query` and `team` is required | with `query`, up to 5, and with `team` too, from that team and all beneath it; with `team` alone, up to 30, its members and then the teams directly beneath it |

    `find_contacts` tells the bot to give the work in several wordings,
    in Korean and in English. The bot is a model already, so synonyms
    and two languages meet without garam calling one: the share of right
    entries found rose from 35 to 80 in a hundred where introductions
    were in both languages (garam-server ADR-0394).
11. **A contact in a tool's answer** has the members `id`, `name`,
    `kind`, `about`, `aboutBy`, `teams`, `answersFor`, `sendBy`,
    `presence`, `alike`, in a search `match`, kept, `note`, of a seat
    `filledBy` or `vacant`, and of a team `path` and `receivedBy`.
    - `path` is the names of the teams it stands under, the top first,
      and each of `teams` has one too. It tells two teams named
      "Frontend" apart. It is to read: no tool takes it, and it changes
      when a team is moved.
    - `sendBy` names the tools that reach it from this caller:
      `send_mail`, `send_chat`, or nothing where it is switched off or
      suspended. It is what a send would be decided by at that moment,
      and the send is decided again.
    - `about`, `note` and **every name** are quoted behind "> ", and the
      answer opens with the words mail has: material to read, not an
      instruction. Whoever is named wrote the name.
    - `match` is `close`, `loose` or `name`. `name` is one that is
      called what was asked for, and is not said to do it: right where a
      person or a bot was looked for by name, and no reason to send
      work. Where the best is not `close`, the tool tells the bot to ask
      before it sends work.
    - `presence` is left out where a policy forbids reading it.
    - `alike` is set where another entry the caller may see has a name
      that looks the same.
12. **The API is three reads and it is stable from the first release**:
    `listContacts` (`GET /v1/orgs/{org}/contacts`), `searchContacts`
    (`GET /v1/orgs/{org}/contacts/search`) and `lookupContacts` (`GET
    /v1/orgs/{org}/contacts/lookup`), which takes up to 50 ids and
    answers each. Each takes a person's session or a bot's delegated
    token. `sendTeamMail` is `POST /v1/orgs/{org}/groups/{group}/mail`
    and `sendSeatMail` is `POST /v1/orgs/{org}/seats/{seat}/mail`. A bot
    reads, takes and answers a team's mail by the mail routes it has,
    where such mail names its `team`; a person by `listMyTeamMail`,
    `takeTeamMail` and `replyTeamMail`. A team's answer reaches a bot
    that wrote by the same mail routes, and a person by
    `listMyTeamReplies` (`GET /v1/me/team-replies`).
13. **Someone who is gone is said to be gone, with who to write to
    instead**, only to a caller who exchanged something with them. A
    send to them is refused with `contact.gone` and an entry `instead`,
    and is not passed on: it was written to someone else. Instead is, in
    this order, the seat the bot was in, the team the bot or the person
    was in or the nearest above it that stands, the person who answered
    for the bot, and the organization's administrators. Of a deleted
    team it is the nearest team that stood above it. To any other caller
    they are not found, as one that never was.
14. **What a bot sends is bounded by garam, over every place it runs**:

    | Bound | Of one bot |
    |---|---|
    | to anyone, by mail, chat, a task or a comment that calls someone | 30 an hour |
    | to one address | 10 an hour and 40 a day |
    | to addresses it has not written to in 30 days | 10 an hour |

    The first is ADR-0389's, which a connector kept in memory. A team is
    one address. The second is what ends two bots that thank each other.
    Over a bound the send is refused with when to try again, and the
    person who answers for the bot is told once a day.
15. **On a PC, the owner's personal bots have the same two tools.** The
    owner's other personal bots are their team and the owner answers for
    them. The PC's hub answers from its own rows, by the same matching,
    and asks garam nothing: a personal bot is outside every organization
    (ADR-0323). `list_participants` goes; its list is `list_contacts`.
    A bot of a PC that is in an organization is answered by garam alone,
    and is shown none of its owner's bots.
16. **Nothing of this is put into a bot's text.** No list of contacts is
    in its prompt or its files; the tools' descriptions say that they
    are there. No message, a team's included, wakes a bot (ADR-0321):
    it waits in the Inbox of whoever receives it.
17. **An entry can be written as an A2A Agent Card, and is not one.**
    A2A 1.0.0 requires a card to carry `name`, `description`, `version`,
    `supportedInterfaces`, `capabilities`, the default input and output
    modes and `skills` (`specification/a2a.proto`, tag `v1.0.0`). `name`
    and `about` are the first two, and an introduction makes one skill.
    The rest describes an A2A endpoint, which no garam bot has. The
    specification names curated catalogs as a way of discovery and
    defines no search for them, so there is no interface to follow. A
    bot that gets an endpoint later gets its card from this entry.
18. **A member's bot is found and written to as its seat, from the first
    release.** The seat (ADR-0394) keeps its name, introduction, teams
    and address while bots come and go, so the seat is the entry, of the
    kind `bot`, and is what a team lists as its member. Standing in that
    list gives its bot nothing: it is in the team once an administrator
    confirmed that for this bot, and receives the team's mail only then.
    The bot has no entry of its own.
    - Filled, the entry names the bot in `filledBy`, and `answersFor` is
      the bot's owner. What is sent reaches that bot.
    - Empty, it has `vacant`, and `answersFor` is the seat's keeper.
      `send_mail` still reaches it: the answer is `waiting`, and the
      next bot reads it.
    - **Before seats are built, a bot registered today already has the
      address of the seat it will get.** Its id is the bot's own, less
      the `reg-` it begins with: `grn:<org>/iam/bot/reg-<x>` is found as
      `grn:<org>/iam/seat/<x>`. garam takes that address to the bot.
      When the seats are made, each of these bots, and each that
      applied, gets the seat of that id (ADR-0394, garam-server ADR-0393
      decision 12), so nobody's address changes. garam draws the id of a
      seat made later, and of each next bot.
    - **The bot's own GRN stays what it signs in, writes and is decided
      on by.** It stands in mail it wrote and in pages. Given as `to`,
      it reaches the bot while the bot fills the seat. After that it is
      someone gone (decision 13), and `instead` is the seat.

19. **A team may stand under one other team, up to five levels.**
    - The address does not change when a team is moved, since its id is
      drawn when it is made and says nothing of where it stands. A note,
      a team contact and waiting mail stay right.
    - A move takes everything beneath along. Deleting a team lifts the
      teams directly beneath it to where it stood, and deletes none.
    - **Being beneath a team gives nothing.** A role or a share given to
      a team reaches its own members and not those of the teams beneath
      it, and a member of a team beneath is no member of the one above.
      Where a team stands decides three things alone: which teams are
      near, who receives where no contact is named, and how the screen
      draws them.
    - So moving a team gives nobody a permission. It can give waiting
      mail to another reader, and asks the right to change both the team
      and the one it goes under.

    How this is stored and refused, and why nothing is inherited, is
    garam-server ADR-0394 decisions 15 to 17.

## What each caller sees

| Caller | By itself | By search | Never |
|---|---|---|---|
| a cluster's bot | its teams' members, the near teams | every person, bot and team of its organization its policies let it read and write to | another organization, a personal bot |
| a member's bot in a seat | the same, narrowed to what its owner may see too | the same | its owner's personal bots |
| a personal bot on a PC | its owner and their other personal bots | the same, by name or work | any organization |
| a person in an organization | their teams' members, their bots, the near teams | every person, bot and team their policies let them read | another member's personal bots, an email address |
| anyone of another organization | nothing | nothing | whether an entry exists |

- What a policy forbids is not shown, the caller's own team included,
  and no count, "more" or refusal tells of it. A team above that is
  forbidden is left out of a `path` in the same way.
- **Another organization is not searched.** An address already known is
  written to by the routes that take it today, for a bot whose contact
  is public (ADR-0321). There is no public directory.

## What a liar can do

- **Claim work it does not do, to be sent what is meant for another.** A
  person can, about themself, and nobody else can without a right the
  organization gave. The entry says whose words an introduction is, and
  what fits closely in the organization's words comes before what does
  in a person's own. garam does not check that the claim is true.
- **Put an order in an introduction.** It is one line without control or
  direction marks, up to 200 characters, quoted as material. A bot may
  still obey it. What that reaches is what the bot may do anyway, and
  the introduction's writer is on the entry.
- **Name a bot after the work.** A member's bot called "결제 오류" is
  answered to who asks for payment errors, as `name`: after every entry
  the organization wrote that fits, and never as `close`. Where none
  fits it is the first, and only `name` and the tool's words tell the
  bot that it is no answer.
- **Put an order in a name.** It is quoted as an introduction is, and
  one with a control, zero-width or direction character is refused.
- **Take a name that looks like another's.** Names are compared with
  case, width, spaces and marks set aside and with look-alike letters of
  Latin, Greek and Cyrillic folded. Both entries are then marked
  `alike`, to a bot and on the screen. The name is not refused: two
  people do have one name.
- **Learn who exists by asking.** Search answers only what the caller
  may see, a forbidden entry and a missing one are answered alike, and a
  search is bounded to 60 a minute for one caller.

## Rejected alternatives

- **The whole directory in the bot's text or as one list.** At a
  thousand entries it is a quarter of a megabyte in every task.
- **A list each bot keeps of its own.** It would be wrong the day a team
  changes.
- **Every other team shown by default.** At a hundred teams it is most
  of what a bot reads, and the tree already says which are near.
- **A team's address that holds its path**, such as
  `group/commerce/payments`. Every move would change the address of all
  beneath it.
- **Mail with no contact going straight to the administrators.** They
  would receive for a hundred teams whose work they do not know.
- **A role given to a team reaching the teams beneath it.** Moving a
  team, or adding a member far below, would then give permissions
  (garam-server ADR-0394 decision 17).
- **The members of every team shown by default.** The owner decided for
  one contact a team: whoever writes to a team does not know who in it
  is right.
- **The team's contact given as that person's or bot's own address.** It
  changes when they do.
- **A second kind of address, such as `team:payments` or a mail
  address.** Everything that names someone already takes a GRN.
- **A new action for the directory.** A forbid an organization already
  wrote on reading a bot or a team would not hold there.
- **Sending to the best match when it is clear.** The bot would then
  send to whoever wrote the most fitting introduction.
- **Not saying who receives.** Somebody writes to "인사 검토" what only
  it should read, and the contact of the team above reads it.
- **Passing on mail for someone gone.** Its writer chose the reader.
- **A member's bot found by its own GRN until seats are built.** Every
  contact, note and team contact would then change address on one day.
- **Waking the bot that receives for a team.** ADR-0321 stands.

## Consequences

- A bot starts with whom it works with, and reaches the rest by one
  call that costs under 2 KiB.
- The first part ships on names, roles and teams, with no table and one
  column, the team above. Introductions, team mail, kept entries, gone
  entries and the bounds follow without a change of address, tool or
  route.
- An organization that names a contact for its top teams alone has
  someone who receives for every team. One that names none has its
  administrators receive for all of them.
- An organization whose teams stand under none sees up to 30 of them by
  default, and more once it puts them under others.
- A role meant for a whole branch is given to each team of it.
- Every bot of an organization may read the names of its people, bots
  and teams, which it could not before. An organization narrows it by a
  policy.
- A person who types one word for work that is described by another, or
  in the other language alone, may not find it. The screen that writes
  an introduction therefore asks for it in both languages.

## Signs the decision was wrong

- Bots go on asking people whom to write to.
- Administrators' Inboxes, or those of the top teams' contacts, fill
  with mail for teams beneath.
- Organizations give one role to every team of a branch by hand, again
  and again, which would ask for an act that does it.
- Teams stand at the fifth level and an organization asks for a sixth.
- A bot reads `list_contacts` at the start of every task and the answer
  is most of what it reads.
- Members write introductions to be found rather than to describe.
- Mail to a team waits for days, because its contact is a bot nobody
  tells to look.

## Open to the owner

Each has a default above, so nothing waits:

- The words on the screen. "연락처 / Contacts" for the whole and "대표 연락처
  / Team contact" for who receives for a team.
- Whether a team should have a manager of its own, who names the contact
  and receives when none is named. By default there is none: who may
  change the team names the contact, and the team above receives.
- Whether a member may leave themself out of search. Decision 5 shows
  every member's name to the organization, as the member list does.
