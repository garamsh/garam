# ADR 0469: A bot's conversation and its commands are limited apart, each command in a group of its own that is ended first

> Status: accepted, not built
> Date: 2026-12-28

## Context

- **A bot's work at a Linux PC** runs in a unit of the person's user
  manager, `garam-bot-runner@<id>.service` in `garam-bots.slice`, which
  holds the sandbox, the engine and every process they start
  ([ADR-0395](./0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)).
- **The host sandbox bounds no memory or CPU.** It records a
  workspace's `resources` and applies none; the container provider
  applies them.
- **A bot's conversation is small and its commands are not.** On one PC
  of 31 GiB and 12 cores, on 2026-12-28: 23 sessions of an engine held
  70 MiB at the median and 590 MiB at the most, and the peaks of 4,476
  builds and tests were 0.3 GiB at the median, 1.5 at the 90th of 100,
  3.0 at the 99th and 6.2 at the most.
- **An engine runs its commands itself,** also inside a turn of
  conversation, so a limit only on work handed to a queue misses them.

## What was tried

On 2026-12-28, on systemd 262, in units and scopes made for it.

- **A sandboxed process can be moved by the one who holds the unit.** In
  a unit with `Delegate=yes` and the runner unit's hardening, a process
  in bubblewrap with its own PID and cgroup namespaces connected to a
  socket; the listener read its host PID from `SO_PEERCRED` and wrote it
  into a sibling control group with a limit of 60 MiB. A process of
  100 MiB was ended there and the listener lived. The same without
  bubblewrap.
- **Claude Code 2.1.358 puts `CLAUDE_CODE_SHELL_PREFIX` before every
  shell it starts:** a command of its shell tool, one run in the
  background, a hook and a stdio tool server, each as one argument.
  Measured against a stand-in of its provider. No other engine was.
- **`oom_score_adj` outweighs size.** In a scope of 80 MiB a process of
  8 MiB at 900 was ended while processes of 30 and 40 MiB at 500 lived.

## Decision

### Two kinds of group in a bot's unit

1. **The runner unit is delegated,** and its runner makes in it one
   group for the conversation and one for each command. The sandbox
   starts in the conversation's: the engine, the adapter, the proxy and
   the tool servers garam gives the engine.
2. **A command is moved before it runs.** The adapter names a wrapper to
   the engine as its shell prefix. The wrapper connects to the runner,
   which moves the process that connected, and no other, into a new
   group; then the wrapper runs the command. Children stay in it, what
   detaches itself too. A hook and a tool server that the bot's folder
   configures are commands.
3. **What is not moved stays under the conversation's limit,** so a
   command that goes round the wrapper is bounded by the smallest one.
4. **An engine not measured to take a prefix for every command** keeps
   one group, the conversation's, with the bot's whole limit. A test
   with that engine and a stand-in provider moves it to two.
5. **Every workspace the host sandbox runs has this,** an errand's, a
   confined Bot and a restricted task
   ([ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md))
   included. A bot without isolation
   ([ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md))
   runs through the same wrapper, **and for it the limit is no wall:** it
   can start a unit outside. A container's bot keeps the limit of its
   `resources`, outside these numbers.

### The limits

6. **Every limit is a ceiling and reserves nothing.**

   | Group | Memory | CPU cores |
   |---|---|---|
   | a bot's conversation | 1 GiB | |
   | a command | 3 GiB | 2 |
   | a command the bot asks to be big | 8 GiB | 4 |
   | a bot, all its groups | 8 GiB | 4 |
   | all bots | half the PC's memory | |

   None passes the limit of all bots or the PC's cores. Commands and
   bots have `MemorySwapMax=0`, and a command ends whole
   (`memory.oom.group`). `garam-bots.slice` has `CPUWeight=30` against
   the 100 of the app and the person's programs. A browser's unit has
   2 GiB. A bot's stated `resources` lower its numbers.
7. **A bot asks for a big command** by putting `garam-big` before it.
8. **A new command waits for room.** The daemon alone decides, first
   come first. It starts one when all bots' use and its size stay within
   the limit of all bots, and the PC's available memory less its size
   stays above the reserve; and always when no bot runs a command. The
   size it asks room for is 2 GiB, or a quarter of the limit of all bots
   where that is less, and a big command's limit. A command admitted
   counts at that size for 30 seconds, until its use shows. One that has
   waited 60 seconds does not run, and says that memory is short and to
   try later. With no daemon the runner admits all.
