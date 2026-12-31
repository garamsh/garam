# ADR 0481: Work given inside an organization starts its bot with the bot's own tools, as far as who asked may, and outside words stay restricted

> Status: accepted, not built; amends
> [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
> (decisions 6, 7, 9, 10, 15, 17, 21 and 27, for a bot of an
> organization),
> [ADR-0480](./0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
> (decision 17, whom and what it reaches) and
> [ADR-0320](./0320-an-automation-is-a-resource-with-a-spec-and-a-status-kept-as-a-markdown-file-whose-head-is-the-spec-and-its-signals-come-in-a-cloudevents-envelope.md)
> (decisions 2 and 3, for a cluster's bot); garam-server's part is its
> ADR-0475
> Date: 2026-12-31

The owner (sauce) decided on 2026-12-29 that a bot goes on with its work
by itself, and that this is no new way: "there is automation already,
and the Inbox". So this record adds no queue and no screen of its own.
It says which work starts a bot of an organization, with which tools,
for whom, and who turns it on.

"A bot of an organization" is one registered from a member's PC, in a
seat or not, or one the organization declared on a cluster.

## Contents
- Context
- Decision
- The order of the work
- What each earlier ADR keeps
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **ADR-0450 knows two origins**, the owner's bots on one PC and
  everything else. A colleague's task and a stranger's letter are both
  outside content, and both start a restricted task, which has no shell,
  file, connector or document. A bot whose job is the organization's
  work could do none of it.
- **Its reason was that garam-server keeps no mark.** What came from
  there could not be told from what began outside.
- **Who may turn it on for a cluster's bot has no answer.** ADR-0450
  decision 7 checks that who asks is the owner. By ADR-0480 decision 3
  that owner is the organization, which is nobody who could ask.
- **A member who may chat with a cluster's bot starts it already**, with
  all its tools, by a message.
- **ADR-0480 decision 17 bounds an organization's bot by who asked it**,
  for what manages the organization, and not for a document, and not for
  a member's registered bot.
- A cluster's bot has no automation. An automation is a file of a PC.

## Decision

### Three origins

1. **What starts a bot of an organization is one of three.**

   | Origin | What it is | How it runs |
   |---|---|---|
   | the owner's word | as it is today | as it is today |
   | **given work** | what an active person or bot of the bot's own organization did (decision 2), where garam knows who, and it bears no mark | with the bot's own tools (decision 4) |
   | outside words | everything else | ADR-0450's restricted task, or it waits |

   - Outside words are those of anybody of another organization or of
     none, a sender garam cannot vouch for, a mail, a call, a chat
     service or a webhook, and whatever bears the mark of ADR-0450
     decision 12.
   - **What garam cannot tell is outside words.** So is what a program
     that does not send the mark wrote.
   - This holds for a bot of an organization alone. For a personal bot
     ADR-0450 decision 9 stands.
2. **Given work is one of these, each a row of the bot's Inbox**
   ([ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
   decision 13):
   - a task given to the bot, and one returned to it;
   - a finish, a return or an answer in a task the bot gave or asked in;
   - a comment that mentions the bot, on a task or on a page, and one on
     a task the bot has;
   - a message of another bot of the organization.

   A progress update, a taken task and a change of a text start nothing.
3. **The Inbox is the one source and one rule reads it.** No route,
   service or connector starts a bot in a way of its own. A service that
   brings words from outside writes them to the Inbox as outside words.
   - **A bot's mailbox piles up and starts nothing.** The bot reads it
     by a tool, as material. What a message starts, it starts by its row of
     the Inbox and this rule.

### How given work runs

4. **It has the tools the organization gave the bot.** They are its
   workspace, its memory, its tools of garam and the connectors and
   secrets it holds for the organization. A registered bot has none of
   its owner's documents, connectors and secrets, as today.
5. **The words are material and the start is one line** (ADR-0450
   decision 2). A task says what is wanted. It widens nothing the bot
   may do, lifts no hold, and answers no question asked of the owner.
6. **Each piece of work is a conversation of its own.** What starts on
   one task goes on in that task's conversation, and a page's mention in
   that thread's. None is a turn of anybody's chat. So garam carries
   what one person said to the bot into no other person's work.
7. **At garam it may do what the owner, the bot and who asked may all
   do.** Each is asked at every request. This is ADR-0480 decision 17,
   and it reaches further than there:
   - **for every operation of garam**: documents, tasks, messages,
     people, as well as what manages the organization;
   - **for a member's registered bot too**, beside its owner, in work
     that somebody else gave it. In its owner's own turns the owner is
     who asked, and nothing changes.

   A list holds what all of them may see, and what one may not is
   answered as not there. It holds for what starts by itself, an
   automation among it. A turn a person wrote in a chat keeps ADR-0480
   decision 17's reach.
8. **Who asked is read by garam from the work, and named by nobody.**

   | Work | Who asked |
   |---|---|
   | a task | whoever asked for it, and each writer ADR-0480 decision 17 counts |
   | a comment that mentions the bot | its writer |
   | a message of a bot | that bot, and who asked it in the work it was sent from |
   | the end of a task the bot gave | who asked in the work it gave it from, and whoever answered since |
   | an automation, a wait | who made it, or who asked in the work that made it |

   - With more than 20, or one who is not known, left or was suspended,
     nothing is done and the work waits.
   - A finish's note, a comment beside the one that called, and a page
     are material and count for nobody.
9. **A run that takes in outside words is marked from then on**, as
   ADR-0450 decision 13 has it, and what it sends starts a restricted
   task and no given work. It keeps its tools, as an owner's turn does.
   A wake is not given outside words by a tool of garam's that lists or
   searches.
10. **What the connectors reach is not bounded by who asked.** The other
    company knows the bot alone. So whoever may give the bot work can
    have it use each connector it holds, and the screen that gives a
    connector says so.

### Who turns it on

11. **On a member's PC the bot's owner alone, off at first.** ADR-0450
    decision 7 stands, for a seat's bot too. The owner chooses
    "everybody who may write to this bot" or people, teams and bots by
    name. Where it is off, rows pile up, and the owner is told once and
    shown where to turn it on.
    - What the owner does in a task starts their registered bot whatever
      the setting says.
    - The screen says what follows: the bot can tell those chosen what
      is in its workspace and its memory, and it spends the owner's
      plan or key.
    - A bot without isolation is none of these (ADR-0451 decision 7).
    - **A bot that runs on a person's subscription is always this
      case**: another member's work starts it only once its owner turned
      that on, wherever it runs. On a cluster, a bot whose declaration
      says it uses a subscription is off at first, and a person who may
      configure it turns it on.
12. **On a cluster it is on at first, for whoever may chat with the
    bot**, but for a bot on a subscription (decision 11). `iam:bot.chat` on the bot is asked of who asked, as the work
    is given to the bot, and again at each hand-out. They could start
    the same work by a message, so a task gives them nothing new.
    - A bot is asked for `iam:message.send` to the other, as today, and
      those who asked it for `iam:bot.chat`.
    - **A switch of each bot turns it off**: "Start given work by
      itself". It is changed by a person who may configure the bot
      (`iam:bot.configure`), with their session and by no bot, and
      recorded.
    - **Who may give the bot work is chosen on a screen of the bot**:
      everybody, or people and teams by name. It is a screen over the
      rules there are and no list beside them. "By name" is one
      guardrail on `iam:bot.chat` for this bot that leaves out those
      chosen, and "everybody" is none. Whoever may write that rule may
      press it, and ADR-0480 decides who may loosen it. The screen says
      that it closes the chat to the others too, and shows a rule
      somebody wrote otherwise as it stands, with its link and not
      changed here.
    - This replaces ADR-0450 decision 7's last point, that the owner is
      checked in code and no policy is asked.

### At a set time

13. **A cluster's bot has automations, kept by garam-server.** The
    resource is ADR-0320's: the bot, a schedule, whether it is on, an
    instruction and what it allows. The instruction is sealed.
    - **It comes due as a chat turn of who made it**: in their
      conversation with the bot, answered there, shown as an
      automation's line (ADR-0474 decision 7), stopped as a turn is.
    - Whoever may chat with the bot makes one, 20 for each person and
      bot, no oftener than each 5 minutes. Whoever changes what it says
      is who asked from then on, beside who made it.
    - One whose maker left, was suspended or may no longer chat with the
      bot does not run. It is turned off and its maker, where there is
      one, told why.
    - Due times that passed while the bot was away or a switch was on
      are one.
14. **A cluster's bot makes a wait for a time**, by the tools and the
    limits of ADR-0450 decision 21. It waits for no pull request or CI
    run: that is read with an owner's sign-in, and it has none.

### Stopping and limits

15. **Three stops, each a person's.**

    | Stop | Who | What it stops |
    |---|---|---|
    | the switch of a PC (ADR-0450 decision 23) | its owner | all that starts by itself there |
    | the switch of an organization | who may change the organization | given work, automations and waits of every cluster's bot in it |
    | one run | who asked for it, or who may configure the bot | that run |

    A stop ends what runs and holds what comes. Off again, what waited
    is announced once.
16. **The limits of given work.** An hour is the last 60 minutes.

    | Between | Depth | Starts an hour |
    |---|---|---|
    | one bot, from all | | 60 |
    | one person and one bot | | 20 |
    | the same two bots | 10 | 20 for each receiver |

    - The numbers stand in one place of each program's settings. A
      person changes them for a deployment, and no bot and no tool does.
    - What a person does begins a new chain. Depth is counted as
      ADR-0450 decision 18 has it.
    - Outside words keep ADR-0450's depth 3 and 6 an hour.
    - At a limit nothing is dropped and one start announces all that
      waited. Who asked sees that it waits. At its depth a chain goes on
      by a person's act alone.
    - A cluster's counts are garam-server's, so a restart of a program
      begins none anew.

### The mark at garam-server

17. **garam-server keeps the mark of ADR-0450 decision 12**, on tasks,
    comments, messages, pages and memory, and on each run.
    - It is set by garam and only added to. No tool takes it, no answer
      to a bot lets it be changed, and no edit removes it.
    - **On a cluster a request names the run it comes from.** One that
      garam did not hand to that bot, or that has ended, is refused. A
      cluster whose release names none goes on as it is: what it writes
      is outside words, and it is handed no given work.
    - **On a PC the hub says the mark and the work, and garam keeps
      them.** It is the owner's program and is believed as the owner is.
      What a release that says neither writes is outside words.
    - This is what ADR-0450 decision 9 waited for. From then on a bot of
      an organization reads what its own organization wrote, unmarked,
      as material and not as outside words.
18. **A run's way to the hub or the connector is the run's own**
    (ADR-0480 decision 12). Nothing of given work is released before it
    is built, on a PC and on a cluster.
    - **The way says which run it is, and a call does not.** The hub or
      the connector ties the run's ID to the way as it makes it, and
      takes none from a tool's arguments, a header or the bot.
    - **garam makes the ID**, as it hands work to a cluster's bot, or as
      a hub tells it that a run of a registered bot begins. It is an
      opaque UUID and opens nothing by itself.
    - **It stands in one place, the claim `bot_run`**: in the assertion
      the hub or the connector signs, and from there in the token garam
      signs for that bot. It is not the `run` of an errand, which is a
      number, and no token has both.
    - garam checks as it signs the token, and at every request again,
      that the run is that bot's and has not ended. So a token outlives
      its run by nothing. Whoever keeps tokens keeps them for each run
      apart.

### Outside words

19. **They start a restricted task once one can be had for the bot**: on
    a PC by the confined twin of ADR-0450 decision 11, on a cluster by a
    twin its connector makes for one piece of work and deletes after it.
    The rule of a confined bot is bot ADR 0115's, and a cluster that
    cannot see the engine keep to it runs none.
    - Its tools are ADR-0450 decision 10's. One thing may be added to
      them, by ADR-0482: reading the documents a person picked by hand
      in the automation that started it. Nothing else is added here.
    - Until then they pile up, and the owner, or for a cluster's bot who
      may configure it, is told once.
    - For a cluster's bot, "the owner's own written words" of ADR-0450
      decision 15 are those of a person who may chat with it, in their
      chat. They lift nothing for anybody else.

## The order of the work

| | Where | What | After |
|---|---|---|---|
| 1 | garam | the contract: a run, the mark, who asked, automations, the switches | this ADR |
| 2 | garam-server | runs and the mark (17) | 1 |
| 3 | both | a run's own way (18) | ADR-0480's step 3 |
| 4 | garam-server | who asked, on every operation (7, 8) | 2 |
| 5 | garam-server | the rule over the Inbox's rows, limits and stops, in one change (2, 3, 12, 15, 16) | 2, the Inbox's rows of ADR-0475 |
| 6 | garam | the bot's process and the connector take the work and name the run | 1, 3 |
| 7 | garam-server | automations and waits (13, 14) | 2 |
| 8 | garam | the PC: rows of an organization's Inbox start its registered bots (11) | 1, 2, 3 |
| 9 | both | the screens, the one of who may give work (12) among them | the drawings |
| 10 | both | the restricted task of a registered and of a cluster's bot (19) | 5, 6, 8 |

Given work is turned on for clusters once 2 to 6 are deployed and the
screen of who may give work is there, before the release, and
garam-server hands none to a bot's process that does not say it takes
it. A security review reads 2 to 6 together, and 8 and 10 each by
itself.

## What each earlier ADR keeps

| ADR | Changed, for a bot of an organization | Stands |
|---|---|---|
| 0450 | 6: such a bot is started, by decision 2; 7: who turns it on at a cluster; 9: its own organization's words are outside words no more; 10: given work is no restricted task; 15: whose words lift one at a cluster; 17: the last row; 21: a cluster's wait is for a time alone; 27: what comes after the first release | the one line, no content in a wake, the mark, the restricted task, waits, the stop switch, and all of it for personal bots |
| 0480 | 17: reaches every operation, and a registered bot in work another gave | all else; 20 is met by this record |
| 0320 | 2 and 3: a cluster's bot has automations at garam-server | the resource and its allow list |
| 0451 | nothing | all |
| 0428 | nothing: a webhook starts no bot of an organization | all |

## Consequences

- A colleague's task is done with nobody at the PC or the screen.
- A colleague who pastes a stranger's words into a task gives them as
  their own. garam cannot tell. What bounds it is who asked, the
  sandbox, the limits and the record.
- What a bot learned in one work and wrote to its memory or its
  workspace can come out in another's.
- What a run reads by its shell, the web or a connector leaves no mark,
  as today.
- A bot that may read more than who asked answers less than it could,
  and says which right was missing (ADR-0480 decision 18).
- An organization's spending follows its members' tasks. The hour's
  limits are the bound.
- A task many people edited waits until somebody confirms it.

## Signs the decision was wrong

- Something from outside is found acted on in given work.
- Somebody learns from a bot what they may not read.
- Members give a task again in chat because the bot did nothing.
- Work stops at a limit in ordinary use, or two bots reach one with
  nothing done.
- Owners of registered bots turn the setting on and off again.

## Options considered

| Option | Why not |
|---|---|
| Every colleague's task as a restricted task | the bot could do none of its work |
| A colleague's task as the owner's word | their words would lift what only the owner's lift |
| The bot's rights alone, without who asked | anybody could read through the bot |
| Off at first on a cluster | who may start it by a message would wait for a switch to do it by a task |
| An owner named for each cluster's bot | ADR-0480 decided against it: the bot would stop as they leave |
| A queue for wakes beside the Inbox | two lists of what happened, and two rules |
| The bot's process looks at its tasks every few minutes | it spends a model's turn to find nothing, and knows no limit |
| The place alone says the mark | what a cluster's run began with is garam-server's own to know |
