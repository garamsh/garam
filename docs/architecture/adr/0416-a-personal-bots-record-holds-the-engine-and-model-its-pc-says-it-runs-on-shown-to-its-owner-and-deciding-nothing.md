# ADR 0416: a personal bot's record holds the engine and the model its PC says it runs on, shown to its owner and deciding nothing

> Status: accepted; adds to ADR-0398 (decisions 15 and 16) and ADR-0403
> Date: 2026-12-24

## Context

The list of a person's own bots has a column for the AI each runs on,
and ADR-0412 says what a screen says there. The desktop knows it of the
bots of its own PC. The web reads a personal bot's record, which holds
nothing of it, so the web's list had no such column. The bots of an
organization's registrations already carry what their PC reported
(ADR-0394).

## Decision

1. **A declaration may carry `ai`: the engine by its catalog ID, and the
   model where one is set.** `PersonalBot` answers it, to the owner
   alone. A declaration sets it to what it carries and removes it where
   it carries none, as it does `look`.
2. **No company is kept.** No screen says one (ADR-0412).
3. **A PC declares it with the rest**, and declares again a record that
   does not show the engine and the model the bot runs on.
4. **Nothing is found, matched or decided by it.** It is the PC's word,
   which garam cannot check.

## Consequences

- The web lists a person's bots with what each runs on. A bot whose PC
  has declared none, a PC of before among them, is listed with none.
- A change of model shows on the web once the PC next binds its bots.

Rejected: reading it from the bot's declaration, which a personal bot
has none of on garam; and an operation of its own, as a registration has,
where the declaration already says what the record shows of a bot.

## Signs the decision was wrong

- A person reads on the web a model their bot no longer runs on, and
  acts on it.
