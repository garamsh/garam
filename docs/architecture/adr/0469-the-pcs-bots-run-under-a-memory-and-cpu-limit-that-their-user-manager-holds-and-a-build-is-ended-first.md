# ADR 0469: The PC's bots run under a memory and CPU limit that the user manager holds, and a build is ended first

> Status: accepted, not built
> Date: 2026-12-28

## Context

- **A bot's work at a Linux PC** runs in a unit of the person's user
  manager, `garam-bot-runner@<id>.service` in `garam-bots.slice`, which
  holds the sandbox, the engine and every process they start; a bot's
  browser has such a unit of its own
  ([ADR-0395](./0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)).
  A sandbox can write no control group, so nothing in it leaves its
  unit's.
- **Nothing bounds it.** The host sandbox records a workspace's
  `resources` and applies none. The container provider applies them.
- **One bot's large build** can take the memory and the cores from the
  other bots, the app and the desktop.
- **What was measured** on 2026-12-27: ten bots on a small model, each
  with a short piece of work, took 736 MiB at the most, an idle bot
  24 to 28 MiB. No bot ran a large build.
- **What a user manager can do without root.** It sets `MemoryMax`,
  `MemorySwapMax`, `CPUWeight`, `CPUQuota` and `TasksMax` on its own
  units, where the system delegates the `memory` and `cpu` controllers
  to it. A process may raise its own `oom_score_adj` with no right.

## Decision

### What is bounded

1. **The unit is the bound.** A runner unit's control group holds
   everything its bot started, what detached itself among it. A bot's
   turn is not bounded apart from the bot: between turns its engine is
   gone.
2. **Every workspace the host sandbox runs has it,** an errand's and a
   confined Bot and a restricted task
   ([ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md))
   included. A browser's unit has a bound of its own, 2 GiB.
3. **For a bot without isolation**
   ([ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md))
   **the limit is no wall.** Its unit is bounded like another's, but it
   reaches the user manager and can start a unit outside it. No screen
   says otherwise.
4. **A container's bot keeps the limit of its `resources`.** Its
   containers are the engine's, outside `garam-bots.slice`, so the
   limit for all bots does not count them.
5. **The daemon, the app, `sluice` and the daemon's per-bot children are
   not bounded.** They are what stays.

### The numbers

6. **All bots together** may use half of the PC's memory, which is the
   one number the owner sets. **One bot** may use half of that, at least
   4 GiB and never more than the whole:

   | PC | All bots | One bot |
   |---|---|---|
   | 8 GB | 4 GB | 4 GB |
   | 16 GB | 8 GB | 4 GB |
   | 32 GB | 16 GB | 8 GB |
   | 64 GB | 32 GB | 16 GB |

7. **Swap** is at most a quarter of each memory limit. A build that goes
   on into swap slows every program on the PC, so it is ended instead.
8. **CPU is shared by weight and capped for one bot.**
   `garam-bots.slice` has `CPUWeight=30` against the 100 of the app, the
   daemon and the person's programs, so bots take what those leave. One
   bot has `CPUQuota` of half the PC's cores, at least two. A runner has
   `TasksMax=4096`.
9. **A bot that states `resources` of its own** in its declaration is
   held to the lower of those and the PC's. The class's size is not a
   statement of the bot's.
10. **The owner changes it in Settings › This PC,** one line: "Bots may
    use up to [ ] GB of this PC's memory". The daemon keeps it and sets
    it on the slice and the units as they run. An isolated bot reaches
    neither.

### How it is put on

11. **The daemon sets the properties on the user manager**
    (`systemctl --user set-property --runtime`) at its start, when a
    runner starts and when the number changes. No root, no polkit
    action and no change to the system's units.
12. **Where it cannot, bots run without a limit and garam says so.** That
    is a user manager with no `memory` controller delegated, a daemon
    that starts its runners as its own children, and a property the
    manager refuses. Settings shows in place of the number "This PC does
    not let garam limit what bots use" and why. A missing `cpu`
    controller alone leaves the memory limit on, and is said too.
    Refusing to run bots there would take a working PC away for a bound
    it never had.

### What ends first

13. **The kernel ends one process, not a bot.** Runner units keep
    `OOMPolicy=continue`, and no control group of a bot is one the kernel
    or `systemd-oomd` ends whole: `ManagedOOMMemoryPressure` stays
    unset.
