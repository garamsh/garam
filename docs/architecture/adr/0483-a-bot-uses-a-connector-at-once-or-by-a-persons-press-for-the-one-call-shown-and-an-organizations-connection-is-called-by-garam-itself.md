# ADR 0483: A bot uses a connector at once or by a person's press for the one call shown, and an organization's connection is called by garam itself

> Status: accepted, not built; amends
> [ADR-0223](./0223-a-bot-lists-the-tools-of-each-connector-it-was-given-under-the-connectors-name-and-the-hub-checks-every-call.md)
> (decision 2: an allowed call may wait for a press),
> [ADR-0342](./0342-garam-server-keeps-an-organizations-app-connection-tokens-sealed-and-renews-them-in-one-place-and-a-gateway-gets-only-a-short-access-token-for-an-allowed-bot.md)
> (decisions 6 and 7: the list says which bots may be given a connection,
> and one with tools hands no token to a gateway),
> [ADR-0346](./0346-a-pcs-desktop-is-its-egress-gateways-token-broker-and-asks-garam-for-each-app-connection-token-with-the-registered-bots-own-credential.md)
> (decision 5: the same, on a PC),
> [ADR-0432](./0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)
> (decisions 3 and 9: one more kind of card, asked of who answers for the
> bot),
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> (decision 13: what a connector answers marks a turn, and decision 15: a
> person's confirmation starts a marked task that no restricted task
> wrote) and
> [ADR-0481](./0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)
> (decision 9: work that starts by itself is given what a connector
> answers); garam-server's part is its ADR-0477
> Date: 2026-12-31

The owner (sauce) decided that each connector of a bot has two values,
always allow, which is the first, and always ask, and that what an
organization blocks is blocked whatever the value. They confirmed the
drawings this record follows.

## Contents
- Context
- Decision
- The order of the work
- What each earlier ADR keeps
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **A bot given a connector does with it all that the connector can.**
  The hub checks each call (ADR-0223) and answers yes or no. It has no
  answer that waits.
- **The hub drops what a server says of its tools.** MCP lets a server
  mark a tool as one that only reads. garam reads the name, the
  description and the schema.
- **An organization's connection is no tool at all.** A bot is told the
  hosts and a stand-in, writes its own HTTP requests in its shell, and
  the egress gateway puts the token in (ADR-0342, ADR-0344, ADR-0346).
  Nothing on that way can tell a read from a send, or hold one until a
  person has seen it.
- **Of the four services wanted next, three have an MCP server for an
  organization to sign in to:** Notion, Asana and HubSpot. Asana's and
  HubSpot's clients have a secret, which an app on a PC cannot keep.
  Slack's is open only to an app in its directory.

## Decision

### The two values

1. **Each connector of a bot has one value:**

   | Value | A read | A send or a change |
   |---|---|---|
   | **Always allow**, the first | goes at once | goes at once |
   | **Always ask** | goes at once | waits for a press |

   There is no value for "never". That is a connector the bot is not
   given, or one its organization blocks.
2. **A call is a read only where garam can tell.** Any other is asked.
   - It can tell by the mark `readOnlyHint` of the tool, in the list
     garam last read, and only for a service that garam itself lists.
   - A server a person added by its address is not believed. Each of its
     calls is asked, and the screen says so beside the value.
   - A tool with no mark, or one that left the list, is asked.
3. **A person sets the value, with their session.** For a personal bot it
   is its owner, for a bot of an organization whoever may configure it
   (`iam:bot.configure`). No bot sets one, its own or another's, and no
   card or press changes one.
   - **A bot that runs without isolation has no value to choose**
     (ADR-0451). It could write the hub's own files, so an ask would
     promise what nothing holds. It uses a connector without asking, and
     its screen says so in place of the value.
   - While a session on this desktop's own screen is open, the app takes
     no press and no change of a value (ADR-0366).