9. **Both numbers for all bots** come from the PC: the limit is half its
   memory, and the reserve is 4 GiB or an eighth of it, whichever is
   less, so that a small PC is not left unable to start anything.

   | PC memory | All bots | Reserve | One bot | Big command | Room asked |
   |---|---|---|---|---|---|
   | 8 GiB | 4 | 1 | 4 | 4 | 1 |
   | 16 GiB | 8 | 2 | 8 | 8 | 2 |
   | 32 GiB | 16 | 4 | 8 | 8 | 2 |
   | 64 GiB | 32 | 4 | 8 | 8 | 2 |

10. **The owner changes the limit of all bots** in Settings › This PC,
    one line. A lower number than what is in use takes hold as the use
    falls, since setting it at once would end what runs.
11. **The owner may name a slice** that the bots' stand under, a setting
    of the daemon, so that what else counts the person's heavy work
    counts theirs.

### How it is put on

12. **With no root.** The daemon sets the units' and the slice's
    properties on the user manager, and the runner its groups' in its
    own delegated unit.
13. **Where it cannot, bots run without a limit and garam says so:** no
    `memory` controller delegated, no unit for a runner, or a refusal.
    Settings shows that this PC does not let garam limit what bots use,
    and why. A missing `cpu` controller leaves the memory limits on.

### What ends first, and what is seen

14. **Commands, then conversations.** A command and a browser run at
    `oom_score_adj` 700, set by the wrapper on itself; a bot's
    conversation at 300; the daemon, the app and the chat stay as the
    system set them, below both. No group is ended whole by
    `systemd-oomd`: a runner unit has `OOMPolicy=continue` and no
    `ManagedOOMMemoryPressure`.
15. **The bot** reads after an ended command which limit was reached and
    how large it is, and that `garam-big` raises it where it does.
16. **The person** sees one line in the chat: a command of the bot was
    stopped for memory, or the turn was, which then fails with that
    reason. The runner reads it from its groups' `memory.events`.
17. **A command's temporary files** go to a folder on disk in the bot's
    data, not to the sandbox's `/tmp`, which is memory.

### Other systems

18. **Nothing here stops macOS or Windows.** The numbers are bytes and
    cores, and grouping is the runner's: Windows has Job Objects for a
    process tree; a Mac has no such bound, and a virtual machine takes
    the size as the container provider does.

## Order of building

Each step is a pull request.

1. **The two groups and the limits:** the delegated unit, the wrapper,
   the computed numbers, the report of why limits are off. Tests: the
   tables; on a runner of CI a unit in which a command past a small
   limit ends and the conversation lives; the real engine against a
   stand-in provider runs every kind of shell through the wrapper.
2. **Words:** the scores, `memory.events`, the lines to bot and person.
3. **The wait for room and `garam-big`.** Test: two commands that do not
   fit together run one after the other.
4. **The line in Settings and the named slice.**

**The measure of "one bot's build does not slow the others or the PC":**
one bot compiles on every core past its command's limit. Beside it,
against the same PC with that bot idle, a second bot's fixed command
takes at most 1.5 times as long, a 50 ms timer outside the bots' slice
is late by under 100 ms in 99 of 100, and `app.slice` shows
`memory.pressure` `full avg10` under 1. With the limits off the run
fails at least one.

## Left for later

Each is added on what is met, and none changes the above.

- **A size from the last peaks of the same command.** The wait of
  decision 8 reads what is used and reserves almost nothing, so an
  estimate gains it little until it does reserve.
- Lines of their own for light and heavy commands, and room held for one
  that waited long: a big command can wait behind small ones and give
  up.
- Ending what a command left running. It stays in its group and counts.

## Consequences

- A build over 3 GiB fails until the bot asks for it to be big.
- A command may wait, or be refused, on a PC that is short of memory
  for other reasons than bots.
- A build sees every core while it has two, so it may start more jobs
  than it can feed.
- **Disk is not bounded:** a user manager is not given `io` by default.

## Signs the decision was wrong

- Bots ask for `garam-big` as a habit.
- Commands are refused for room in ordinary use.
- The PC stutters with the limits on.

## Options considered

- **One limit for a bot's unit.** The kernel then picks among engine and
  build by size, and the conversation has no bound of its own.
- **A queue the bot calls for large work.** It misses what runs in the
  conversation, which is where an unbounded build runs.
- **A scope of the user manager for each command.** A sandbox reaches no
  bus, and the runner already holds the unit.
- **A shared group for all commands of a bot.** One limit for three
  builds at once ends one of them by another's growth.