14. **The order is set by `oom_score_adj`, above size.**

    | Ended | What | `oom_score_adj` |
    |---|---|---|
    | first | the commands an engine runs, a build among them, and a browser | 900 |
    | then | the engine and what else is in a bot's unit, so a turn | 500 (`OOMScoreAdjust` of the unit) |
    | last | the daemon, the app, the desktop, so the chat | as the system set them |

    An idle bot holds tens of megabytes beside an engine's hundreds, so
    it is ended after a working one, and no mechanism is made for it.
15. **The commands get their score from a wrapper the adapter names to
    the engine**, for Claude Code `CLAUDE_CODE_SHELL_PREFIX`. An engine
    with no such setting keeps one score for its commands and itself,
    and there the largest is ended.

### What the bot and the person see

16. **The bot.** The wrapper says after a command that was killed that it
    may have run out of memory, names the bot's limit, and says to run
    it with fewer jobs. The sandbox has the limit in an environment
    variable.
17. **The person.** The runner reads its unit's `memory.events`, which
    the sandbox cannot. On a new end it tells the daemon, and the chat
    shows one line for the turn: a program of the bot was stopped, and
    whether it reached the bot's limit or all bots' together.
18. **A turn that the end cut off fails with that reason,** not as a
    lost connection. A wake of such a turn waits and doubles as other
    failed wakes do (ADR-0450).

### Large builds

19. **No queue.** The limits and the weights hold one build and two, and
    nothing a bot must remember to call. A queue would be a tool that
    every build has to be put through, with waits across turns and a
    holder that dies. It is taken up where the chat lines of decision 17
    show bots ended by the limit for all together, or where the measure
    below fails with the limits on.

### Other systems

20. **Nothing here stops macOS or Windows.** The setting and a bot's
    `resources` are bytes and cores, and putting them on is the runner's.
    Windows has Job Objects for a process tree; a Mac has no such bound
    for one, and a virtual machine takes the size as the container
    provider does.

## Order of building

Each step is a pull request.

1. **The bound.** The delegated controllers are read, the numbers
   computed and set, and the place says whether limits are on and why
   not. Tests: the table of decision 6, the calls made to a stand-in
   `systemctl`, and on a runner of CI a unit of small size in which a
   process that passes it is ended and its parent lives.
2. **The order and the words.** The wrapper, the unit's score,
   `memory.events` and the chat line. Test: under one small limit, a
   small command and a larger process that stands for the engine; the
   command is the one ended, and removing its score fails the test.
3. **The line in Settings.**
4. **The measure,** below, as a script that is run on a PC before a
   release and not a gate.

**The measure of "one bot's build does not slow the others or the PC".**
One bot runs a load that compiles on every core and passes its memory
limit. Beside it, against the same PC with that bot idle:

- a second bot's fixed command takes at most 1.5 times as long;
- a timer of 50 ms outside `garam-bots.slice` is late by under 100 ms in
  99 of 100;
- `memory.pressure` of `app.slice` shows `full avg10` under 1;
- and the same run with the limits off fails at least one of these.

## Consequences

- A build that needs more than a bot's limit fails on a PC where it
  passed before. The bot says so and the owner can raise the number.
- A bot's build sees every core of the PC while it has the time of half,
  so it may start more jobs than it can feed, and each holds memory.
- **Disk is not bounded.** A user manager is not given the `io`
  controller by default, so a bot that writes without end still slows
  the PC.
- Where bots together reach the limit, the kernel ends the largest
  command of any of them, which may not be the bot that grew last.

## Signs the decision was wrong

- Owners raise the number to the whole PC so that ordinary builds pass.
- Bots are ended by the limit for all together in ordinary use.
- The PC stutters with the limits on, by disk or by the number of jobs.

## Options considered

- **A limit on each turn,** by a scope per command. The sandbox reaches
  no user manager, and a turn has no process of its own to bound.
- **`MemoryHigh` below the maximum.** It slows a group instead of ending
  in it, and a build that cannot free memory then stalls with no word.
- **`systemd-oomd` on the slice.** It ends a whole unit, so a bot with
  its conversation, not the build.
- **A queue for large builds** (decision 19).
- **Binding each bot to a few cores,** so that a build counts fewer. It
  leaves cores idle while one bot works alone.