4. **What is blocked is refused, whatever the value.** The block is a
   rule of the organization's that forbids `iam:bot.tool-call`. It is
   asked before the value is read, and again as a press is made. A refused
   call makes no ask.
   - A rule names a connector, as today, and then holds for every tool of
     it, one that the service adds later among them. A rule can also name
     one tool.
5. **Where a connector cannot be used, the reason stands in place of the
   value**: it needs signing in again, the organization's connection is
   broken, or the organization blocked it. Its calls are refused with
   that reason.

### An ask

6. **An ask is one call, whole.** garam keeps the connector, the tool and
   the arguments as the bot gave them.
   - It shows what will be done, at which service, with which account,
     and every argument in full. An argument garam has no name for is
     shown by the service's own name. Beside them is the bot's one line
     of why, marked as the bot's.
   - Its arguments are 64 KiB at most. A larger call is refused, and the
     bot is told to make it smaller, since nobody can look through more.
   - A bot has 20 open at most. At that a call is refused.
7. **It is asked of the one person who answers for the bot**: its owner,
   or for a cluster's bot the member named in its settings under "Asks go
   to". It is the same single value as for its email (ADR-0482).
   - With nobody named there, or where that person left or was suspended,
     "always ask" refuses the call and says that somebody has to be
     named. Whoever may configure the bot is told once.
   - Naming another moves what is open to them. It is recorded. **Where
     the bot has email the screen says first that they will read its
     earlier email too**, since the person is one.
8. **It is one row of their Inbox and one card in the chat it came from,
   and an answer in either ends both.** The row is a `request` of
   ADR-0475, and the card a sixth kind of ADR-0432, `call`.
   - In a chat of somebody else's the card has no buttons and says whom
     it waits for.
   - It is no question of the bot's own: a turn can make several, and a
     new one takes none back.
9. **The bot is told that it was asked and ends its turn.** No call stays
   open for a press. Once the last ask of a turn is answered, one turn
   begins (ADR-0432 decision 7) and is given what the services answered or
   that it was refused.
   - It is held to what the turn that asked was held to (ADR-0432 decision
     5), and to every mark its conversation has by then.
   - It goes on in the same conversation where who asked then may read
     what was said there since. Otherwise it begins a new one on the same
     thing.
10. **"Allow" is for that one call.** garam itself makes it, with exactly
    what was shown, once every check has been asked again. The same call
    made a minute later is asked again. There is no button that goes on
    allowing: a link opens the bot's settings.

### How an ask ends

11. **A call is handed to a service once at the most, by one press.**

    | What happened | What the ask says | What can be pressed |
    |---|---|---|
    | the service answered that it is done | allowed, by whom and when | nothing |
    | it certainly was not done: it was never handed over, or the service refused it before running the tool | that it was not sent, and why | Allow again, or Deny |
    | **it is not known**: no answer came after it was handed over, or the service said that it failed | that garam could not tell, and where to look first | Send again, or End without sending |
    | denied | denied, by whom and when | nothing |
    | the work stopped first | canceled | nothing |
    | nobody answered in 7 days | denied, as not answered | nothing |

    - **garam never sends one again by itself**, a call that was not
      asked among them. There the bot is told that it is not known and
      that it is to look before it tries again.
    - The work stopped where a person stopped the turn, its chat was
      deleted, its task was ended or went to another, or the bot or the
      connector was taken away or blocked.

### An organization's connection

