# ADR 0469: A bot's conversation and its commands are limited apart, each command in a group of its own that is ended first

> Status: accepted, built (steps 1 to 4); decision 2's command lines
> of garam's own tool servers are none, since garam gives the engine
> those over HTTP; superseded in part by
> [ADR-0471](./0471-a-wrapped-commands-connection-also-says-its-end-and-a-command-whose-wrapper-is-gone-is-ended-whole.md)
> (decision 2: that the socket does one thing) and by
> [ADR-0472](./0472-what-keeps-a-workspace-runs-outside-the-conversations-group-and-the-engine-joins-it.md)
> (decisions 1 and 3: what starts and stays in the conversation's group)
> Date: 2026-12-28

## Context

- **A bot's work at a Linux PC** runs in a unit of the person's user
  manager, `garam-bot-runner@<id>.service` in `garam-bots.slice`, which
  holds the sandbox, the engine and every process they start
  ([ADR-0395](./0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)).
- **The host sandbox bounds no memory or CPU:** it records a
  workspace's `resources`, which the container provider applies.
- **A bot's conversation is small and its commands are not.** On one PC
  of 31 GiB and 12 cores, on 2026-12-28: 23 sessions of an engine held
  70 MiB at the median and 590 MiB at the most, and the peaks of 4,476
  builds and tests were 0.3 GiB at the median, 1.5 at the 90th of 100,
  3.0 at the 99th and 6.2 at the most.
- **An engine runs its commands itself,** also inside a turn of
  conversation, so a limit only on work handed to a queue misses them.

## What was tried

On 2026-12-28, on systemd 262, in units and scopes made for it.

- **A sandboxed process can be moved by the unit's holder.** In a
  `Delegate=yes` unit with the runner's hardening, a process in bubblewrap
  with its own PID and cgroup namespaces connected to a socket; the
  listener moved the host PID of `SO_PEERCRED` into a sibling group of
  60 MiB, where 100 MiB was ended and the listener lived.
- **Claude Code 2.1.358 puts `CLAUDE_CODE_SHELL_PREFIX` before every
  shell it starts,** shell tool, background, hook and stdio tool server,
  each as one argument. No other engine was measured.
- **`oom_score_adj` outweighs size:** of 80 MiB, a process of 8 MiB at
  900 was ended before ones of 30 and 40 MiB at 500.

## Decision

### Two kinds of group in a bot's unit

1. **The runner unit is delegated,** and its runner makes in it one
   group for the conversation and one for each command. The sandbox
   starts in the conversation's: the engine, the adapter, the proxy and
   the tool servers garam gives the engine.
2. **A command is moved before it runs.** The adapter names a wrapper to
   the engine as its shell prefix. The wrapper connects to the runner
   and then runs the command. The socket does one thing: the runner moves
   the process that connected into a new group, of the usual or the big
   size. It moves no process back to the conversation's, none of another
   bot's, and sets no limit. Children stay in the group, what detaches
   itself too. The prefix wraps garam's own tool servers as well, so the
   adapter gives the wrapper their exact command lines, which it leaves
   where they are; what the bot's folder configures is a command.
3. **What is not moved stays under the conversation's limit,** so a
   command that goes round the wrapper is bounded by the smallest one.
4. **An engine not measured to take a prefix for every command** keeps
   one group with the bot's whole limit, until a test moves it to two.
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
8. **A command of the shell tool waits for room.** The daemon alone
   decides. A usual command starts when all bots' use and 0.5 GiB stay
   within the limit of all bots and the PC's available memory less
   0.5 GiB stays above the reserve; one just started counts as 0.5 GiB
   for 10 seconds. A big command asks for its limit, and counts at it
   until it ends or for 5 minutes, since a build grows late. Big commands
   wait in turn and hold back no usual one. Any starts when no bot runs a
   command. A usual one that has waited 60 seconds does not run, so that
   the engine's own time limit does not end it, and says to try later. A
   big one waits up to 30 minutes, says in one line what it waits for,
   and the bot is told to run it in the background. With no daemon the
   runner admits all.
9. **Tool servers and hooks never wait and are never refused.** The
   prefix gives no mark of what it wraps. The wrapper takes for the shell
   tool's only a line in the shape the engine gives those, for Claude
   Code one that begins by reading its shell snapshot; all else is moved
   and starts at once. Should the shape change, commands stop waiting and
   the limits still hold, and the test with the real engine fails.
10. **Both numbers for all bots** come from the PC: the limit is half
    its memory, and the reserve is 4 GiB or an eighth of it, whichever is
    less, so that a small PC is not left unable to start anything.

    | PC memory | All bots | Reserve | One bot | Big command |
    |---|---|---|---|---|
    | 8 GiB | 4 | 1 | 4 | 4 |
    | 16 GiB | 8 | 2 | 8 | 8 |
    | 32 GiB | 16 | 4 | 8 | 8 |
    | 64 GiB | 32 | 4 | 8 | 8 |

11. **The owner changes the limit of all bots** in Settings › This PC,
    one line. A lower number than what is in use takes hold as the use
    falls, since setting it at once would end what runs.
12. **The owner may name a slice** that the bots' stand under, a setting
    of the daemon, so that what else counts the person's heavy work
    counts theirs.

### How it is put on

13. **With no root:** the daemon sets the units' and slice's properties
    on the user manager, the runner its groups' in its delegated unit.
14. **Where it cannot, bots run without a limit and garam says so:** no
    `memory` controller delegated, no unit for a runner, or a refusal.
    Settings shows that this PC does not let garam limit what bots use,
    and why. A missing `cpu` controller leaves the memory limits on.

### What ends first, and what is seen

15. **Commands, then conversations.** A command and a browser run at
    `oom_score_adj` 700, set by the wrapper on itself; a bot's
    conversation at 300; the daemon, the app and the chat stay as the
    system set them, below both. No group is ended whole by
    `systemd-oomd`: a runner unit has `OOMPolicy=continue` and no
    `ManagedOOMMemoryPressure`.
16. **The bot** reads after an ended command which limit was reached and
    how large it is, and that `garam-big` raises it where it does.
17. **The person** sees one line in the chat: a command of the bot was
    stopped for memory, or the turn was, which then fails with that
    reason. The runner reads it from its groups' `memory.events`.
18. **A command's temporary files** go to a folder on disk in the bot's
    data, not to the sandbox's `/tmp`, which is memory.

## Order of building

Each step is a pull request:
1. **The two groups and the limits:** the delegated unit, the wrapper,
   the computed numbers, the report of why limits are off. Tests: the
   tables; on a runner of CI a unit in which a command past a small
   limit ends and the conversation lives; over the socket a sandboxed
   process cannot return to the conversation, move another bot's process
   or change a limit; the real engine against a stand-in provider runs
   every kind of shell through the wrapper.
2. **Words:** the scores, `memory.events`, the lines to bot and person.
3. **The wait for room and `garam-big`.** Tests: two commands that do not
   fit together run one after the other, and twenty bots calling short
   commands together on a 32 GiB PC's numbers are neither held nor
   refused.
4. **The line in Settings and the named slice.**

**The measure of "one bot's build does not slow the others or the PC":**
one bot compiles on every core past its command's limit. Beside it,
against the same PC with that bot idle, a second bot's fixed command
takes at most 1.5 times as long, a 50 ms timer outside the bots' slice
is late by under 100 ms in 99 of 100, and `app.slice` shows
`memory.pressure` `full avg10` under 1. With the limits off the run
fails at least one.

## Left for later

- A size from a command's last peaks, of little use while the wait
  reads what is used.
- Room held for a big command that waited long, which usual ones can
  keep out. Ending what a command left running.

## Consequences

- A build over 3 GiB fails until the bot asks for it to be big. It sees
  every core while it has two, and may start too many jobs.
- A command may be refused, or a big one wait half an hour, on a PC short
  of memory for other reasons.
- **Disk is not bounded:** a user manager is not given `io` by default.
- Nothing here stops macOS or Windows, which group a process tree their
  own way or give a virtual machine the size.

## Signs the decision was wrong

- `garam-big` is asked for as a habit, commands are often refused for
  room, or the PC stutters with the limits on.

## Options considered

- **One limit for a bot's unit.** The conversation has no bound of its
  own, and the kernel picks among engine and build by size.
- **A queue the bot calls for large work,** which misses a build run in
  the conversation. **A scope for each command:** a sandbox reaches no
  bus. **One group for a bot's commands:** one would end another.

## Errata

- 2026-12-28 — decision 18 has the sandbox's `/tmp` in memory, which was
  wrong when written: the host sandbox binds its `/tmp` from the
  workspace's folder on disk, emptied as each run starts
  (`bot/pkg/hostworkspace`). A command's temporary files stay in `/tmp`,
  which is what the decision is for, and no folder in the bot's data is
  made.
