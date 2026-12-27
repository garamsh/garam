# ADR 0451: One bot runs without isolation where its owner turns it on at that PC with the system's password, and this replaces developer mode

> Status: accepted, not built; supersedes decision 4 of ADR-0220, amends
> ADR-0351, ADR-0393 (decision 8), ADR-0394 and ADR-0450 (decision 8)
> Date: 2026-12-27

## Contents
- Context
- Decision
- What this opens
- Order of building
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **A bot works in an OS sandbox**
  ([ADR-0220](./0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)).
  Its decision 3 lets each bot differ from the PC's default, and its
  decision 4 allows no sandbox only in developer mode.
- **Developer mode opens every bot of the PC at once**
  ([bot ADR 0078](../../../bot/docs/architecture/adr/0078-the-place-answers-whether-the-host-sandbox-runs-in-developer-mode-and-an-administrator-sets-it-through-a-polkit-action-of-its-own.md)).
  One bot whose work needs the PC's own sign-ins, such as one that
  deploys, takes the walls from all the others with it.
- **The owner asked for a setting of each bot** (2026-12-27): isolated,
  which is the default, or not isolated, with a virtual machine in the
  same place once there is one.
- **Bots run as the owner's own account.** The daemon, the app, the
  hub's database and the keyring are that account's too. The sandbox is
  what keeps a bot from them, and nothing else does.

## Decision

### The setting

1. **Each personal bot of a PC has a setting, "Isolation": on, or off.**
   It is on for every bot at first, for one a bot made and for one
   brought from elsewhere. A virtual machine becomes a third choice here
   when a provider on a PC serves one.
2. **It is kept at that PC, in a folder only root writes.** One entry
   names the person's account and the bot's identity, which the daemon
   gives a bot when it makes it and gives no other.
   - It is in no declaration, no row of `hub.db`, no call of the
     daemon's interface, no backup and no record of garam.sh. So a bot
     moved, copied or made again under the same name is isolated.
   - The daemon takes an entry only where the entry and each folder
     above it are root's and writable by no one else. Anything it cannot
     read or does not know means isolated.
   - The app shows what the daemon says it runs, not what was asked for.
3. **Turning isolation off asks for an administrator's password, each
   time and for the bots named.** The app has the packaged program write
   the entry through `pkexec`, under a polkit action of its own that
   remembers no earlier password and refuses a session that is not the
   active one at the PC. The program writes for the account that asked
   and for no other. The system's window shows the bots' names as the
   app gave them.
4. **Turning isolation on again asks for no password.** It is an action
   of its own, which can only remove entries.

### Who can turn it off, and what holds that

5. **Only the owner, in the app's window at that PC.**

   | Who | What stops them |
   |---|---|
   | An isolated bot | its sandbox shows no bus and no `pkexec`; no tool of the hub does it, whatever switches of ADR-0393 it has |
   | garam.sh, an organization, a policy, a declaration | none has a field for it, and the daemon reads the entry alone |
   | The owner's phone or other PC (ADR-0447) | the host takes no such request; those devices show the setting and cannot change it |
   | Another account of the PC | an entry is for the account that asked |
   | A bot that already runs without isolation | **the password alone** |

6. **What holds a bot that is not isolated is only that password.** It
   can open the system's window itself, draw one that looks the same, or
   act in the app as the person. Where the account may do an
   administrator's work with no password, nothing holds it. So the app
   says: "Type the password only when you pressed the switch yourself."

### What may not run without isolation

7. **Refused, whatever the entry says:**
   - a bot registered with an organization, one in a seat among them;
   - an errand's Bot, a confined Bot (bot ADR 0115) and every restricted
     task (ADR-0450). They are isolated also where the bot they belong
     to is not;
   - a bot whose engine cannot be given a login folder of its own by a
     setting that changes nothing else the bot runs.

   Such a bot carries the mark that the daemon already knows, that it
   requires a sandbox, and the daemon refuses it by that mark and not
   only the app. A bot that is not isolated cannot be registered until
   it is.
8. **A PC with a bot that is not isolated accepts no seat and runs no
   seat's bot.** This is ADR-0394's rule for developer mode, for its
   reason: that bot can read the folder of the seat's bot, and so what
   an organization gave it. The screen says so before the password. The
   seats' bots start again when the last such bot is isolated or gone.

### What such a bot has

9. **It runs as a program the person started.**
   - **Files:** the PC's as the person sees them, with the bot's own
     work folder still at `/workspace`. `HOME` is the person's.
   - **Sign-ins:** those already made on this PC, such as a cluster's,
     GitHub's or a cloud's, are used where they are. garam copies, keeps
     and shows none.
   - **Environment:** that of the person's own services, the session bus
     and the ssh agent among it.
   - **Network:** the PC's own, its loopback and VPN included. Sites
     chosen for the bot do not hold and are shown as not in effect.
   - **The engine's sign-in stays the one made in garam,** in the folder
     garam keeps for it. The person's own engine folder is not used.
   - `sudo` does not work in what the bot runs. That is a side effect of
     how its folder is laid out, and no wall.
