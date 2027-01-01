# ADR 0158: A cluster's connector holds a run an automation began to the tools its maker allows

> Status: accepted
> Date: 2027-01-02

Decided for garamsh/garam#4196. It is the connector's part of garam ADR-0320 decision 6 and garam-server ADR-0475 decision 13, and amends ADR 0155.

## Context

- An automation of an organization's bot starts a run that nobody typed. Its maker chose the tools it may use, and garam answers them with whether the run stands (`BotRunState.allow`).
- The desktop's hub refuses a task's call that its automation does not allow. In a cluster the connector serves the same tools.

## Decision

1. **The connector looks at what the run allows before any other check of a call** of the tools it serves, garam's own and a connection's. A tool that is neither named nor of an output named is answered as failed, in the hub's words. One that is allowed goes on to the checks each call has.
2. **The tools of each output are listed once**, at `hubtool.AllowOutputs`. The desktop adds those it serves alone.
3. **It is garam's word of ADR 0155**, taken for the same 10 seconds, so a change by the maker holds in the run within them. A run without the list is bounded by nothing, and a request of no run is asked about nowhere.
4. **Where garam says nothing, no tool is used.** The bot is told so and may try again, and garam is not asked for its own tools again for 5 seconds. That alone does not end the run: ADR 0155 has a run end where a use needs it to stand, which a call that garam judges itself does not.
5. **The bot is listed what it may use.** Where garam says nothing, it is listed all and may use none: an engine reads its tools as it begins, and would lack them for the whole of an ordinary run.

## Consequences

- Each run that uses garam's tools is asked about, and not only one that uses a company's connection. One that garam says stands no more ends as ADR 0155 has it.
- The engine's own tools, files and commands, are not held to the list, as at a desktop. Neither is the answer in the chat, which is no tool.
- The word is the connector's memory alone, as ADR 0155 has it.

## Declined

- **Having the bot's process look at the list.** It runs code that the place does not trust.
- **Asking again at each call.** A change a few seconds sooner costs garam a request for each.
