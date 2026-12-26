# ADR 0444: The desktop holds a model key's limit of a day itself, from the use it keeps, and the limit of requests a minute goes

> Status: accepted; supersedes
> [ADR-0304](./0304-the-desktop-reads-the-llm-gateways-usage-and-limit-events-from-mvmds-event-log-and-shows-each-bots-model-usage-of-a-model-key-as-information.md)
> in part (decisions 1 and 3 for limit events, 4, and 6's second
> sentence) and
> [ADR-0314](./0314-the-desktop-keeps-a-model-key-for-each-bot-given-it-as-an-llm-secret-of-mvmds-machine-api-and-the-daemon-hands-the-bots-engine-the-llm-gateway-and-a-placeholder-drawn-for-its-machine.md)
> in part (the limits in the llm secret)
> Date: 2026-12-27

Append-only: once merged, the body below is not rewritten. A fact later
found wrong is corrected in an appended note, not edited out; a revised
decision is a new ADR that supersedes this one.

## Context

A person may let a bot use a model key for so many tokens a day and so
many requests a minute. They set it to keep what the bot spends bounded.
The desktop gave both limits to the PC's egress gateway, `sluice`, which
counted in memory and refused a request past one.

The gateway holds no limit from `v0.1.0-dev.8` on
([ADR-0442](./0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)):
a count that begins anew with each start of a gateway is no budget. It
goes on recording what is used. An update of the app must not take a
person's limit away without a word.

## Decision

1. **The app holds the limit of a day.** It counts the tokens in and
   out that each bot used of each key, every model together, by the day
   in UTC, and the app says when that day ends by the PC's clock. Once the count is at the limit, the key is left out of what
   the gateway may put in for that bot and for the errands it does. It
   is put back once the day is over or the person raises the limit.
2. **The bot runs on.** The daemon is told of the key as before, so no
   workspace is started again for it. The bot's requests to its model
   are refused, and the bot and its errands show that the day's limit is
   used up, as they did.
3. **The count is kept in `hub.db`,** with how far the gateway's records
   are in it. An app that starts again leaves a key that is used up out
   of the first table it gives. No record is counted twice. The last
   seven days with a count are kept, so a clock that went ahead and came
   back finds the count of its day.
4. **Every gateway a bot may still use is read:** the one in use, and
   one of before with a connection still open.
5. **Where the use cannot be read, no key is taken for it,** and the
   secrets screen says so on each key that has a limit. A key that was
   already known to be used up stays out.
6. **The limit of requests a minute goes.** The app offers and shows it
   no more and gives the gateway none. The number a person set stays in
   `hub.db`, which a version before this one reads where it takes over.
7. **A count of what a bot used enters no plan limit,** as before.

**When it holds.** The limit holds a little over two minutes after it is
reached, at the latest. The gateway bundles its records by the minute:
it gives those of a minute once a minute, after that minute is over. The
app reads them every ten seconds. Requests that begin before then are
carried, whatever they use.

**While no app runs.** The gateway goes on without the app for up to two
minutes while the app is replaced, and ends when the person quits the
app. What is used in those two minutes is counted by the app that
follows, and no key is taken until it has read it.

## Consequences

- A bot may pass its limit by what it uses in those minutes. A person
  who needs a bound to the token sets one at the provider.
- What a gateway had not given when it ended is not counted: the last
  one or two minutes before the person quits the app.
- The day of the update begins at zero, since a version before kept no
  count.
- A key spent for the day answers a bot's request as one it was not
  given, and no longer as one that may be tried again later.
- A model API that slows a bot down for too many requests a minute does
  so itself. The app does not.

## Signs the decision was wrong

- People find a bot far over its day's limit.
- A person asks for the limit of requests a minute again, for a key that
  other programs of theirs share.
- The secrets screen says often that the use could not be read.

## Options considered

- **Take both limits out.** A person who set one to bound what they
  spend would lose it with an update.
- **Read more often to hold it sooner.** The gateway gives its records
  once a minute, so nothing is gained below ten seconds.
- **Give the daemon a reason of its own for a key that is used up.** The
  daemon would stop the bot and start it again each day, and a daemon of
  before would say that the bot may not use the key.

## Note, 2026-12-27: a spent key is paused, and some use is not in the count

`sluice` `v0.1.0-dev.9` can pause a key in its table. Where decision 1
leaves a spent key out of what the gateway may put in, the key stays in
the table, paused until the day ends. The gateway sends none of its
requests on, as before. It now answers them 429 with why, and no longer
as a key the bot was not given, which the third consequence says. The
chat says it too, on a message whose task fails for no other reason that
the daemon knows.

The gateway also says of how many requests it could not read the tokens.
Those are not in the count, so the count is the least a bot used, and
the secrets screen says of how many requests that is.
