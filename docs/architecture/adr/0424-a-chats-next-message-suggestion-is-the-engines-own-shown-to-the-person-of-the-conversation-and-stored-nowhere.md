# ADR 0424: A chat's next-message suggestion is the engine's own, shown to the person of the conversation and stored nowhere

> Status: accepted
> Date: 2026-12-26

## Context

After a bot answers, the person is to be offered, faintly in the empty
composer, what they might say next, and to take it with Tab or, on a
phone, by pressing it. Nothing calls a model for it: only what the bot's
engine itself suggests is shown, and an engine that suggests nothing
shows nothing. A suggestion is drawn from the conversation, so it is as
private as the conversation. How a bot's process gets one from its
harness and hands it on is bot ADR 0118.

## Decision

1. **A suggestion is asked for, turn by turn.** A chat turn carries
   `suggest` and the reply that answers it may carry `suggestion`, one
   line of at most 500 bytes in which every character shows: one that
   holds what a person cannot see is dropped whole at each step, not
   cleaned. The desktop asks of its own bots by a
   message's `suggest` of interface 12. Each bot has a setting that
   stops the asking; it is on unless the person turns it off. The
   desktop keeps its own bots'; of a cluster bot it is a setting of the
   person's chat with it (`ChatSettings.suggest`).
2. **It is stored nowhere.** garam, the desktop app, the daemon and the
   bot's host hold it in memory at most, and none writes it to a
   database, a file, a log, a trace or a saved transcript. It may
   therefore be gone at any later read, and a screen then shows none.
3. **Only the person of the conversation reads it,** on the latest page
   of their own chat with the bot.
4. **The composer shows it only while it is empty.** Tab puts it in and
   sends nothing; with none shown, during composition of a Korean
   syllable, or with the `@` or `/` list open, Tab does what it did
   before. A character typed takes it away. Nothing stands for one that
   has not arrived.

## Consequences

- Claude Code makes a suggestion with one more model call, which
  carries the whole conversation, for each answer of a turn that asks.
  What that costs the person was not measured.
- A restart of a server or of a daemon forgets suggestions, and a server
  of several processes has to say how the process that is read holds
  what another took; that is the server's to decide.
- A bot on an engine with no suggestion has a composer as before.

## Signs the decision was wrong

- People rarely see one, because most bots' engines give none or the
  holder of it restarted before the read.
- A person's bill or usage limit shows the further request.
