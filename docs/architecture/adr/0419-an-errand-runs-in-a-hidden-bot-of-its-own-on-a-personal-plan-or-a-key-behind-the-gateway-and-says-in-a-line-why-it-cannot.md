# ADR 0419: an errand runs in a hidden bot of its own, on a personal plan or a key behind the gateway, and says in a line why it cannot

> Status: accepted; supersedes in part ADR-0398 (the sign-ins of
> decision 12's table, and decision 14's "one press is one run": two
> runs that ended go on by themselves, decision 4 here)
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
   It carries a mark, and no list of the owner's bots shows it. It works
   in the host sandbox, and a bot of another kind of workspace does no
   errand yet.
2. **Its sign-ins are the daemon's to judge, before each run.** The
   sign-ins of ADR-0398 decision 12's table are narrowed to bot ADR
   0115's. The hub reads the daemon's reason and knows no plan. A reason
   it does not know holds the errand back, and so do a daemon that has
   no confined bot and a PC in developer mode.
3. **A bot that cannot is listed and cannot be picked, with one plain
   line of why**, as a Codex bot is. An errand given to it, from another
   device or before, waits at garam with the same line and is taken once
   the reason is gone.
4. **A bot its owner paused does none.** Its errands wait, and the line
   that says so has a button that starts it. A bot paused, or deleted,
   while it does one has the run cut at once: what it wrote stays,
   nothing is written after, and it goes on in its workspace by itself
   once its owner starts it again, wherever they do. A run that a day's
   limit ended goes on by itself too, on the next day by UTC or once its
   owner changes the limit. What was used is counted while the app runs
   alone, so when the run ended is kept with the limits of then, and an
   app started again does not use the limit up once more. Both go on
   within 7 days of the run's end, as long as decision 14 of ADR-0398
   has a pick wait. Every other run waits for its owner to start it.
5. **An errand reaches its bot's own model keys, by a link to that bot's
   LLM socket**, and no other secret. A limit the owner set on a key is
   for all the bot uses, and the gateway counts by the workspace a
   request comes from, which the link makes the bot's. A copy of the key
   would have a limit of its own at each errand. The app makes the link
   in a folder no sandbox binds, so an errand can neither see it nor
   turn it to another bot. The LLM socket takes model keys alone: the
   bot's other secrets and the sites it may reach are at its proxy
   socket, which an errand has none of. The list of keys is there before
   the Bot is declared: one the gateway holds no key for would run on
   the login.
6. **A run's token opens its errand alone.** It is asked for with a key
   made for the run and held in memory, and no call of a run is made
   with the token the bot has otherwise. Where the hub cannot tell
   whether a call of a tool is an errand's, it answers nothing.
7. **The passage a bot asked to copy stays on the PC.** The hub keeps it
   beside the workspace, with the ID of garam's question about it, and
   shows it to the owner there. garam is told its length and the skill.
   The owner's answer lets the passage of that question alone.
8. **What a bot says it waits for is asked of its owner.** garam takes a
   run it hears nothing of for 10 minutes for one that broke off, so a
   run cannot stay at work until something happens elsewhere.

## Consequences

- The errand's rules are the daemon's and garam's to hold. The hub adds
  the start, the tools and the check for copied words.
- A bad task can use up a day's tokens, and then its bot stops too until
  the day is over. The bot and the task both say that today's limit is
  used up.
- The gateway's records name the workspace and the key. What an errand
  used is therefore counted with its bot's, which keeps it after the
  errand's workspace is gone, and cannot be told apart from it.
- One switched off at garam does none either.
- A run that failed says why where the PC knows, as a limit or a key
  that is missing.
- The daemon leaves a deleted Bot's folder on the disk.
  An errand's folder is to be deleted, and never put in the trash, once
  the daemon has a way to.
- People on a company's plan can give no task to their bots yet.

## Signs the decision was wrong

- People ask why a bot they see at work is on no list.
- Most who press meet the line about a company's plan.
- An errand is found to have run on a login where a key was given.