12. **A connection whose service has an MCP server is called by
    garam-server, and its tools are in the bot's `hub` list.** They are
    named as ADR-0223 decision 1 names a connector's, on a PC and on a
    cluster alike.
    - The hub, or the cluster's connector, passes a call on with the run
      it comes from. garam-server decides, asks where it has to, and
      makes the call. So the value, the block and the record are in one
      place, which neither a PC nor a bot can go round. A run that was
      stopped or has ended is refused (ADR-0481 decision 15).
    - **Its token leaves garam-server for that service alone.** No
      gateway is given one, no stand-in is bound for it, and
      `list_app_connections` does not name it.
    - An ask is kept there too, so a person answers it while the PC is
      off. The bot goes on when it is back.
    - **What a connected service answers is outside words**, an
      organization's connection and a personal connector alike: anybody
      may have written what stands there. The turn that is given it is
      marked, as by a hub's tool (ADR-0450 decision 13), and so is what it
      writes after.
    - **It takes no tool from the bot.** A chat goes on with all of them.
      Given work, an automation and a wait are given the answer and keep
      theirs too, which is what changes in ADR-0481 decision 9.
    - **A task written after it does not start another bot by itself.** It
      waits until a person who is in it, and may chat with that bot, has
      seen it and confirms it. That press stands for their own words "do
      this task": the bot then has its own tools, who confirmed is who
      asked, and the task's words stay material with their mark. A changed
      task is confirmed anew. The task says why it waits.
    - **The press is for a task that a run with its own tools wrote.** One
      that a restricted task wrote, such as from an email, is started by a
      person's written words alone, as before (ADR-0450 decision 15,
      ADR-0482 decision 21).
13. **A connection with no MCP server stays as it is, for the shell**,
    such as one for `git`. It has no value to choose: its row says that
    garam cannot ask before the bot uses it. A bot is given a service in
    one of the two ways and never in both, so that a call that would be
    asked has no other way.
14. **The organization says which bots may have a connection, and the
    bot's settings whether it does.** The list of ADR-0342 decision 6 is
    the first, under `iam:org.update`. Adding one from it to a bot and
    removing it is the second, under `iam:bot.configure`.
    - Taken off the list, it is gone from the bot at once.
    - A bot that is on a list as this comes in is given that connection,
      with "always allow", so nothing stops working.
15. **A bot of an organization has the organization's connections, and a
    personal bot its owner's connectors.** Neither is given the other's,
    as today. A bot's list offers what it can have.

### The services

16. **Four services come with this:**

    | Service | Who connects it | How |
    |---|---|---|
    | Notion | an organization, or a person for a personal bot | its MCP server, by a client registered as it is connected |
    | Asana | an organization | its MCP server, by garam's own client |
    | HubSpot | an organization | its MCP server, by garam's own client |
    | Slack | an organization | garam's own Slack app, and not Slack's MCP server (ADR-0485) |

    - **A service opens once it was tried from two organizations' own
      accounts** and its terms allow a bot that works with nobody at a
      screen.
    - A person's Notion is signed in to by ADR-0219 decision 16's form,
      which ADR-0222 left for a service with no device flow: a code with
      PKCE, and a listener on the PC's own loopback address for that one
      sign-in, 10 minutes at most. It is on 127.0.0.1 at a port drawn for
      that sign-in, compares a `state` once, and is closed after the first
      answer that bears it.
    - Slack's posting is a tool as any other. It has the two values, and
      this record's asks.
    - Settings shows a member what their organization connected, and
      nothing that it did not.

### What is kept

17. **An ask and its answer are kept as what they are part of**: at
    garam-server sealed under the organization's key, on a PC in the
    hub's own database. The arguments and the service's answer are
    deleted 30 days after it ended.
18. **The record has each call of an organization's connection**: the
    bot, who asked it, the connection, the tool, whether it was a read,
    who allowed it and how it ended. It has no argument and no answer. A
    changed value and a changed "Asks go to" are in it as well.

### Words

