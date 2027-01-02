# ADR 0451: One bot runs without isolation where its owner turns it on at that PC with the system's password, and this replaces developer mode

> Status: accepted, not built; supersedes decision 4 of ADR-0220, amends
> ADR-0351, ADR-0393 (decision 8), ADR-0394 and ADR-0450 (decisions 8
> and 15); superseded in part by
> [ADR-0457](./0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)
> (decisions 5, 7, 11, 13, 14 and 19: such a bot is shown on no other
> device, takes no errand and is asked by nothing that began away from
> the PC), and by
> [ADR-0477](./0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)
> on macOS and Windows, where isolation cannot be turned off, and by
> [ADR-0503](./0503-a-daemon-that-fetches-the-engines-turns-no-bots-isolation-off.md)
> where the daemon fetches the engines
> Date: 2026-12-27

## Contents
- Context
- Decision
- What this opens
- Order of building
- Consequences
- Signs the decision was wrong
- Options considered
- Errata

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
   - **One file for one bot:**
     `/var/lib/garam/isolation/<user ID>/<bot's identity>`, which holds
     the version of its format and the choice. No sandbox shows `/var`,
     where `/etc` is shown to every one, and the provider refuses this
     folder as a path to show.
   - The daemon's interface answers a bot's identity in a field of its
     own, which the app reads to name the bot to the program.
   - The choice is in no declaration, no row of `hub.db`, no backup and
     no record of garam.sh, and no call of the daemon's interface sets
     it. So a bot moved, copied or made again under the same name is
     isolated.
   - The daemon takes an entry only where the entry and each folder
     above it are root's and writable by no one else. Anything it cannot
     read, or a version it does not know, means isolated.
   - The app shows what the daemon says it runs, not what was asked for.
3. **Turning isolation off asks for an administrator's password, each
   time and for the bots named.** The app has the packaged program write
   the entry through `pkexec`, under a polkit action of its own that
   remembers no earlier password and refuses a session that is not the
   active one at the PC. The program writes for the account that asked
   and for no other. The system's window shows the bots' names as the
   app gave them. `pkexec` always runs the package's program and never a
   version in the person's home, so the release that brings the command
   raises `systemPart` (`packaging/release.json`).
4. **Turning isolation on again asks for no password.** It is an action
   of its own, which can only remove: the entry, and the file of the old
   developer mode where there is one (decision 27).

### Who can turn it off, and what holds that

5. **Only the owner, in the app's window at that PC.**

   | Who | What stops them |
   |---|---|
   | An isolated bot | its sandbox has no bus to reach polkit by, and no program in it gains a right it did not start with (`NoNewPrivileges`), so `pkexec`, which it sees, does nothing; no tool of the hub does it, whatever switches of ADR-0393 it has |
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
   requires a sandbox (OBJ-10), and the daemon refuses it by that mark
   and not only the app. A seat's bot has the mark today; every other
   registered bot gets it too. A bot that is not isolated cannot be
   registered until it is.

   The daemon judges a confined Bot by that Bot's own workspace, and the
   app an errand's by its own, where both ask today whether the whole PC
   is in developer mode. One bot without isolation stops neither.
8. **A PC with a bot that is not isolated accepts no seat and runs no
   seat's bot, unless the seat's organization allowed that PC**
   (decisions 28 to 31). This is ADR-0394's rule for developer mode, for
   its reason: that bot can read the folder of the seat's bot, and so
   what an organization gave it. The screen says so before the password.
   They are paused for the reason there is, `developer_mode`, and start
   again when the last such bot is isolated or gone.

### What such a bot has

9. **It runs as a program the person started.**
   - **Files:** the PC's as the person sees them, with the bot's own
     work folder still at `/workspace`. `HOME` is the person's. `/tmp`
     is the bot's own, empty at each start, so what other programs keep
     in the PC's `/tmp`, a socket among it, is not there.
   - **Sign-ins:** those already made on this PC, such as a cluster's,
     GitHub's or a cloud's, are used where they are. garam copies, keeps
     and shows none.
   - **Environment:** that of the person's own services, the session bus
     and the ssh agent among it.
   - **Network:** the PC's own, its loopback and VPN included. Sites
     chosen for the bot do not hold and are shown as not in effect.
   - **The engine's sign-in is this bot's own, made in garam.** The
     isolated bots of an account share one login folder and can write in
     it (bot ADR 0109), so one of them could put there what this bot
     would then run on. The owner signs in once more for this bot, or
     chooses an API key. That login folder is shown to no other bot, and
     no other bot can choose the account. The screen says: "Your other
     bots can change the sign-in they share, so this bot needs its own."
     The person's own engine folder is not used.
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
    | Another of the owner's bots on this PC | only one the owner chose (decisions 13 and 14) |
    | Another person, their bot, a meeting they called | no, and no setting allows it |
    | A webhook | no; it cannot be made for this bot, and one there is ended by the switch, which says so |
    | What garam.sh carried | no, and no setting allows it |
    | A chosen bot's request that is marked as begun outside | only the owner's press, each time (decision 15) |

    What does not wake it waits, and the owner sees it in the app.
