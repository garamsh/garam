# ADR 0403: A personal bot's record holds the look it is drawn with, as names of parts, and an errand keeps it as picked

> Status: accepted; adds to ADR-0398 (decisions 15 and 16) and ADR-0401
> Date: 2026-12-23

## Context

- A bot is drawn from the character kit in `lib/design`: a body colour
  and at most one part each for the head, the face and the hands. The
  look its person chose is kept on the PC alone.
- A bot nobody decorated is drawn by its ID. The PC draws it by the ID
  the bot has there, and garam knows it by its GRN, so the two would
  draw one bot with two faces.
- An errand's bot is shown to whoever reads the task (ADR-0398), with
  its face as it was when it was picked (garam-server ADR-0395
  decisions 9 and 19).

## Decision

1. **A look is the names of its parts**: `color`, and `head`, `face` and
   `tool` where the bot has one. Each is a lowercase word of at most 32
   characters. garam keeps the words and refuses any other shape with
   400. Which parts there are is the kit's to say, so a part drawn later
   needs no change of garam. A place for a part does: garam drops a
   member of a look it does not know, and answers the look without it.
2. **A declaration may carry `look`, and `PersonalBot` answers it.** A
   declaration sets it to what it carries, and removes it where it
   carries none, as it does `displayName`.
3. **A PC sends the look it draws, the one it picked by its own ID among
   them.** Every screen then draws the bot as its owner sees it.
4. **An errand keeps the look its bot had when it was picked**, and
   garam answers it with the bot's name, on the errand and on what the
   bot did there, after the bot is deleted too. A bot decorated later
   changes no errand.
5. **Nothing is found, matched or decided by it.** A screen takes a part
   it does not know from the bot's default look.

## Consequences

- Whoever reads what the bot wrote sees the look its owner gave it.
- A screen of before shows no face, as it did. A PC of before sends no
  look, and its bots are drawn by their GRN.

Rejected: a picture, which would have to be stored, served and checked;
the look as one text, which would let anything through; and a list of
the parts in the API, by which a garam of before would refuse a bot that
wears a new hat.

## Signs the decision was wrong

- A person tells bots apart by their looks and takes one for another.
- Something is written in the names of parts that is no part.
