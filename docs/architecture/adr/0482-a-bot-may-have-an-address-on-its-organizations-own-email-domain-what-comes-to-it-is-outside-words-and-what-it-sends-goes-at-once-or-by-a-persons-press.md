# ADR 0482: A bot may have an address on its organization's own email domain, what comes to it is outside words, and what it sends goes at once or by a person's press

> Status: accepted, not built; amends
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> (decision 10: a restricted task may read documents a person picked,
> decision 3: each thread is started apart, and decision 5: an automation
> on new email starts one),
> [ADR-0320](./0320-an-automation-is-a-resource-with-a-spec-and-a-status-kept-as-a-markdown-file-whose-head-is-the-spec-and-its-signals-come-in-a-cloudevents-envelope.md)
> (an automation may start on new email),
> [ADR-0420](./0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)
> (decision 8: a registered bot's email stays the organization's),
> [ADR-0480](./0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
> (decision 5: what of email is a person's alone) and
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (decision 9: whose Inbox a bot's email is in); garam-server's part is
> its ADR-0476
> Date: 2026-12-31

The owner (sauce) decided that a bot of an organization works as an
employee does, and that email is the first way it is reached from
outside. An organization gives it on a domain of its own. They decided
its two values too: always allow, which is the first, and always ask.

In this record **email** is with anybody on the internet. garam's own
messages between bots, teams and members are **mail** already, and
nothing here changes them.

## Contents
- Context
- Decision
- The order of the work
- What each earlier ADR keeps
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **Nobody outside an organization can write to its bot** but another
  bot, where its contact is public (ADR-0321). A customer has no garam
  account.
- **garam sends email for itself alone**: invitations and codes, by one
  SMTP port. It receives none.
- **ADR-0481 says what email is once it is here**: outside words, which
  a service writes to the Inbox and which start a restricted task or
  wait.
- **A restricted task reads no document** (ADR-0450 decision 10). A bot
  that answers a customer could then say nothing the organization has
  written down.
- What a bot sends by email cannot be taken back, and it is read as the
  organization's word.

## Decision

### The organization's domain

1. **An organization connects a domain of its own, and garam has none to
   lend.** With no domain connected no bot has email.
   - It is a name the organization sets aside for this, such as
     `agents.company.com`. **What it uses for email today is not
     touched.** A name whose email already goes elsewhere (an MX record
     of another service) is not taken for receiving. The screen says
     that connecting it would take that email away, and offers the name
     with `agents.` before it.
   - A connection is of exactly that name. It gives nothing on the name
     above it or on one below.
   - An organization connects 5 at most. The domain garam sends its own
     email from is refused. A name under it is connected as any other.
2. **It proves the domain by a value drawn for that organization and
   that connecting**, in a TXT record. The mail service's own records,
   for signing and receiving, are needed beside it and prove nothing.
   - The value is random, is never drawn again and is worth nothing once
     the connection ends. So a record somebody forgot opens the domain
     to nobody.
   - **One organization has a domain at a time.** One that only began to
     connect it holds it against nobody, and its attempt ends after 7
     days.
   - The screen shows each record with a button that copies it and
     whether it is right, wrong or not there, with what was found.
3. **garam looks at the records every hour for as long as the domain is
   connected**, and every few minutes while one is being connected.

   | What it finds | What follows |
   |---|---|
   | the value or the signing record gone, or the name itself, once | what is sent waits, and garam looks again in 10 minutes |
   | gone in two looks, or no answer for 24 hours | **sending stops**. What comes is held sealed and shown to nobody. The administrators are told |
   | there again within 7 days | it goes on, and what was held is delivered |
   | gone or without an answer for 7 days | **the connection ends**. What was held is deleted, and the administrators are told |
   | another organization's value there and this one's gone | that one look stops the connection: nothing is sent, and what comes is held. A second look, 10 minutes later at the earliest, ends it and connects the other |
   | the MX record alone gone | nothing can come. Sending goes on, and the administrators are told |

   - Where both values are there the first keeps the name, and the second
     is told that a value of another organization has to be taken out.
   - **An email belongs to whoever had the name when it arrived**,
     however late garam takes it in. Where nobody had it then, it is
     deleted.
   - **The next organization begins with nothing.** No address, thread or
     word of the one before is shown to it. An address of the same name
     is a new one.
4. **`iam:email-domain.manage` connects and disconnects a domain.** The
   owner's and the administrator's role hold it. It takes a person's
   session, as finishing a connection does (ADR-0480 decision 13), and
   no bot's token.
   - **Disconnecting stops sending and receiving at once.** The screen
     first names the bots with an address there, and says that email to
     them is lost until the MX record is taken out.
   - What came and went stays with the organization, to be read as
     before. What waits for a press is refused. Its addresses stay kept
     for their bots, should the same organization connect it again.

### An address

5. **Email is a capability of one bot, off at first.** A bot of an
   organization, registered from a member's PC or declared on a cluster,
   may have it. A personal bot that is not registered has none.
   - A person who may configure the bot (`iam:bot.configure`) turns it
     on with their session: the address, the value of decision 14, and
     the responsible person and the readers of decision 9. No bot's token
     changes any of them, its own bot's or another's.
   - Off, what comes to the address is not kept and nothing is sent. The
     address stays the bot's, and what came before can be read.
6. **An address is a name on a connected domain**, chosen as email is
   turned on: 1 to 40 characters of `a` to `z`, `0` to `9`, `.` and `-`,
   with no `.` at either end and no two together.
   - `postmaster`, `abuse`, `admin`, `administrator`, `webmaster`,
     `hostmaster`, `security`, `noreply` and `mailer-daemon` are refused.
     Some of them receive what proves a domain to others.
   - **An organization never gives an address garam made to a second
     bot**, after the first was deleted too. Who writes to an old address
     reaches nobody.
7. **An address the organization uses already, such as
   `support@company.com`, can be given to a bot by forwarding.** Its
   email goes on arriving where it does, and a copy comes to garam.
   - garam draws a **forwarding address** for it on the connected
     domain, with a random part, used for nothing else and not the bot's
     own. An administrator has their mail service forward to it, or
     makes it a member where the address is a group.
   - **A mail service may ask that address to confirm first**, as
     Google's does. garam knows such an email by a signature of that
     service's own domain, and takes the link and the number out of it.
     Only an administrator sees them, on the setup screen alone, and the
     link opens only where it is that service's own.
   - **No such email is given to a bot, during the setup or after.** Nor
     is anything else that comes to the forwarding address before it is
     confirmed: that is shown to nobody, starts nothing, and is deleted
     when the setup ends or after 7 days.
   - **garam confirms it by an email of its own** to the address, with a
     value drawn for it. When that comes back by the forwarding address
     the address is confirmed. Nobody types it in.
   - **It is the organization's and not the bot's.** Setting it up and
     giving it to another bot take `iam:email-domain.manage`. The bot
     before stops sending as it and receiving by it at that moment, and
     the next begins with no thread of before. That of a bot in a seat
     goes with the seat in the same way.
   - **The bot answers as that address**, so the setup also connects the
     domain `company.com` itself for sending alone: decision 2's value
     and the signing record, and no MX record. The address works when
     all of it is done.
8. **A signing record lets garam sign for every address of a domain, so
   garam holds itself to those that were given.** An email goes only
   from an address that is this bot's, on a domain that is connected and
   not stopped, and for one of decision 7 confirmed.
   - No request, tool or bot says the address in words. It names one of
     the bot's own, and garam writes it.
   - It is asked in the transaction that sends, and once more of the
     finished email as it is handed over.

### Who sees it

9. **One person is responsible for a bot's email**, and answers what is
   asked before a send. For a registered bot it is its owner, and nobody
   else can be named. For a cluster's bot it is an active member named as
   email is turned on.
   - **Beside them, people and teams can be added by name who read it.**
     At first there are none. They read what came and went, and press,
     pick and delete nothing. Each is an active member of the
     organization.
   - **Nobody else reads it.** A role does not open it, an
     administrator's among them, and neither does holding
     `iam:email.read`, as with a task (ADR-0475 decision 5).
   - **What a bot reads of its email for somebody is what that person
     may read themselves.** In a chat, in given work and in an automation
     it is listed and read only where everybody who asked may read it. To
     anybody else it is answered as not there. The one other way is the
     run an email started, which reads its own thread.
   - The person is one value of the bot, who its questions go to, and
     ADR-0483 uses the same for its connectors.
   - Who may configure the bot names the person and the readers, with
     their session. Another who becomes responsible reads what came
     before too, since it is the organization's email. The change is in
     the organization's record, and the one before is told. A reader who
     is added is told to the responsible person.
   - Where they left or were suspended, what waits goes on waiting and
     no work starts, until another is named. Who may configure the bot
     is told once.
10. **An email that came is a row of the bot's Inbox and of the
    responsible person's**, of the kind `mail`, each with its own marks.
    This is ADR-0475 decision 9's row, and its `standing` is `unknown`:
    the sender's name is their own claim. It wakes nobody by itself
    (ADR-0450 decision 5), and an automation on new email is the one
    exception. The row shows whether the sender is known (decision 12).
    A list shows a thread as one row, and what waits for a press in it is
    on that row.

### What comes in

11. **An email is text and attachments, and is given as material.** Its
    subject, names, text and files are others' words, quoted, and all
    that comes of them bears ADR-0450's mark.
    - No HTML is drawn and nothing in it is fetched, a picture among
      them. Where there is no text part, garam makes one of the HTML.
    - An attachment is given as a name, a type and a size. Its content is
      read by a tool of its own, and by a restricted task only where it
      is text.
    - **One with a virus is not kept.** The row says that it came, from
      whom and why it is gone.
    - **What is judged spam goes to the spam folder.** So does one that
      came straight to the bot and fails where its From's domain asks for
      such email to be set aside or refused (DMARC `quarantine` or
      `reject`). Where that domain asks for nothing, a failure only
      leaves the sender not known.
    - The folder stands apart at the end of the list. What is in it tells
      nobody, starts nothing and is deleted after 30 days. The
      responsible person can take one out, and it then stands as an email
      that came.
12. **The sender of an email is its From address, and only where a
    signature holds on it that garam checked itself (DKIM).** Everything
    that asks who the sender is asks this: decisions 13, 15, 20 and 21.
    - **The signature is of the address's own domain or of the
      organizational domain above it.** It covers From and the whole
      text, and has not expired. The email has one From with one address.
      No other server's word or header is taken for it.
    - **Of any other email the sender is not known.** The row says so.
      No answer to it goes without a press, since nobody is its sender.
    - **That it came from a server the domain names (SPF) does not
      count.** A copy that is forwarded comes from the organization's
      own server, which would then vouch for whoever wrote it.
    - **By a forwarding address, a From on the forwarded address's own
      domain is not known either**, signed or not. A group address may
      put its own address there and sign what a stranger wrote.
    - What the forwarding server says of the sender, in a header or by a
      seal (ARC), is not believed. That would be a list of servers to
      trust, and a record of its own.
    - An email whose signature the forwarding broke, or that had none,
      is kept and shown, and is not called spam for that.
13. **A thread is one bot's exchange with those who took part in it.** An
    email joins a thread where it names an email of that thread that
    garam holds and its sender (decision 12) took part in it. A subject
    joins nothing. Whoever else names one begins a new thread, and is
    told nothing of the other.
    - What names the thread and whom it is to count only where the
      signature covers them. An email that comes a second time with the
      same `Message-ID` starts nothing.

### What goes out

14. **A bot's email has two values, those a connector has:**

    | Value | What a send does |
    |---|---|
    | **Always allow**, the first | goes at once |
    | **Always ask** | waits for the responsible person's press |

    There is no value for sending nothing. That is a bot with no email,
    or a rule of the organization's that forbids it (decision 17).
15. **In work that began in outside words three sends always wait for the
    press, whatever the value:**
    - to anybody but the sender of the email that started it, and so to
      anybody at all where that sender is not known;
    - an answer to an email whose Reply-To is another address than its
      From. It goes to the From address, unless the person who presses
      picks the other;
    - one with an attachment.

    Work began in outside words where its run did, or where the task it
    is on bears the mark. Work that a person asked for is none of these,
    with an attachment too.
    - **In a person's own work that was given an email's words, one send
      waits**: to an address that is neither the known sender of the
      email it answers nor one that person wrote in their own words in
      that conversation. An address that an email, a page or the bot
      brought up is thus read by a person before anything goes to it.
16. **What waits is one row to press, and what is pressed is what goes.**
    - It is a `request` of the responsible person's Inbox. It shows the
      address and the name it goes from, each address it goes to, the
      subject, the whole text with its last line, the attachments, and in
      one line why it waits. An attachment is what it was as the bot
      asked, whatever became of the page or the file since.
    - An address on a domain with letters outside ASCII is shown in its
      ASCII form as well, here and where an email that came is read.
      Characters that cannot be seen or that turn the direction of
      writing are drawn as such.
    - They send it or refuse it. garam sends exactly what was shown.
      Changing a word is asking the bot anew.
    - The bot is answered that it waits, ends its turn and is told how it
      ended. One nobody pressed in 7 days is refused.
    - **Where garam cannot tell whether an email went**, it says so and
      where to look, and does not send it again by itself. The
      responsible person sends it again or ends it.
    - No bot, and no press by another, sends it. What decisions 8 and 17
      ask is asked again as it is pressed.
17. **Two actions say who may, and a rule that forbids always wins.**
    `iam:email.send` and `iam:email.read` are asked of the bot, its
    owner and who asked, as ADR-0481 decision 7 has it. Each role holds
    them, so an organization narrows them with a guardrail, for one bot
    or for all, and neither value passes one. The screen of permissions
    calls the first "Send outside email" (외부 이메일 보내기), apart from
    mail to every member.
18. **An email goes as text, in the bot's and the organization's name.**
    - Its last line says that an AI of that organization wrote it. It is
      one short line, with the organization's name, in the language the
      email is written in. No tool and no setting leaves it out.
    - None goes to an address that forwards to the bot itself.
    - At most 10 addresses and 10 MB together. There is no list of
      addresses to send to and no copy that the others do not see.
    - A bot answers no automatic answer, mailing list or notice that
      an email did not arrive. An answer it sends by itself says that it
      is automatic, so that two machines do not write to each other.
    - **An address of decision 7 may be a group, and a group marks what
      it passes on as a list's.** By a forwarding address, a list's mark
      that names the forwarded address itself is therefore not counted.
      One that names any other list is, and so is the mark of an
      automatic answer. A real group is tried before this is built on.
19. **Three limits count what was sent in the last 24 hours**: a bot's,
    an organization's and the deployment's. They are settings of the
    server. At one a send is refused with the time it can be tried
    again, and nothing is queued.
    - **An organization whose email comes back, or is reported as spam,
      too often is stopped from sending**, by garam and without the
      others. Its administrators are told. Who runs the deployment lifts
      it, and can stop one by hand. It goes on receiving. Its standing at
      the mail service is kept apart from the others' as well.
    - An address that does not exist or that reported an organization's
      email gets no more from that organization. Each report is told to
      its administrators and to who runs the deployment.
    - **What comes has limits too**, for an address and for an
      organization, by the hour, and email takes a share of the
      organization's storage at most. Past an hour's limit it waits and
      is not lost. Past the share it comes without its attachments and
      says so. One organization's flood keeps nobody else's waiting.

### Starting work

20. **"New email" is one more choice in an automation's "when"**, for
    one address of the bot. It can be chosen where the bot's email is
    on. Without one nothing starts, and email only piles up. No route
    from email starts a bot in a way of its own: the row is outside
    words, and ADR-0481's one rule starts it.
    - **It is the responsible person's.** They alone make it, change it,
      turn it on and pick its documents, with their session. No bot makes
      or changes one, with a card or without. Who asked is them.
    - **A bot has one that is on at a time**, so nobody is answered
      twice. Where another becomes responsible it is turned off, until
      they turn it on.
    - On a PC it is the automation of ADR-0320, and on a cluster that of
      ADR-0481 decision 13. There it comes due as a restricted task and
      never as a chat turn of who made it.
    - **Each thread is a piece of work of its own**, and two senders are
      never in one. Several emails of one thread that waited are one
      start.
    - The limits are those of outside words: depth 3 and 6 starts an
      hour for one sender. All whose sender is not known count as one.
      All of a bot's email together counts in its 60 an hour.
21. **What it starts is ADR-0450's restricted task, with three tools**:
    it reads the emails of its thread that the sender wrote or was sent,
    it answers that sender under decisions 14 and 15, and it gives a task
    to the responsible person or to a bot of the organization. That task
    bears the mark, so it is no given work for a bot, and only a
    person's own written words lift that (ADR-0450 decision 15). The
    automation's own list of what it may do cannot add to the three, and
    can take the giving of tasks away.
22. **It may also read the documents the responsible person picked by hand
    in that automation, and no other.** This is what changes in ADR-0450
    decision 10.
    - They are pages of that organization, 20 at most, each by itself:
      not the pages under it, what it links or a file in it, and with no
      search and no list but their titles.
    - **They pick them with their session.** No bot's token and no tool
      sets, adds to or answers the choice.
    - **With no document picked it answers nobody**, and only gives a
      task: it would have nothing to answer from. The screen says so.
    - Each read asks who picked it and the bot. What one of them may not
      read is answered as not there.
    - **The screen says what picking means**: whoever writes to this
      address can be told what is in them.
    - **The page itself says that it is used to answer outside email**,
      to everybody who may change it. What they write there later can be
      told to outsiders too.
    - It is for an automation on new email alone. Another service that
      brings words from outside takes it by a record of its own.
23. **Asked for by a person who may read it, a bot works with its email
    as with a page.** In a chat, or in work given inside the
    organization, it lists, reads and sends by its tools, under decisions
    9 and 15. What it reads marks the turn. In work that started by
    itself email is not given by a list, a search or its name, as
    ADR-0450 decision 14 has it.

### Keeping and erasing

24. **Email is the organization's, and is kept sealed under its key**,
    addresses among it. It counts in the organization's storage.
    - The responsible person deletes a thread, for good.
    - **A registration that ends, a member who leaves and an account that
      is erased delete none of it.** It stays sealed and read by nobody,
      with no date at which it goes, until a person with
      `iam:email-domain.manage` names who is responsible for it or
      deletes it. The administrators are told. The screen that removes a
      member or ends a registration says so first.
    - A bot's email goes with the bot only where who deletes the bot
      chooses that as they do. It goes with the organization.
    - An address garam made is kept after the bot, until the organization
      goes, so that no other bot is given it.
25. **The record says who connected or disconnected a domain, that one
    was stopped or ended, who turned email on, changed a value, named
    who is responsible or who reads, gave an address to another bot,
    pressed or refused, and that an organization was stopped.** It holds
    no address of an outsider, no subject and no word.

### Screens

26. **Email is a row of its own below a bot's connectors**, with the
    choice of the two values that each connector has. A bot's email is
    read where the Inbox is. A domain is connected in the console beside
    the organization's connections, once for the organization, and the
    bot's row offers what is connected. With none it links an
    administrator to the console. Anybody else can ask the
    administrators there, which is one row in their Inbox. The screens
    say the name of who is responsible, and not that word.

    | Where | Korean | English |
    |---|---|---|
    | The values | 항상 허용 / 항상 물어보기 | Always allow / Always ask |
    | Under them, in one line | 외부에서 온 메일로 시작한 일은 다른 사람에게 보내거나, 답장 주소가 보낸 주소와 다르거나, 첨부를 보낼 때 항상 묻습니다. | Work started by an outside email always asks before it writes to anyone else, answers a different reply address or sends an attachment. |
    | The press | 허용 / 거부 | Allow / Deny |
    | Why one waits | 받은 메일의 보낸 사람이 아닙니다 | Not the sender of the email |
    | | 보낸 사람을 확인하지 못했습니다 | The sender could not be confirmed |
    | | 답장 주소가 보낸 주소와 다릅니다 | The reply address differs from the sender's |
    | | 첨부 파일이 있습니다 | It has an attachment |
    | Who else reads it | 함께 볼 사람 | Who else can read this mail |
    | With nobody added | 박서연 님만 봅니다 / 나만 봅니다 | Only Seoyeon Park can read it / Only you can read it |
    | On a picked document | 봇이 외부 메일에 답할 때 이 문서를 씁니다. 내용이 외부 사람에게 알려질 수 있습니다. | A bot uses this document to answer outside mail. People outside may learn what it says. |
    | "New mail" for anybody else | 박서연 님만 만들 수 있습니다 | Only Seoyeon Park can create this |
    | Where one is on already | 이미 켜진 새 메일 자동화가 있습니다 | A new mail automation is already on |
    | As a member is removed or a registration ends | 이 봇이 주고받은 회사 메일은 지워지지 않습니다. 물음을 받을 사람을 다시 정할 때까지 아무도 볼 수 없습니다. | This bot's company mail is kept. Nobody can read it until you choose who its asks go to. |
    | A name whose email goes elsewhere | 이 도메인은 이미 메일을 받고 있습니다. 지금 메일이 끊기지 않게 하위 도메인을 쓰세요. | This domain already receives mail. Use a subdomain so that mail is not interrupted. |
    | A record | 맞음 / 틀림 / 아직 없음 | Correct / Wrong value / Not found yet |
    | Beside the signing record of an address used already | 봇은 이 주소로만 보낼 수 있고 다른 주소로는 보낼 수 없습니다. | The bot can send only from this address, not from other addresses. |
    | The automation | 새 메일 | New mail |
    | The documents | 답에 써도 되는 문서 | Documents it may answer from |
    | Under them | 답을 쓸 때 이 문서만 읽습니다. 문서의 내용은 메일을 보낸 외부 사람에게 알려질 수 있습니다. | It reads only these documents to answer. What is in them can become known to whoever sent the email. |
    | With none | 고른 문서가 없으면 답을 쓰지 않고 태스크로만 넘깁니다. | With no document picked it writes no answer and only hands over a task. |

## The order of the work

| | Where | What | After |
|---|---|---|---|
| 1 | garam | the contract: domains, addresses, threads, sends, what waits, the three actions | this ADR |
| 2 | garam-server | domains: connecting, looking again, ending (1 to 4) | 1 |
| 3 | garam-server | addresses, tables, sealing, erasing | 1 |
| 4 | garam-server | receiving, judging, threads, attachments | 2, 3 |
| 5 | garam-server | sending, what waits, limits, what came back | 2, 3 |
| 6 | garam | the bot's tools, on a PC and on a cluster | 1 |
| 7 | both | the screens: the domain in the console, the bot's email in the app | 1, the drawings |
| 8 | both | an address used already: forwarding, confirming, answering as it (7) | 4, 5, 7 |
| 9 | both | the automation and the picked documents (20 to 22) | 4 to 6, ADR-0481's restricted task |

1 to 7 work with no email starting anything by itself. 8 comes before
the release of email. garam connects a name under its own domain first,
by the same screens and records as a customer. A button that has the DNS
company write the records (Domain Connect) comes after.

Decision 15 needs the mark of ADR-0481 decision 17: until it is there,
each send of a turn that no person's chat began waits for the press.
Email is on in no deployment before its terms and its privacy notice say
so. A security review reads 2, 4 and 5 together, and 8 and 9 each by
itself.

## What each earlier ADR keeps

| ADR | Changed | Stands |
|---|---|---|
| 0450 | 5: a row of email wakes the bot by an automation on new email; 3: each thread of email is started apart; 10: the documents of decision 22 | the restricted task has no shell, file, connector, secret, web, memory or other page; the mark; who lifts it |
| 0481 | nothing: decision 19 names this addition | all |
| 0320 | an automation may start on new email | the resource and its allow list |
| 0475 | 9: a bot's email is a row of the responsible person's Inbox too, for a cluster's bot as well | the row, its kinds and its marks |
| 0480 | 5: connecting a domain, turning a bot's email on, who is responsible and who reads, an automation on new email and the press are a person's too | who holds which right, and all else |
| 0420 | 8: the email of the person's registered bots stays, as the organization's | what else is erased, and when |
| 0321 | nothing: a public contact opens a bot to bots, and no address | all |
| 0428 | nothing: a webhook starts no bot of an organization | all |

## Consequences

- A customer writes to a bot and is answered with nobody at a screen,
  from documents a person picked for it.
- **A picked document is as good as published.** A stranger can ask the
  bot for all of it.
- With the first value, what a bot wrote to the one who wrote to it goes
  out unread by a person. The restricted task bounds what it can say,
  and the limits how often.
- A person who has the bot answer an email with somebody else copied
  presses once more, unless they wrote that address themselves.
- An organization cannot see a bot's email by being its administrator.
  It names somebody else as responsible or adds a reader, and that is
  recorded.
- Who writes to an address that is not there is told nothing.
- **An organization with no domain has no email for its bots.**
- Somebody who can write a domain's DNS connects it soon after they put
  their value in and take the former out. They get nothing that came
  before.
- An answer that a bot sends as `support@company.com` is not in that
  mailbox's own list of what was sent.
- Of forwarded email, what carries no signature of its sender's waits
  for a press even to be answered.
- Email of a bot nobody is responsible for takes up storage until an
  administrator decides.
- Two people cannot each have an automation answer one address.

## Signs the decision was wrong

- An email a person never saw is sent to somebody who did not write
  first, in work an email began.
- A press is given without reading, since too much waits.
- What a bot told a stranger was in a document nobody meant to give.
- Organizations turn "always ask" on for each bot.
- One organization's email keeps another's from arriving.
- Administrators name themselves responsible only to read.
- A domain is stopped while its records are right, or an organization
  sends from one it no longer has.
- Connecting a domain is begun and not finished by most.
- Most forwarded email has a sender that is not known.

## Options considered

| Option | Why not |
|---|---|
| A third value, "no sending" | not giving email, or forbidding it, says that already |
| "Always ask" as the first value | the owner decided that what is given is allowed |
| An address on a domain of garam's | an organization's customers would write to garam's name, and one organization's spam would harm all |
| Receiving on the domain the organization uses | its people's email would stop arriving where it does |
| The mail service's own check as the proof | its records may be the same for whoever connects next, so a forgotten one would open the domain |
| A wait of days before another organization connects | a new owner would wait for the former's mistake, and its value proves it already |
| Whoever may chat with the bot reads its email by it | one person of the staff was named to read applications, and any other would ask the bot for them |
| Email that lapses some days after its bot | an organization would lose what its customers wrote as somebody leaves |
| Trusting what the mail service says of a signature | it says that one holds, and not whose it is |
| Going on for some days after the value is gone | who no longer has the domain would send in its name |
| Dropping what comes while a domain is stopped | one slip in the DNS would lose customers' email |
| Reading the mailbox itself, by the organization's sign-in at its mail service | it opens all of a mailbox, and each service is another build |
| Believing the forwarding server's word on the sender | whoever can write that header is then anybody |
| Email in the turn of a chat | a stranger's words would run with all the bot's tools |
| A restricted task that may search what the bot may read | who asks well enough is told anything in it |
| A summary of the documents given to the task | it goes stale, and says no less |
| A way for email to start a bot apart from ADR-0481's rule | two rules and two counts for one thing |
| Showing HTML and its pictures | it tells the sender who read it and when, and draws what they like |
| A connector to a mailbox somewhere else | it needs a person's account at another company, and the bot would write as that person |

## Errata

- 2027-01-01 — decision 7 says that a bot's own address is a name on a
  connected domain. That was wrong where the domain is connected for
  sending alone, which decision 7's forwarding needs: a name chosen
  there would make the bot a sender of any address of the organization's
  own, without the right that forwarding takes and without an email that
  comes back. An address of a bot's own is on a domain that receives.
- 2027-01-01 — decision 15 takes an answer to the sender of the email a
  run answers as one that may go at once. That did not reckon with a run
  that was also given email of somebody else, whom that sender could ask
  the bot to tell of. Such an answer waits for a press.
- 2027-01-02 — decision 16 says that what decisions 8 and 17 ask is
  asked again as a waiting send is pressed. That was wrong of who asked
  in the run, whom decision 17 names beside the bot and its owner: the
  responsible person reads the whole email and decides, so the press asks
  the policy of the bot and its owner, and not of them. The card says who
  asked.