12. **What does not wake it is not read out to it either.** Otherwise it
    would wake for a due time, find the text in its Inbox and do it.
    - In every turn, the owner's among them, its Inbox, task and search
      tools give nothing of a message or task from a bot that may not
      ask it, of a request the owner has not started, or of outside
      content. They answer that something waits for the owner. For
      outside content this is stricter than ADR-0450 decision 14, which
      lets a turn of the owner's read it.
    - The owner starts the request (decision 13), or says in their own
      words what is to be done.
    - **What this does not hold:** a shared page, a comment on it and
      what is written in a meeting. The owner's other bots write there,
      the bot reads there as part of its work, and what they wrote is
      not told apart. So a bot that may not ask can still reach it by
      these.

### When an isolated bot asks one that is not

13. **It cannot be forbidden, since handing over is the use of it. So
    the owner chooses who may ask.**
    - The bot's profile has a list, "Bots that may ask this one", empty
      at first. The owner adds bots one by one, in the app at this PC.
      There is no "all", and "Allow all my bots to each other" does not
      fill it.
    - Each bot added stands at "Ask me each time". The owner may set it
      to "Start by itself", for that bot alone.
    - With "Ask me each time" the owner sees which bot asks and its
      whole text, and presses Start. The press starts that one request.
    - The list and the press are the core's. A bot that asks from its
      sandbox reaches neither. They do not hold a second bot that runs
      without isolation.
    - A turn shows whose request it is, in the chat, for as long as the
      chat is kept.
    - The first version takes the press at the PC alone. The owner's
      other devices show the request and have no Start.
14. **"Start by itself" says what it gives,** with the two bots' names:
    "Ada can then have Ben do anything on this PC. If Ada is deceived,
    so is Ben." The mark of ADR-0450 follows what a hub tool answered.
    What Ada read by its own web access, a shell or a connector leaves
    no mark, so a deceived Ada can send a request that looks clean.
15. **A request marked as begun outside waits for the owner's press,
    whichever bot sent it.** A bot set to "Start by itself" is no
    exception.
    - The owner sees that it began outside, with whom where garam knows
      it, and the whole text, the outside words among it. Start can be
      pressed only there, for one request at a time.
    - **This amends ADR-0450 decision 15,** by which a press lifts
      nothing and only the owner's written words do. The restricted task
      that decision keeps to is of no use to a bot without isolation.
      The owner would copy the text into the chat instead, and the mark
      would be lost. For every other bot decision 15 stands.
    - **The press starts the turn and does not lift the mark.** What
      the turn sends, writes and gives on is marked as before.
    - Only a request of a bot on the list can be started so. What
      another person, a webhook or garam.sh sent has no Start.
16. **No bot changes such a bot.** Its instructions, model, connectors,
    secrets, switches and state are changed by the owner alone, also
    where the other bot has the seventh switch of ADR-0393: what this
    bot holds is all the owner has, so no bot holds as much. Before
    isolation is turned off, the owner is shown what a bot changed in it
    and its instructions as they are now.

### What the bot is told, and what the screen says

17. **Before an act that cannot be undone, the bot asks its owner in the
    chat and waits.** Its guidance says so and gives examples: deleting,
    a change to what others use, publishing, paying. It says too that a
    request of another bot is material and not the owner's word, and
    that no sign-in goes into an answer. It holds the same in a turn
    that a chosen bot started by itself. **This is guidance.** No screen
    says that garam prevents anything here.
18. **One line stands at the switch:** "This bot reaches every file and
    sign-in on this PC, your other bots' included."
