# ADR 0155: A cluster uses a company's connection or secret only in a run garam says stands, and ends one that does not

> Status: accepted; what is asked about a run that uses nothing of a company's amended by ADR 0159
> Date: 2027-01-02

Decided for garamsh/garam#4143. It is the connector's part of garam-server ADR-0475 decision 11.

## Context

- garam ends a run of a bot by itself: a person stops it, the bot's setting is turned off, or one who asked for it leaves. The bot's process hears of it at its next report, and a process that hangs hears nothing.
- garam refuses what it is asked for a run that ended. A token it gave before is used on, and so is an app connection's, which garam is asked for with no run.
- The egress gateway keeps a run's token a minute, and the connector hears of no use meanwhile (ADR 0149 decision 17).

## Decision

1. **The connector asks garam whether the run stands before each use**: a call of a connection's tool, the reading of how one ended, and each token of a run the egress gateway asks for, be it a service's, an app connection's or a body's tool. It asks `getBotRunState` as the cluster, and takes the answer for 10 seconds from when it asked. The uses that come while it asks wait for that one answer. A use in no run is asked about nowhere, as before.
2. **While a gateway may use a token of a run, the connector goes on asking**, so that no word is older than 10 seconds there either. The token's life stays a minute, and is no longer for an app connection's where garam gave the run no name: the gateways drop it as that run's way ends, and it is never the next run's.
3. **Any answer but that it stands is no.** One that garam refuses, as it does of a run that is not that bot's there, is its word, and a refusal without the body of garam's own is somebody's before it, which says nothing of the run. Where garam answers nothing that says so, it is asked again for 8 seconds.
4. **On a no the use is refused and the run's way ends**, and the gateways are told to drop its tokens. Until the bot's process ends the run or opens a way again, no token is asked for the bot at all: what is left of the run would ask as one of no run.
5. **Its processes have 30 seconds to be ended by the bot's process**, which shows as the end of its way or the opening of the next. After that the connector stops the bot's workspaces, where every process of a run is, and keeps their data. It looks before each whether the run is still what is left, and gives each bot's stop 30 seconds beside the other bots' asking. The bot's process has its workspace started again as it next acquires it. Thirty seconds is how long garam leaves a run it told to stop.
6. **No way is opened again for a run garam said does not stand**, which is refused with a code of its own, `run_over` (interface 7 release 0.23.0). The bot's process then ends the message in hand as a stopped one, gives it to the engine no more, and serves the workspace for the next. Refused as anything else, the workspace would wait for a way that never comes. One of which garam said nothing may be opened again, and is asked about at its next use.

## Consequences

- A garam that answers nothing for 8 seconds ends each run that uses a connection then, as garam-server ADR-0475 has it. What a person said in a chat is not answered then, so garam gives it again. Work given in a task, an automation and a wait end as cut off, since they may have acted, and a person starts them again.
- A run that uses nothing of a company's is asked about nowhere, and ends as garam tells its process.
- What is known of the runs is in the connector's memory alone. One that starts again holds no way, and asks anew.
- **The servers a Bot's declaration names as tools are not asked about.** The place's tool proxy calls them, a process of its own that knows neither garam nor the run. Their calls end with the run's processes.
- garam names a run only since it answers `getBotRunState`, so a connector of this release asks no garam of before it.

## Declined

- **A token's life of 10 seconds.** It needs no asking on, and costs garam an exchange each 10 seconds of use. It also has each gateway's clock agree with the connector's within a few seconds, where a minute forgives more.
- **Ending the processes at once.** A process that ends its run as it should is almost always there first, and a workspace stopped under it takes the next message longer to begin.
- **Having the bot's process ask.** It is what hangs, and it runs code the place does not trust beside the harness's.
