# ADR 0134: What of garam's own skill a bot must act on stands in its instructions, and asking in the chat is a tool always sent

> Status: accepted
> Date: 2026-12-27

It adds to ADR 0111. It departs from garam ADR-0433 in what is always read.

## Context

- garam ADR-0433 gives a bot garam's own skill and reads one line of it always: that the skill is to be read where the bot is unsure.
- A cluster bot on a small model, asked to have someone choose, asked in the words of its reply. `ask_in_chat` was not among the tools ADR 0111 decision 3 always sends, so the model had to search for it first, and it did not read the skill that names it.
- Whether a bot reads the skill had no record at the connector.

## Decision

1. **`ask_in_chat` is always sent,** with the tools of ADR 0111 decision 3 and its erratum: eight in all (`harnesscontext.AlwaysLoaded`).
2. **The instructions say the points themselves,** where garam ADR-0433 has one line that points at the skill: asking a person to choose with `ask_in_chat`; `give_task` where somebody must do something and `send_mail` to only tell them; a Cowork page for what others read again; and the skill `garam` for the rest. They are four lines of at most 600 bytes (`tasktool.Instructions`), and a line stands only where the bot has every tool it names. The skill's text is unchanged.
3. **The connector logs each call of a garam tool:** the tool, the bot and its namespace, and whether it was done or refused. It logs no argument and no answer; of `read_skill` it says the skill only where it is `garam`.

## Consequences

- Every session pays for up to 600 bytes and for the schema of one more tool.
- A point is now said in two places, the instructions and the skill, and both are to be changed together.
- Whether the four lines change what a bot does is measured after a release, not by this repository's tests.