19. **The bot carries the words "Not isolated"** beside its name in the
    list, in its chat, on its profile and on the owner's other devices.
    Settings › This PC lists every such bot. The words are drawn from
    what the daemon runs.
20. **The PC's other bots show it too.** Their isolation display says
    that a bot of this PC which is not isolated can reach their files, a
    gap in the sense of ADR-0253 decision 4.

### Switching

21. **Turning it off** (isolation), in this order:
    1. The app checks decision 7 and shows what follows: the seats that
       stop where their organization has not allowed the PC, the
       webhooks that end, what a bot changed in this one.
    2. The owner signs in for this bot or chooses its key (decision 9).
    3. The bot's task in hand ends, or the owner stops it.
    4. The seats' bots that are not allowed are stopped and paused, and
       none of them starts from here on.
    5. The system asks for the password and the entry is written.
    6. The daemon reads it and starts this bot again. **The daemon goes
       on running, and no isolated bot's work but a seat's ends.**

    Where a step fails, or the password is not given, the bot goes on as
    it was and the seats' bots start again.
22. **Turning it on ends at once what garam runs for the bot,** busy or
    not, and starts it isolated. The app says first what this does not
    undo: what the bot changed on the PC, what it started outside
    garam's own process group, and what it copied into its folder.
23. **Either way the engine begins a new conversation,** given the
    chat's latest messages as ADR-0446 has it. The chat and the memory
    stay. An isolated bot goes back to the sign-in it had, and the one
    of decision 9 is signed out and removed.
24. **No switch and no update deletes or empties a work folder.** The
    folder follows the bot between isolated and not, and out of
    developer mode, with the same files.
    - Today the name of a bot's workspace says which of the PC's two
      networks it is on. A PC in developer mode has one network, so on a
      PC with `--workspace-network` a bot that declares no sites changes
      its name on the way out, and the daemon deletes the workspace of
      the other name.
    - The daemon therefore moves the folder to the new name and deletes
      nothing it could not move. Where both names have a folder, the bot
      has the one it worked in last, and the other is kept and named to
      the owner.
    - A test holds each way: off, on, and out of developer mode, with
      `--workspace-network` and without, with a file in the folder that
      is there afterwards.
25. **Deleting the bot, or removing the package, ends the setting.** An
    entry of a bot that is gone does nothing, and a removal of the
    package deletes them all.

### Developer mode ends

26. **The mode, its command and its polkit action go,** in the release
    that has the setting. The start flag is taken, does nothing and is
    logged, so that a daemon given it still starts.
    - **The place's `developerMode` is `true` while any bot of the PC
      runs without isolation,** and may change while the daemon runs. An
      earlier app beside this daemon then runs no seat's bot and no
      errand, which is the safe reading.
    - Which bot it is stands in a new field of each Bot's answer, which
      the app of this release reads instead.
27. **A PC that has it on comes up with every bot isolated.** No bot is
    opened by an update.
    - Work that ran without a sandbox ends as the new daemon starts, as
      it does today when the mode is turned off.
    - The app then shows once: "Developer mode is gone, and all bots are
      isolated. Which should run without isolation?" with the PC's bots,
      none chosen. One password covers those chosen.
    - Every action of the new program also deletes the old mode's file.
      "Keep all isolated" in that notice does it with no password
      (decision 4). Until then the notice stays in Settings and says
      that an earlier version of garam put back on this PC would read
      that file and open every bot.
    - An earlier version knows no entry of this ADR and runs every bot
      isolated.

### An organization allows one PC

28. **Seats stay stopped until the organization allows that PC.** The
    allowance is for one organization and one PC, and covers each seat
    of that organization there. Another organization's seats on the same
    PC stay stopped.
    - The owner of the PC may ask for it in the app. garam then tells
      the organization the PC's name, whose it is and that a bot there
      runs without isolation, and not which. Nothing of this is sent
      before the owner asks or has a seat's bot on the PC.
    - Who may allow chooses the PC in the console, among those whose
      owner asked or that hold a seat's bot, and takes it back there.
    - It is given for the PC and not for one bot: a bot whose isolation
      is turned off later is covered too, and the screen says so.