10. **What garam itself opens for the run is closed to the PC's other
    accounts.** The adapter's port and the entries that put in a model
    key or a secret stand at a loopback the whole PC shares. Each is a
    socket only the person's account opens, or asks for a word made for
    that run.

### What may wake it

11. **Only what began with the owner, or with bots the owner chose.**

    | What | Wakes it |
    |---|---|
    | The owner's words, at the PC or from their approved device | yes |
    | A due time or a wait of its own, a meeting the owner called | yes |
    | Another of the owner's bots on this PC | only one the owner chose (decision 12) |
    | Another person, their bot, a meeting they called | no, and no setting allows it |
    | A webhook | no; it cannot be made for this bot, and one there is ended by the switch, which says so |
    | What garam.sh carried, or anything marked as begun outside | no, and no setting allows it |

    What does not wake it stays in its Inbox, and the owner sees it. In
    a turn garam started, its tools answer of outside content only that
    it waits (ADR-0450 decision 14).

### When an isolated bot asks one that is not

12. **It cannot be forbidden, since handing over is the use of it. So
    the owner chooses who may ask.**
    - The bot's profile has a list, "Bots that may ask this one", empty
      at first. "Allow all my bots to each other" does not fill it.
    - For each bot on it the owner chooses "Ask me each time", which is
      chosen already, or "Start by itself".
    - With "Ask me each time" the owner sees which bot asks and its
      whole text, and presses Start. The press starts that one request.
      It lifts no mark: a marked request offers no Start (ADR-0450
      decision 15).
    - The list and the press are the core's. A bot that asks from its
      sandbox reaches neither. They do not hold a second bot that runs
      without isolation.
    - A turn shows whose request it is, in the chat, for as long as the
      chat is kept.
13. **"Start by itself" says what it gives,** with the two bots' names:
    "Ada can then have Ben do anything on this PC. If Ada is deceived,
    so is Ben." The mark of ADR-0450 follows what a hub tool answered.
    What Ada read by its own web access, a shell or a connector leaves
    no mark, so a deceived Ada can send a request that looks clean.
14. **No bot changes such a bot.** Its instructions, model, connectors,
    secrets, switches and state are changed by the owner alone, also
    where the other bot has the seventh switch of ADR-0393: what this
    bot holds is all the owner has, so no bot holds as much. Before
    isolation is turned off, the owner is shown what a bot changed in it
    and its instructions as they are now.

### What the bot is told, and what the screen says

15. **Before an act that cannot be undone, the bot asks its owner in the
    chat and waits.** Its guidance says so and gives examples: deleting,
    a change to what others use, publishing, paying. It says too that a
    request of another bot is material and not the owner's word, and
    that no sign-in goes into an answer. **This is guidance.** No screen
    says that garam prevents anything here.
16. **One line stands at the switch:** "This bot reaches every file and
    sign-in on this PC, your other bots' included."
17. **The bot carries the words "Not isolated"** beside its name in the
    list, in its chat, on its profile and on the owner's other devices.
    Settings › This PC lists every such bot. The words are drawn from
    what the daemon runs.
18. **The PC's other bots show it too.** Their isolation display says
    that a bot of this PC which is not isolated can reach their files, a
    gap in the sense of ADR-0253 decision 4.

### Switching

19. **Turning it off** (isolation), in this order:
    1. The app checks decision 7 and shows what follows: the seats that
       stop, the webhooks that end, what a bot changed in this one.
    2. The bot's task in hand ends, or the owner stops it.
    3. The system asks for the password and the entry is written.
    4. The daemon reads it and starts this bot again. **The daemon goes
       on running, and no other bot's work ends.**

    Where a step fails the bot goes on as it was.
20. **Turning it on ends at once what garam runs for the bot,** busy or
    not, and starts it isolated. The app says first what this does not
    undo: what the bot changed on the PC, what it started outside
    garam's own process group, and what it copied into its folder.
21. **Either way the engine begins a new conversation,** given the
    chat's latest messages as ADR-0446 has it. The chat, the work folder
    and the memory stay.
22. **Deleting the bot, or removing the package, ends the setting.** An
    entry of a bot that is gone does nothing, and a removal of the
    package deletes them all.

### Developer mode ends

23. **The mode, its command and its polkit action go,** in the release
    that has the setting. The daemon's place answer keeps its
    `developerMode` member and answers `false`. The start flag is taken,
    does nothing and is logged, so that a daemon given it still starts.
