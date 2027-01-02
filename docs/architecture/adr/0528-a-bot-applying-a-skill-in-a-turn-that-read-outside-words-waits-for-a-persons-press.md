# ADR 0528: A bot applying a skill in a turn that read outside words waits for a person's press

> Status: accepted, not built; amends
> [ADR-0480](./0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
> (decision 18, that no confirmation is added where a turn read outside
> words)
> Date: 2027-01-02

## Context

A skill is text an organization's bots follow. ADR-0480 lets a bot with
the right apply one without asking, and adds no confirmation where the
turn read outside words
([ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)).
A turn misled by such words could then hand them on to every bot that
follows the skill.

## Decision

1. **In a turn that carries the mark of outside words, a bot's step that
   puts a skill's text before more bots waits for one press of a
   person.** The turn may be one a person wrote in a chat. The steps:
   - applying a skill, a new version of it or an earlier one,
   - widening who receives it, or switching it on again,
   - adding a public skill to the organization.
2. **A turn without the mark goes as ADR-0480 says.**
3. **Nothing else is held.** Switching a skill off, taking receivers
   away, writing or editing a skill's page, and listing, reading and
   following the skills a bot receives go on, marked or not.
4. **The wait is the request ADR-0480 decision 18 has, answered
   "once".** No second way of holding is built.
   - Who presses may do the step themselves, and is asked of that right
     again at the press.
   - It shows what is applied, to whom, and that it follows a reading of
     outside words. It recommends no answer and selects none.
   - The press applies the text and the receivers that were held, or is
     refused where either has moved. It works once.
   - No answer lets later steps through: "always" is not offered.

The pull request that gives a bot a tool for these steps carries the
code that holds them and a test for each rule above that fails without
it.

## Rejected alternatives

- **Holding every step of a skill a bot takes.** ADR-0480's owner chose
  permission without a press, and a turn that read nothing from outside
  gives no new reason to ask.
- **Holding the writing of a skill's page.** A written page reaches no
  bot until it is applied, which is where the press stands.
- **A guardrail that keeps bots from applying skills.** It is there for
  an organization that wants it, and it leaves every other one with no
  press at all.

## Consequences

- A bot that read outside words can still prepare a skill and cannot
  spread it alone.
- One who asks a bot to apply a skill after it read a web page or a
  colleague's mail presses once more.

## Signs the decision was wrong

- People press such requests without reading them.
- Nearly every turn that applies a skill carries the mark.