29. **Who allows it is who may take bots in:** a person who holds
    `iam:bot.register` on the organization, the action every step of a
    seat asks. It is no new action.
    - Owning the PC or the bot gives nothing. A bot's owner holds that
      action on their bot alone, which is not enough.
    - No bot's token allows, and no bot asks for it.
    - Before the press the screen says: "Bots without isolation on this
      PC can read your organization's data there. Taking this back stops
      your bots on it. It does not remove what was already read."
    - garam records who allowed or took back, when, for which PC and
      whose, in the transaction of the change. A holder of
      `iam:audit.read` reads it, and the PC's owner is told.
30. **The PC is named by its sign-in and not by a name or a number it
    sends.** The allowance names the session, whose refresh is bound to
    a key the PC made (garam-server ADR-0370). The seat's `pc.id` is the
    PC's own word and is not used.
    - Signing in again makes another session with another key, so it has
      no allowance. Nor has a PC to which a seat is moved.
    - It ends with the session: signed out, revoked or unused for 90
      days. It ends too when the member leaves or is suspended.
    - **What this does not hold:** a copy of the PC's home and keyring
      carries the key along. A bot without isolation can read that key.
      garam cannot tell the copy from the PC.
31. **Without garam's word the seats' bots stop.** The app asks before
    it starts a seat's bot, and every 5 minutes while one runs. An
    answer holds for 15 minutes and is kept in memory alone, so an app
    that starts without garam runs none.
    - Taken back, unanswered for 15 minutes, or answered with no: the
      seats' bots of that organization are paused as in decision 8, the
      one at work included.
    - garam also gives no token for a seat's bot to a session that has
      said it has a bot without isolation and is not allowed. A token
      given before works until it lapses, 10 minutes at the most.
    - That a bot runs without isolation is the PC's word. garam cannot
      check it, as it cannot check any isolation a PC reports.
    - **Stopping keeps new material away and hides nothing that is
      there.** The files a seat's bot has on the PC stay readable to a
      bot without isolation, allowed or not. The switch says so before
      the password where a seat's bot has been on the PC.

## What this opens

garam cannot prevent any of this, and says so.

- **Everything of the person's on the PC:** files, browser sessions, SSH
  and cloud keys, the screen and the keyboard.
- **Every other bot of that person on this PC:** their folders and
  engine sign-ins; their conversations and settings in `hub.db`, which
  it can also write, so it can change a switch, a list of decision 13 or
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
| 1 | One bot's workspace without a sandbox beside the others, read from the entry; the work folder kept through every switch; the daemon's answers, a bot's identity among them; a confined Bot judged by itself | `bot/` | 1,300 |
| 2 | The person's network, `HOME` and environment; the sign-in of one bot alone; the adapter and the key entries closed to other accounts | `bot/` | 1,000 |
| 3 | The program's command, two polkit actions, `systemPart`, package removal, install tests | `bot/`, `packaging/` | 500 |
| 4 | The core's part: who is refused, the mark on every registered bot, seats, errands, webhooks, the switch and its order, no change by a bot, and what the tools hold back (decision 12) | `garam-desktop/` | 1,200 |
| 5 | Who may ask, the request the owner starts, "Start by itself", and the marked request | `garam-desktop/` | 900 |
| 6 | The setting, the words, the dialogs, the other bots' display | `garam-desktop/`, `lib/` | 800 |
| 7 | Developer mode goes, and the move from it with every work folder kept | all three | 700 |
| 8 | The contract of the allowance: ask, allow, take back, read | `api/`, `lib/` | 300 |
| 9 | The server's part, its ADR-0444: the row by session, the routes, the record, no token where it is not allowed | garam-server | 900 |
| 10 | The console's screen for it | garam-server | 500 |
| 11 | The app asks for it, checks it and pauses the seats by organization | `garam-desktop/` | 500 |

- 1 to 3 change nothing a person sees. 6 and 7 ship in one release.
- **The first version is 1 to 7.** 5 needs the mark of ADR-0450's first
  build. Until 8 to 11 are there, every seat's bot of such a PC stays
  stopped, which is what decision 28 begins with.
- A runner that does set commands outside the sandbox is no part of
  this. [ADR-0452](./0452-a-sandboxed-bot-has-logins-of-its-own-and-reaches-a-private-network-by-passages-garam-holds-outside-the-sandbox.md)
  keeps the place for one.
- Security review is due at 1, 3, 4, 5, 9 and 11.
- To be measured in 2, before it is offered for an engine: that the
  engine keeps to its folder while `HOME` is the person's. In 3: that
  the app counts as the active session on each supported desktop.

## Consequences