19. **The screens say this, in these words:**

    | Where | Korean | English |
    |---|---|---|
    | The values | 항상 허용 / 항상 물어보기 | Always allow / Always ask |
    | Under them | 묻지 않고 씁니다 / 보내거나 바꿀 때마다 받은 편지함으로 묻습니다 | Uses it without asking / Asks before it sends or changes anything |
    | Who is asked | 물음을 받을 사람 | Asks go to |
    | The press | 허용 / 거부 | Allow / Deny |
    | It was not sent | Slack이 받지 않아 보내지 못했습니다. 허용을 누르면 다시 보냅니다. | Slack did not take it, so it was not sent. Allow sends it again. |
    | It is not known | Slack이 응답하지 않아 보냈는지 확인하지 못했습니다. 이미 올라와 있는데 다시 보내면 두 번 올라갑니다. | Slack did not answer, so we could not tell whether it was sent. If it is already there, sending again posts it twice. |
    | It said that it failed | Notion이 실패했다고 답했습니다. 일부가 이미 되었을 수 있으니 먼저 확인해 주세요. | Notion said that it failed. Part of it may be done, so check there first. |
    | Its presses, for a send | 다시 보내기 / 보내지 않고 끝내기 | Send again / End without sending |
    | Its presses, for a change | 다시 하기 / 하지 않고 끝내기 | Do it again / End without doing it |
    | A bot without isolation | 격리하지 않은 봇이라 묻지 않고 씁니다. 물어보게 하려면 격리를 켜 주세요. | This bot is not isolated, so it uses this without asking. Turn on isolation to make it ask. |
    | A task that waits | 외부에서 읽은 내용이 들어 있어 확인을 기다립니다. 내용을 보고 맞으면 확인해 주세요. | It has content read from outside, so it waits. Check it, then confirm. |
    | Another for "Asks go to" | 이지민 님이 이 봇의 지난 메일도 읽게 됩니다. | Jimin Lee will also be able to read this bot’s earlier mail. |
    | Blocked | 조직이 차단했습니다 | Blocked by a rule |
    | One for the shell | 봇이 셸에서 바로 씁니다. 쓰기 전에 물을 수 없습니다. | The bot uses it from its shell. It cannot ask first. |

## The order of the work

| | Where | What | After |
|---|---|---|---|
| 1 | garam | the contract: a connection's tools, a call, its asks, the value, "Asks go to", the kind `call` | this ADR |
| 2 | garam | the hub: the mark of a read, the value and the asks of a personal connector (1 to 11) | 1 |
| 3 | garam-server | calling a connection's MCP server, its tools' list, the record (12, 13, 18) | 1 |
| 4 | garam-server | the value, giving, the asks (3 to 11, 14, 17) | 3, ADR-0475's Inbox |
| 5 | garam | the hub and the cluster's connector pass a connection's tools on | 3 |
| 6 | both | the screens: a bot's connectors, the ask, connecting a service | 1, the drawings |
| 7 | garam | a person's Notion | 2 |
| 8 | a person | the clients of Asana and HubSpot, and the trial of 16 | 3 |

4 is released before 5 or together with it, so that no bot has the tools
of a connection with no way to ask. A security review reads 3 to 5
together.

## What each earlier ADR keeps

| ADR | Changed | Stands |
|---|---|---|
| 0223 | 2: `allow` may wait for a press | the names, one list, the check at each call, the cut of a list |
| 0342 | 6: the list says which bots may be given it; 7: not for a connection with tools | who connects, sealing, renewing in one place, ending |
| 0344 | nothing: a cluster's gateway asks for the connections that have no tools | all |
| 0346 | 5: a stand-in is bound for a connection with no tools alone | the broker and what it checks |
| 0222 | nothing | the device flow where a service has one |
| 0432 | 3: a sixth kind; 9: `call` is asked of who answers for the bot | the digest, the press, going on at once, what a press gives |
| 0450 | 13: a connector's answer marks; 15: a confirmation starts a marked task that no restricted one wrote | a restricted task has no connector |
| 0481 | 9: such work is given a connector's answer | all else |
| 0482 | nothing: garam-server keeps its one person with the connectors' | all |
| 0475 | nothing: an ask is its `request` | all |

## Consequences

- A person sees each word before it goes to a service, where they chose
  so, and nothing where they did not.
- **A read is not asked, and a read carries words out as well.** What a
  bot searches for is told to that service.
