# ADR 0415: an errand runs in a hidden bot of its own, on a personal plan or a key behind the gateway, and says in a line why it cannot

> Status: accepted; supersedes in part ADR-0398 (the sign-ins of
> decision 12's table)
> Date: 2026-12-24

## Context

ADR-0398 decided that a person's bot does a task of theirs, in a
workspace of the task and the bot, and left to the build how the PC
holds that workspace and which sign-ins pass the checks of its decision
12. bot ADR 0115 answers the second: the daemon runs a confined bot on a
login the engine itself calls `max` or `pro` and on a key behind the
model gateway, and has every other wait, since an organization's
settings are its own to send and what they bring is not known.

## Decision

1. **An errand is done by a Bot of its own at the daemon.** It is
   confined (bot ADR 0115), takes the owner's bot's role, soul,
   instructions, skills, engine, models and accounts as they are at each
   run, and is given no other field of it. It is stopped between runs.
   It carries a mark, and no list of the owner's bots shows it.
2. **Its sign-ins are the daemon's to judge, before each run.** The
   sign-ins of ADR-0398 decision 12's table are narrowed to bot ADR
   0115's. The hub reads the daemon's reason and knows no plan. A reason
   it does not know holds the errand back, and so do a daemon that has
   no confined bot and a PC in developer mode.
3. **A bot that cannot is listed and cannot be picked, with one plain
   line of why**, as a Codex bot is. An errand given to it, from another
   device or before, waits at garam with the same line and is taken once
   the reason is gone.
4. **The Bot has a copy of its own of each model key** the owner's bot
   is given, at the gateway, and no other secret. The copies follow the
   owner's bot, so a key taken back is gone from both. They are there
   before the Bot is declared: one the gateway holds no key for would
   run on the login.
5. **A run's token opens its errand alone.** It is asked for with a key
   made for the run and held in memory, and no call of a run is made
   with the token the bot has otherwise. Where the hub cannot tell
   whether a call of a tool is an errand's, it answers nothing.
6. **The passage a bot asked to copy stays on the PC.** The hub keeps it
   beside the workspace and shows it to the owner there. garam is told
   its length and the skill. What the owner lets is that passage alone.

## Consequences

- The errand's rules are the daemon's and garam's to hold. The hub adds
  the start, the tools and the check for copied words.
- A key's limits count for each copy, so an errand has the bot's limit
  once more. The usage shown for the bot is of both.
- A paused bot does errands: pausing holds back what comes to it by
  itself, and an errand is its owner's press. One switched off at garam
  does none.
- A bot that says it waits for something ends its run, and only its
  owner's press goes on with it.
- People on a company's plan can give no task to their bots yet.

## Signs the decision was wrong

- People ask why a bot they see at work is on no list.
- Most who press meet the line about a company's plan.
- An errand is found to have run on a login where a key was given.
