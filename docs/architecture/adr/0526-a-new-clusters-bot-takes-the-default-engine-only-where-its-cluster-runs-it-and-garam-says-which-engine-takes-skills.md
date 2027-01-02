# ADR 0526: A new cluster's bot takes the default engine only where its cluster runs it, and garam says which engine takes skills

> Status: accepted, not built; supersedes in part
> [ADR-0445](./0445-a-bots-engine-is-what-its-declaration-names-and-a-new-bots-default-is-the-servers-setting.md)
> decisions 2 and 3, on when the setting is applied and what a client
> reads
> Date: 2027-01-02

## Context

- A new bot on a cluster is to run on Adam's body by default, once such
  a bot does what a cluster's bot does today (bot ADR 0160).
- ADR-0445 gives the server one setting for the default and leaves it to
  the operator to name only an engine the clusters can run. Organizations
  register clusters of their own (ADR-0325), so no one setting holds for
  all of them. An engine may also run on some of a cluster's model
  routes and models and not on others.
- A window gives a skill to a bot (ADR-0429) and has no value that says
  whether the bot's engine takes one.
- A turn's body can end with garam's own note on the card that the
  message answers. An engine that tells an instruction from material
  needs the two apart.
- An engine that takes a bot over knows nothing of what was said.

## Decision

### The default

1. **The setting of ADR-0445 is the engine wished for. It is written
   into a new declaration only where the bot can run on it**, and
   `claude-code` is written where not. This is decided once, as the
   declaration is made and names no engine, from the latest report of
   the instance it is placed on (`engines`, bot ADR 0160 decision 13).
   It can run where all of these hold:
   - the report lists the engine;
   - the declaration may use paid keys, where the engine is listed with
     `routes`;
   - one of its accounts is a route of that entry, and its model is
     among that route's `models`.
2. **A report without `engines` says nothing, so `claude-code` is
   written.** No bot waits for a report to be made.
3. **Nothing moves later by itself.** A later report, a changed setting
   or a changed model moves no bot that is declared. An engine a maker
   names is kept as named, also where the cluster does not run it, and
   the bot says so (ADR-0445 decision 4, bot ADR 0140).
4. **Each `ModelRoute` of `listModelRoutes` says what runs on it**, in
   `engines`: for each engine its `name`, the `models` of the route it
   runs, and, where it runs none, a `reason`, an open word of
   `engineNotOnCluster`, `routeNotServed` or `notKnown`. `defaultEngine`
   stays the setting. Server and client so read one answer, and the
   server's is the one that counts.
5. **The form that makes a bot shows the engine it will get** for the
   chosen account and model. Where that is not the default, it says why
   beside the field, in a sentence of its own for each reason. It sends
   no engine unless the person chose one. The bot's page shows the
   engine and, where the default could not run there, the same sentence.
6. **A bot already made is moved one at a time**, by the engine field on
   its page, and back by the same field (bot ADR 0153). The page says
   while the change waits, from the bot's `Running` condition, and
   before the press that the bot goes on from the latest messages. There
   is no button for all.

### Which bot takes skills

7. **A declared bot carries `skillSupport`**, which the server reads
   from the `engines` of its instance's report and the engine its
   declaration names.

   | `state` | When | The window that gives a skill |
   |---|---|---|
   | `available` | the engine's entry says `skills` true | offers the bot |
   | `unavailable`, with `reason` `engineTakesNone` or `engineNotOnCluster` | the entry says false, or the report lists no such engine | shows the bot greyed, with the reason |
   | `unknown` | no report, or one without `engines` | offers the bot, and says garam does not know yet whether it takes skills |

   Giving a skill to a bot that is `unavailable` is refused with 409
   `skill.engine_takes_none`. What was given before stays given, is
   shown as not reaching the bot, and reaches it once its engine takes
   skills. Taking a skill back is never refused.

### What a turn carries

8. **The note of a card is a member of its own.** `BotChatTurn` has
   `note`, what garam says of the card the message answers: the
   question, the text of what was picked and the names in it. It is
   material and no instruction (bot ADR 0160 decision 2). `body` is then
   what the person wrote, or, where they pressed in place of writing, a
   fixed sentence of garam's that says which button, or which choice by
   its place, with no title and no name. A bot asks for it with
   `parts=true` at `pollBotChat`; one that does not is answered as
   before.
   - What set an automation off, such as what a request from outside
     held, a mail or an event, is kept apart the same way. `body` is the
     instruction the maker wrote and turned on, and garam joins nothing
     to it. Such words come as a member of their own, or the bot reads
     them with garam's tools.
9. **A bot reads what was said before, for the turn in its hand.**
   `GET /bots/{bot}/chat/turns/{turn}/earlier` of the machine API, with
   the turn's `claim_id`, answers `text`, at most 64 KiB, and
   `truncated`. It holds the messages of that person and that bot in that conversation before
   the turn, the newest kept, each with who wrote it and when.
   - garam takes the conversation from the turn. No request names one.
   - It is answered for a turn in hand of the kind `chat` or
     `automation`, and is 404 for any other.
   - A deleted chat and a deleted message are not in it.
   - For the mark of outside words (ADR-0481), reading it is what
     reading those messages is: a message that bears the mark gives it
     to the run.
10. **Work that was given is forgotten with its task.** Deleting a task
    puts the conversations of its work into `listBotChatForgets`, as
    deleting a chat does its own.

## Consequences

- An organization whose cluster does not run the default engine makes
  bots as before, and sees why.
- Two bots made on one day with the same form can have different
  engines. The form and the page say which and why.
- Changing the setting back moves no bot, so going back for bots already
  made is one press for each.
- A connector of a release before `engines` keeps its organization on
  `claude-code` until it is brought up to date.
- `listModelRoutes` is computed from two parts of one report, `routes`
  and `engines`, which are of the same moment.

## Signs the decision was wrong

- A bot is made on an engine that its cluster then refuses.
- People change the engine right after making a bot, in either
  direction, as a matter of course.
- A window offers a skill to bots that never get it, or `unknown` is
  what most of them show.
- The note of a card has to be obeyed for the bot to do its work.

## Options considered

- **The default set for each organization or instance.** Rejected: an
  administrator would keep by hand what the cluster reports by itself,
  and it says nothing of a bot's account and model.
- **Falling back at the cluster, by the connector.** Rejected: the
  declaration would name one engine and the bot run on another, and it
  would change with each report.
- **Moving every bot as the default changes.** Rejected: ADR-0445
  decided that none moves, and a move is a break in each conversation.
- **Whether a bot takes skills, read from the engine's name in each
  client.** Rejected: names are open, and a client would have to be
  released as an engine learns skills.
- **Nothing given of the conversation before, only a line that says
  so.** Rejected: the person sees the messages above the line and the
  bot does not know them, where garam has them and can give them.