- With "always allow", what misled a bot can be sent with no person
  seeing it. The block and the choice of connectors are what bound it.
- **Whoever may configure a bot can turn "always ask" off.** An
  organization that wants a connector never used so blocks it.
- garam-server sees the content of each call of an organization's
  connection, and carries it. The terms and the privacy notice of a
  deployment say so.
- garam-server being down stops an organization's connections, on a PC
  too.
- A bot can no longer reach a service with tools by its own HTTP
  requests from the shell. A script that did so breaks.
- **A bot that read a connected service hands on work that waits for a
  person.** Two bots that pass work between them by what stands in Notion
  stop at that press.
- A person who confirms such a task without reading it lets its words in.
- Who gives a cluster's bot work sees that it waits for somebody else,
  and that person reads what it is about to send.

## Signs the decision was wrong

- An ask is allowed without being read, since most are of no weight.
- A call that changed something was marked by its service as a read.
- Something is sent twice, or the service has another text than was
  shown.
- Owners turn "always ask" off after a few days.
- Bots stop their work for asks that nobody answers.
- Organizations ask for a connection's token in the shell again.

## Options considered

| Option | Why not |
|---|---|
| "Ask" as the first value | the owner decided that what is given is allowed |
| A third button, "allow from now on" | one press in a hurry would change the setting, which has its own place |
| Asking for reads too | nearly every step of a bot would wait, and all would be pressed unread |
| Believing every server's mark of a read | a server added by hand can mark what it likes |
| A list of read tools that garam keeps for each service | it is wrong with each change at the service, and what is missing would go unasked or stay asked for good |
| Holding the call open until the press | a call ends in seconds, and a person may answer the next day |
| The hub on each PC and cluster calls the service, with a token from garam | the token leaves garam, two programs keep asks, and a PC decides over what is the organization's |
| The gateway reads the requests and holds a send | it would have to know each service's API, and could not show one as a person reads it |
| Both ways for one connection | a bot would send from its shell what was to be asked |
| Asking whoever is in the chat | in work with no chat there is nobody, and one bot would have two rules |
| A connector's answer as the organization's own words | a customer's words in a form would start other bots with all their tools |
| No connector for work that starts by itself | most of what it is for would stop |
| Slack's MCP server | it takes only an app in Slack's directory, which asks for ten active workspaces first |

## Errata

- 2027-01-01 — decision 3 says that a bot which runs without isolation
  has no value to choose, because it could write the hub's own files.
  That reason holds where a PC keeps the ask, which is a personal
  connector. garam-server keeps the ask of an organization's connection,
  so such a bot has a value like any other and "Always ask" asks:
  otherwise a member could turn an administrator's choice off on their
  own PC.
- 2027-01-01 — the decision has no rule of attribution. A service can ask
  to be named wherever its content is shown. garam fills the line
  "Content from" from its own record of the calls, for what was read in
  a run or in an earlier one of the same conversation.
- 2027-01-01 — the decision lets every run of a bot use its connectors.
  A service can say that its server is not for an integration that runs
  with no person behind it, so a deployment can take a service for work a
  person asked for alone. Its connections are then used in a person's
  chat turn, in given work of a task a person asked for, and in the run
  that follows an ask of such a run. On a PC the desktop says that the
  owner sent the turn's words, which garam cannot check.
- 2027-01-01 — decisions 7 and 8 take it that a card can stand wherever a
  bot works. The desktop can have a card only in the owner's chat, so a
  personal bot's call is asked from a task that began there and is
  refused in any other.
- 2027-01-01 — decision 6 shows the bot's one line of why. A connector's
  call carries the tool and its arguments and nothing else, so for a
  personal connector there is no such line to show.
- 2027-01-01 — decision 6 shows with which account. The desktop does not
  know the account a connector's token is of. It shows the server's
  address instead, and ends the card where the connector was added or
  signed in to again since the call was asked, so that no press reaches
  another account than the one then connected.