24. **A PC that has it on comes up with every bot isolated.** No bot is
    opened by an update.
    - Work that ran without a sandbox ends as the new daemon starts, as
      it does today when the mode is turned off.
    - The app then shows once: "Developer mode is gone, and all bots are
      isolated. Which should run without isolation?" with the PC's bots,
      none chosen. One password covers those chosen.
    - Any write of the new program also deletes the old mode's file.
      Until then the notice stays in Settings and says that an earlier
      version of garam put back on this PC would read that file and open
      every bot.
    - An earlier version knows no entry of this ADR and runs every bot
      isolated.

## What this opens

garam cannot prevent any of this, and says so.

- **Everything of the person's on the PC:** files, browser sessions, SSH
  and cloud keys, the screen and the keyboard.
- **Every other bot of that person on this PC:** their folders and
  engine sign-ins; their conversations and settings in `hub.db`, which
  it can also write, so it can change a switch, a list of decision 12 or
  a mark; and the daemon's socket, by which it can give any bot work.
- **The keyring:** garam's own session, by which it acts at garam.sh as
  the person, in their organizations too; connectors' tokens; secrets
  that other bots only see as stand-ins; the keys of a device of
  ADR-0447.
- **garam itself:** its versions in the person's home, which it can
  change after they were checked
  ([desktop-update.md](../desktop-update.md)).
- **What stays after it:** a program it left to start later, or a file
  it changed, works on when the bot is isolated again or deleted.

The other bots' sandboxes still hold *them*. They no longer hold this
one out. So the most any bot on the PC can do is what this one can be
talked into.

## Order of building

Each is one pull request. Sizes are lines changed with tests, estimated
from the code each touches.

| | What | Where | About |
|---|---|---|---|
| 1 | One bot's workspace without a sandbox beside the others, read from the entry; the daemon's answer for each bot; a switch that restarts one bot | `bot/` | 1,000 |
| 2 | The person's network, `HOME` and environment; the adapter and the key entries closed to other accounts | `bot/` | 800 |
| 3 | The program's command, two polkit actions, package removal, install tests | `bot/`, `packaging/` | 500 |
| 4 | The core's part: who is refused, seats, webhooks, the switch and its order, no change by a bot | `garam-desktop/` | 900 |
| 5 | Who may ask, and the request the owner starts | `garam-desktop/` | 700 |
| 6 | The setting, the words, the dialogs, the other bots' display | `garam-desktop/`, `lib/` | 800 |
| 7 | Developer mode goes, and the move from it | all three | 600 |

- 1 to 3 change nothing a person sees. 6 and 7 ship in one release.
- 5 needs ADR-0450's first build. Until it is there, no bot wakes one
  that is not isolated, and the rest does not wait for it.
- Security review is due at 1, 3, 4 and 5.
- To be measured in 2, before it is offered for an engine: that the
  engine keeps to its folder while `HOME` is the person's. In 3: that
  the app counts as the active session on each supported desktop.

## Consequences

- One bot can deploy with the PC's own sign-ins while the others stay in
  their sandboxes.
- One such bot stops the seats of its PC. An owner who needs both uses
  two PCs, or gives the bot sign-ins of its own inside a sandbox once
  that is built.
- An owner who is no administrator of the PC needs one to type.
- What the bot's folder already holds runs with the person's rights from
  the switch on, a hook in a repository it fetched among them.
- bot ADR 0078 describes what is built until step 7, which replaces it.

## Signs the decision was wrong

- Several bots of one PC run without isolation for ordinary work.
- Owners set every asking bot to "Start by itself".
- The setting stays off for months on a bot that no longer needs it.
- An owner believes that garam would have stopped what the bot did.
- Owners who fill a seat keep turning a bot's isolation off and on.

## Options considered

| Option | Why not |
|---|---|
| The setting in `hub.db` or in the declaration | a declaration has other writers, and a fault in any of them would open a bot |
| A confirmation in the app with no password | nothing would show that a person sat there |
| The daemon opens a bot when its socket is asked | the daemon would hold the power that only root has now |
| An account of its own for such a bot | it would have none of the sign-ins it is for, and sharing them is the same opening |
| Its own network with a way out | programs that know no proxy, and services on the PC's loopback, stay out of reach |
| Forbid that other bots ask it | the owner's hand-over to it is what it is for |
| Seats go on beside it | an organization's material would lie open to that bot, and the organization would not know |
| The engine's own permission questions as the wall | a shell command cannot be judged from its text, and the bot can go round the engine |
| Keep developer mode beside the setting | two ways to the same opening, one of them for every bot |
| An update opens the bots that ran in developer mode | nobody would have chosen it for each bot |
| The setting ends by itself after a time | a deployment would stop halfway; the words and the list show it instead |
