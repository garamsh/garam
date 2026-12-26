# ADR 0401: A personal bot's record holds a display name, which is what people read as the bot's name and decides nothing

> Status: accepted; adds to ADR-0398 (decision 15)
> Date: 2026-12-23

## Context

- The desktop app declares a personal bot to garam by its ID on the PC,
  which is made from the name its person typed. A name written in a
  script the ID cannot hold becomes `bot`, `bot-2` and so on.
- garam shows that `name` wherever a bot wrote for somebody (ADR-0398),
  so others, and the owner on another PC, read "bot-2 wrote for Sam".
- `name` with `pc` is how a PC finds its bot's record again, so it
  cannot become the typed name.

## Decision

1. **A declaration may carry `displayName`, and `PersonalBot` answers
   it.** It is 1 to 100 characters, and a garam refuses with 400 one
   that starts or ends with white space, or holds a control character or
   a character that reorders the text around it.
2. **Where garam shows a personal bot's name to people, it shows
   `displayName` where the record has one and `name` otherwise**: on an
   errand, on what the bot wrote and in the history of it, and on
   anything else it sends or lists under the bot's name. A version keeps
   the name as it was read when it was written.
3. **Nothing is found, matched or decided by it.** A bot is its GRN, and
   a PC finds its record by `name` and `pc`.
4. **A declaration sets it to what it carries, and removes it where it
   carries none.** A person who renames a bot has it declared again.

## Consequences

- The name is its owner's words and is read by whoever reads what the
  bot wrote, the people who read its `name` there today.
- Two bots may be shown alike, as two people may; their GRNs differ.
- A desktop or a garam of before shows `name`, as it did.

Rejected: sending the typed name as `name`, which would no longer find
the record a PC declared before, and would make a rename a new bot; and
a name drawn by each screen from the PC, which other people do not have.

## Signs the decision was wrong

- A screen or a server is found to choose a bot by its `displayName`.
- A bot is shown as one person or another bot, and is taken for them.