- One bot can deploy with the PC's own sign-ins while the others stay in
  their sandboxes.
- One such bot stops the seats of its PC until each organization allows
  that PC. An owner who is not allowed uses two PCs.
- An organization that allows a PC trusts everything its owner runs
  there without isolation.
- An allowed PC that signs in again is asked about again.
- The owner signs in to the engine once more for such a bot.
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
- Organizations allow every PC that asks.
- Owners press Start on marked requests without reading them.

## Options considered

| Option | Why not |
|---|---|
| The setting in `hub.db` or in the declaration | a declaration has other writers, and a fault in any of them would open a bot |
| A confirmation in the app with no password | nothing would show that a person sat there |
| The daemon opens a bot when its socket is asked | the daemon would hold the power that only root has now |
| An account of its own for such a bot | it would have none of the sign-ins it is for, and sharing them is the same opening |
| Its own network with a way out | programs that know no proxy, and services on the PC's loopback, stay out of reach |
| Forbid that other bots ask it | the owner's hand-over to it is what it is for |
| The PC's owner allows the seats themselves | the data is the organization's |
| An action of its own for allowing a PC | who takes a bot in already decides that a member's PC gets the data |
| An allowance by the PC's name or `pc.id` | any PC of the member could send the same |
| A marked request can never be started | the owner would copy its text into the chat, and the mark would be lost |
| Seats go on beside it unasked | an organization's material would lie open to that bot, and the organization would not know |
| It shares the engine sign-in of the isolated bots | each of them can write in that folder |
| The engine's own permission questions as the wall | a shell command cannot be judged from its text, and the bot can go round the engine |
| Keep developer mode beside the setting | two ways to the same opening, one of them for every bot |
| An update opens the bots that ran in developer mode | nobody would have chosen it for each bot |
| The setting ends by itself after a time | a deployment would stop halfway; the words and the list show it instead |

## Errata

- 2026-12-28 — decision 13 says nothing of the allow that a letter to a
  bot without isolation waits for (ADR-0453), which read beside it was
  wrong of a bot on the list when written: adding a bot to the list is
  the owner's allow that it sends this one letters and tasks. Nothing is
  asked at the send, and under "Ask me each time" the press is all the
  owner is asked. A send from a turn marked as begun outside, and one
  from a bot not on the list, ask as before.
- 2026-12-28 — decision 12 says a bot without isolation is given nothing
  of outside content, which read alone was wrong of one case when
  written: a request the owner presses Start on (decision 15) is read out,
  that one request and in the turn the press started, and decision 12
  holds for everything not pressed.
- 2026-12-28 — decision 13 says a press starts that request, which read
  beside ADR-0450 decision 3, announcing a failed wake again, was wrong
  of a pressed one when written: a press is one start. A turn that was
  given to the bot and failed or was stopped is not made again, and the
  request waits for another press. One that never reached the bot is
  tried again. A press is the owner's own start (ADR-0450 decision 23):
  the stop switch and the limits on what starts by itself do not hold it.
- 2026-12-28 — decision 15 reads out a pressed request in the turn the
  press started, which is what the tools read out: the text stays in the
  conversation of that chat, and a later turn of it bears no mark.
- 2026-12-28 — decision 3 says the system's window shows the bots'
  names as the app gave them, which was wrong when written: the words of
  a command are its caller's to choose. The window shows a fixed
  sentence, and the app names the bots on its own screen before it.
- 2026-12-28 — decision 4 says turning isolation on asks for no
  password, which read alone was wrong of one case when written: from a
  session that is not the active one at the PC it asks for an
  administrator's.
- 2026-12-31 — decision 27 says an earlier version of garam knows no
  entry of this ADR and runs every bot isolated, which was wrong when
  written of a version that reads the entries and has no way to remove
  them: a bot stays without isolation under it. Every bot's isolation is
  turned on before going back to such a version.
- 2027-01-01 — decision 16 and the screen's order in decision 21 have the
  owner shown what other bots changed in this bot, which is wrong: nothing
  records it yet. The screen shows the instructions as they are, read
  again just before the password is asked, and what another bot changed
  is shown once the daemon records it.
- 2027-01-01 — What this opens names, as what stays after isolation is
  turned on again, a program the bot left and a file it changed, which was
  incomplete when written: a sign-in of garam's that the bot copied stays
  too, until it is signed out. This is within what the decision opens, and
  the screen that turns isolation on says so.
