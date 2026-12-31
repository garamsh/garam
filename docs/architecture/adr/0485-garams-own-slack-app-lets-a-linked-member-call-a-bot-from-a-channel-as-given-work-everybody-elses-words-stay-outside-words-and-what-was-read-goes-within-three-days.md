# ADR 0485: garam's own Slack app lets a linked member call a bot from a channel as given work, everybody else's words stay outside words, and what was read goes within three days

> Status: accepted, not built; amends
> [ADR-0481](./0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)
> (decisions 1 and 2: a linked member's call from Slack is given work)
> and
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> (decision 10: the restricted task a call from Slack starts answers in
> its thread); garam-server's part is its ADR-0478
> Date: 2026-12-31

The owners decided that Slack is opened by one Slack app of garam's own
and not by Slack's MCP server. A company installs it once, and calling a
bot and sending by one go over that connection. The first release
receives and sends, and does not search what was said before.

What this says of garam as it is was read at garam `7a7ffa69d` and
garam-server `175c5485`. What it says of Slack was read in Slack's
documents on 2026-12-31, and garam-server's ADR-0478 names each page.

## Contents
- Context
- Decision
- The order of the work
- What earlier ADRs keep
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **Slack's MCP server is for apps in its Marketplace**, and an app gets
  there with ten workspaces that use it. An app outside it can be
  installed by any company, and may read earlier messages only at one
  request a minute.
- **Slack sends an app each new message of the channels it is in**, with
  who wrote it, signed as a whole. It sends no message of a channel the
  app was not invited to.
- **One app is one name in Slack.** A company has many bots.
- **Slack's terms ask that no lasting copy of a company's messages is
  made**, and that what a private channel says is shown to nobody who
  cannot see it.
- ADR-0481 has the words of a chat service as outside words, since garam
  does not know who wrote them. Slack says which Slack person did, and
  not which member of the organization that is.
- **A channel can have people of other companies in it** (Slack Connect).

## Decision

### The connection

1. **An organization connects one workspace, and a workspace has one
   organization.** Who may connect an app for the organization does it
   (ADR-0342), and somebody of the workspace installs it there.
   - A workspace another organization has is refused, and the answer does
     not say whose it is. An installation over a whole Enterprise
     organization of Slack is refused in the first release.
   - An organization connects one. Another is refused until the first is
     disconnected.
   - It asks for what decisions 3 to 10 need and for nothing else, by
     the table in garam-server's ADR-0478 decision 16, which is fixed
     before the app is registered: no search, no direct messages, no
     files, no email addresses, and no writing to a channel it was not
     invited to.
   - Removed in Slack or in garam, it ends at once in both, and what
     waits on it is canceled.
2. **It is a connector like the others** (ADR-0483): given to a bot by
   who may configure it, with "always allow" or "always ask". A personal
   bot cannot have it. Its line says "Receives and sends messages", and
   the screens promise no search.

### Who calls

3. **A member links their own Slack account, by signing in to Slack from
   garam.** They press it in garam with their session, and Slack answers
   garam who they are.
   - **Nothing in Slack links anybody**: no code to type, no link the bot
     posts, no equal name or address. Whoever sends a member a link would
     otherwise have their own Slack account stand for that member.
   - From the app it goes by the browser, in which the same member is
     signed in to garam.
   - One Slack account is one member, and one member one account in that
     workspace. The member ends it, and so does their leaving or being
     suspended. Ended by the member, what they called for already goes on
     to its end.
   - garam keeps the Slack ID and no token of the member's.
4. **A linked member's call is given work of that member**, as if they
   had given the bot a task in garam. This is what changes in ADR-0481
   decisions 1 and 2.
   - A call is a message that mentions the app. The bot runs with its
     own tools, as far as that member may (ADR-0481 decision 7), and
     `iam:bot.chat` on the bot is asked of them.
   - Only what a linked member typed is given without the mark. A message
     they pass on and a preview are left out, and the bot is told that
     something was.
   - **The caller's message is what is asked.** Another linked member's
     words in the thread are given beside it with their writer's name, as
     material. They ask for nothing, and their writer is not among who
     asked.
   - An edit of a message calls nobody.
5. **Everybody else's words are outside words**: who is not linked, a
   person of another company, an app, a workflow. **In a channel shared
   with another company every message is, a linked member's too**, since
   what is answered there leaves the company.
   - **At first such a call starts nothing.** garam answers the caller
     alone, in its own words, that linking their account lets them call a
     bot, and where. In a shared channel it answers nothing.
   - Who may configure the bot can let it answer people who are not
     linked, and never in a shared channel. It is then ADR-0450's
     restricted task, with the documents picked by hand for it as
     ADR-0482 decision 22 has them, and with none picked it answers
     nobody.
   - **What that task answers waits for a press, whatever the value.** It
     answers in its thread and nowhere else.

### Which bot

6. **The app is `@garam`, and a call names the bot after it**: "@garam
   Roa, summarise this". Without a name it is the bot already in that
   thread, and else the channel's own bot, which is picked in garam.
   Where there is none, garam answers the caller alone with the bots that
   can be called here.
   - A name that fits two bots is asked back and never guessed.
   - **Each bot's posts carry its own name and picture**, with Slack's
     mark of an app beside them.
7. **A bot is called only in the channels it was given**, and posts in no
   other. Who may configure the bot picks them, in the console's
   Connectors under Slack, from the channels the app was invited to. A bot
   called elsewhere is answered as one that is not there.
   - **For a private channel, who gives it to a bot, or changes how it is
     used there, has to be in it**, by their linked Slack account and by
     what Slack answers at that time. Else it is refused as a channel that
     is not there. Taking a bot out needs no such thing.
   - A bot of a member's PC is in a private channel only as long as its
     owner is in it.
   - Which bot answers "when no bot is named" is one of those given the
     channel, or none. Where one bot is given, it is that one.
   - Bots that who looks may not configure are shown there and cannot be
     changed.
   - A channel shared with another company is given to no bot in the first
     release, and its row says why.
   - The screen says that guests, and people who join later, read what a
     bot writes there.
8. **Later, a bot can be started by each new message of a channel**, in
   place of mentions alone. The first release does not have it. It is off
   at first, says what it costs, and one bot in a channel has it. It is
   not to be had in a shared channel. Messages that come close together
   are one start.
   - **A message that does not mention the app gives the bot nobody's
     rights to read by.** Its run reads, at garam, the message and the
     documents a person picked by hand for that channel, and no other.
     Each read asks who picked it and the bot. With none picked it reads
     no document. A mention is what gives work as that member (decision
     4), and the bot may answer that it has to be mentioned.
   - Where it is set is decided with its drawing. An automation's "when",
     as for new email, is looked at first, since each message needs its
     instruction.

### Answering and sending

9. **An answer goes to the thread of the call, and a send to a channel
   the bot was given.** Both are sends in the sense of ADR-0483: with
   "always ask" each waits for a press by who answers for the bot, and
   with "always allow" it goes at once.
   - The bot is told that everybody in the channel reads what it writes.
   - **Every post, an answer and any other alike, waits for a press
     whatever the value where the channel is shared with another company
     now and was not as it was given to the bot.** Where Slack does not
     say, it counts as shared.
   - An answer to the ask of a call's last words begins no turn: the bot
     had finished.
   - **What it writes calls nobody.** A name with `@`, a channel's or
     everybody's is posted as plain letters. No preview of a link is
     fetched.
   - A post is 4,000 characters at most, and a longer answer is up to
     three posts.
   - Where garam cannot tell whether a post went, it says so, and does not
     post it again by itself (ADR-0483).
10. **While a bot works on a call, its thread says so in one line** that
    garam writes. The answer takes its place. Where the work was refused,
    waits or was cut off, the line says that and where to look, with no
    title and no word of what it is on.
    - The limits and the stops are ADR-0481's. A call past a limit is
      answered so and not dropped.

### What is kept

11. **A message that calls nobody is not kept**: garam reads who wrote
    it and where, and lets it go. No log has a word of it.
12. **What a call read goes 24 hours after its work ended, and 3 days
    after it was written at the latest.** That is the message, and the
    messages written in that thread after it that the bot was given. The
    bot's own answers stay, as what it did.
    - **A conversation goes with the first of the words it was given**,
      whether their time came or they were deleted or edited in Slack. So
      a conversation in a thread lasts 3 days at the most. A later call
      there begins a new one, with the words garam still has. The setup
      and the help say so.
    - A message deleted in Slack is deleted in garam at once.
    - While an ask of the call is open its work has not ended, and the 3
      days end the ask. The thread is told.
    - **A run of a call writes no memory.** A document or a task it makes
      stays, as the caller asked for it. None of what was said goes into a
      search or into the company's data of ADR-0484.
13. **What was said in Slack is shown in garam to who called alone.** The
    list of a bot's work says for everybody else that it was a call from
    Slack, and when. Who answers for the bot sees, in an ask, the text to
    be posted, and where as the next point has it.
    - **A private channel's name is shown only to a person who is in that
      channel**, by their linked Slack account. To everybody else, who has
      linked none among them, it is "Private channel". This holds on every
      screen, in an ask, an Inbox row, a record, a change's record, an
      error, what a bot is answered and a downloaded file, and for an
      administrator and an owner too.
14. **The record has each call and each post**: which bot, which member
    or "not linked", the channel, whether it waited, who pressed it and
    how it ended. It has no text.

### Words

15. **The screens say this, in these words:**

    | Where | Korean | English |
    |---|---|---|
    | The connector | 메시지를 받고 보냅니다 | Receives and sends messages |
    | Linking | 내 Slack 계정 연결 | Link my Slack account |
    | To who is not linked | 가람에서 내 Slack 계정을 연결하면 봇을 부를 수 있습니다. | Link your Slack account in garam to call a bot. |
    | No bot named | 부를 봇의 이름을 함께 적어 주세요. | Name the bot you want to call. |
    | At work | 봇이 일하고 있습니다. | The bot is working on it. |
    | It waits for a press | 담당자의 확인을 기다립니다. | Waiting for someone to approve. |
    | A channel of others | 비공개 채널 | Private channel |
    | A shared channel | 다른 회사와 함께 쓰는 채널이라 여기서는 봇을 부를 수 없습니다 | Shared with another company, so bots cannot be called here |
    | No channel yet | 아직 채널이 없습니다. Slack에서 @garam을 채널에 초대해 주세요. | No channels yet. Invite @garam to a channel in Slack. |
    | Another workspace | 세움이 연결한 Slack 워크스페이스가 아닌 곳에 로그인했습니다. 세움의 워크스페이스로 다시 로그인해 주세요. | You signed in to a Slack workspace that Seum did not connect. Sign in to Seum's workspace. |
    | Refused at Slack | Slack에서 허용하지 않아 연결하지 못했습니다. | Slack did not allow it, so your account was not linked. |
    | Somebody else's | 이 Slack 계정은 다른 구성원이 이미 연결했습니다. | Another member has already linked this Slack account. |
    | Ending the link | 연결을 끊으면 Slack에서 봇을 부를 수 없습니다. 하고 있던 일은 끝까지 합니다. | You will not be able to call bots from Slack. Work already started will finish. |
    | Others | 연결하지 않은 사람에게도 답하기 | Answer people who have not linked an account |

    What garam posts in a workspace is in the organization's language.

## The order of the work

| | Where | What | After |
|---|---|---|---|
| 1 | garam | the contract: the link, a channel's settings, the kind `slack` of an Inbox row and of a run | this ADR, ADR-0483's contract |
| 2 | garam-server | connecting, receiving, ending (1, 5, 11, 14) | 1 |
| 3 | garam-server | linking (3) | 2 |
| 4 | garam-server | posting as a tool, with the values (2, 9) | ADR-0483's calls |
| 5 | garam-server | a linked member's call, which bot, the line, keeping (4, 6, 7, 10, 12, 13) | 2 to 4, ADR-0481's given work |
| 6 | garam | the PC and the cluster's connector take the kind and delete the conversation (12) | 5 |
| 7 | both | the screens | 1, the drawings |
| 8 | a person | the app registered, its address set, and what ADR-0478 lists tried in a workspace of garam's own | the table of permissions |
| 9 | both | people who are not linked (5) | the first release, ADR-0481's restricted task |
| 10 | both | each new message (8) | the first release, its own drawing |

The first release is 1 to 8. A security review reads 2 to 5
together. Once ten workspaces use it, the app is put forward for Slack's
Marketplace.

## What earlier ADRs keep

| ADR | Changed | Stands |
|---|---|---|
| 0481 | 1, 2: a chat service's words are given work where a linked member wrote them, in a channel of the company alone | one rule over the Inbox, who asked, limits, stops |
| 0450 | 10: one more thing a restricted task may do, its answer in the thread by a press | all else |
| 0342 | nothing: connecting, sealing and ending are its | all |
| 0483 | nothing: this is one connector of it | all |
| 0432 | nothing: a post that waits is ADR-0483's ask | all |

## Consequences

- One installation gives a company calls and posts, and garam looks after
  an app, its address and its secrets.
- **What a member may read can be posted where others read it.** The
  member asked for it there, as if they had pasted it. "Always ask" and
  the channels a bot is given narrow it.
- **Whoever has a member's Slack account has that member's calls.** They
  reach what the bot may do for that member, and no more.
- A bot does not know what was said in a channel before it was called. A
  person says it again or links it.
- **A bot may write a private channel's name into what it writes**, where
  somebody told it the name. Garam leaves such words as they are.
- **A PC that is off keeps a conversation past its time**, until it is
  on, and copies of the database keep the sealed rows for as long as a
  copy is kept.
- A thread that goes on for a week is several conversations to the bot.
- Work of three days or more is given in garam and not in Slack.
- Who looks after the bots and is in no private channel sees that there is
  one and not which.
- The app sends garam every message of the channels it is in. A company
  invites it where that is right, and the setup says so.
- Teams can use decisions 3 to 14 with another way in.

## Signs the decision was wrong

- Members do not link, and calls are mostly by people who are not.
- A bot posts in a channel what somebody there should not have read.
- A text of Slack is found in garam after the days of decision 12.
- Somebody's call ran as another member.
- Callers name the wrong bot, or none, more often than not.
- Slack turns the app's events off for failing deliveries.

## Options considered

| Option | Why not |
|---|---|
| Slack's MCP server | open to Marketplace apps alone, and it does not call a bot |
| An app for each bot | a company would install and approve each |
| An app each company registers itself | an hour's work with secrets for each company |
| Linking by the same email address | it needs the right to read addresses, and an address in Slack is what an administrator there wrote |
| Linking by a link or a code posted in Slack | whoever passes it on links their account to somebody else |
| Every person of the workspace as a colleague | guests and people of other companies are in it, and garam does not know who asked |
| Every call as outside words | a member could ask a bot for nothing they can ask in garam |
| Reading a channel's history at a call | one request a minute for the whole app in a workspace |
| Keeping what was read for the bot's memory | Slack's terms, and what others wrote would stay |
| Direct messages with the app | garam's own chat does it, and they come later if asked for |
