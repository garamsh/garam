# Desktop update

How an installed garam moves to a newer version on a person's PC while
its bots go on working: where versions are kept, who starts which, what
keeps a bot running while the daemon is replaced, and how a version that
does not start is undone.

**Built in part.** What an installed garam does today is
[desktop-app.md](./desktop-app.md) §Packaging: the app says a newer
version exists, a package manager installs it, and the package's
postinstall restarts each person's daemon. Built so far is a part of
§A bot's runner and §What the runner keeps closed: a process for each
workspace that holds its sandbox, egress proxy and log, with the lease,
the narrower rule and the paths no workspace is shown. Of §Taking
runners over, the daemon starts each runner through the user manager,
takes it over at its next start and moves a workspace once its bot is
idle. The packages install the runners' unit and slice, so an update by
the package manager ends no workspace, and the daemon's unit is of
`Type=notify` with a watchdog. Of §What is downloaded and what is
checked, a release tag publishes the signed files and the package holds
its own `update.json`. The app downloads them, checks them, lays the
version in the person's folder and has the launcher run it from the
app's next start on, once the person presses. The press changes the
running app for the new version, and the daemon follows it. It says
where it went back from a version, of the app or of the daemon, and
tries that one again. The launcher is built, with §Versions on disk and
the launcher, §A version that does not start and §Data written by a
newer version. `sluice` runs under its keeper, and the root helper
installs a package where a version needs a newer system part. Each
section below describes what
[ADR-0395](./adr/0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)
decides, in the present tense of the finished design.

## Contents
- The parts and how long each lives
- A bot's runner
- What the runner keeps closed
- Taking runners over
- What a bot is served while something is replaced
- Versions on disk and the launcher
- What the checks stop and what they do not
- What is downloaded and what is checked
- Replacing the signing key
- The button
- A version that does not start
- Data written by a newer version
- Packages and the system part
- Several people on one PC
- How it is verified
- Open questions
- Decisions this rests on

## The parts and how long each lives

| Part | Unit | Ends when |
|---|---|---|
| Launcher | none; it becomes the program it starts | at once |
| App: window and hub core | the person's session | the person quits, or a new version has taken over |
| Daemon and its host child | `garam-bot-daemon.service` | it is restarted, at every update |
| Runner, one per bot | `garam-bot-runner@<id>.service`, slice `garam-bots.slice` | the bot stops, or it moves to a new version while idle |
| Runner of a bot's browser, where it has one | the same unit and slice, an id of its own | the browser ends, or a new daemon meets one of an earlier browser with nothing in hand |
| Egress keeper, over `sluice` | `garam-egress@<generation>.service` | the person quits the app, or a new generation has taken over |

All are units of the person's own `systemd --user` manager, installed by
the package. A sign-out without lingering, a shutdown and a reboot end
all of them, as they end the daemon today. At the next start the daemon
starts each bot that is meant to run, and an unfinished message, which
is still in the bot's inbox on disk, is given again.

## A bot's runner

`garam-bot workspace-runner` runs one bot's workspace. It holds what
`pkg/hostworkspace` holds in the daemon's process now:

- the sandbox's process, started with the same bubblewrap arguments,
  Landlock and parent-death signal;
- the bot's egress proxy and the rules it is held to.

A bot's browser, where it has a screen target, has a runner of its own:
its sandbox is one of its own, beside the workspace's, and a bot whose
workspace is a container has one too. That runner holds the browser's
pipe and egress proxy, what the browser told of its open tabs, and a
note of the daemon's, in memory alone: the tab in front, whether the
person holds the screen, and which task they confirmed. A new daemon
goes on from these with the same window and pages. The browser ends with
the lease, as a workspace does.

The daemon holds none of these. It asks the user manager to start the
unit, connects to the runner's control socket and hands the workspace's
spec over it. The spec is in no unit property, argument or environment
variable.

- **The answer being written is not in the daemon.** The adapter in the
  sandbox keeps the session's events, numbered from 1, for as long as
  the session lasts, and does not run a task it already has a second
  time (`bot/api/agent/v1alpha1`). A new host child reads from event 1
  and so has everything the old one read or missed.
- **The log** is the workspace's `log` file, as now. The runner starts
  it anew at 4 MiB while it runs and keeps one earlier file.
- **Stopping a bot** goes from the daemon to the runner to the helper:
  SIGTERM, the grace, SIGKILL. Where the runner does not answer, the
  daemon stops its unit, which ends every process in its control group.
- **Stopping all bots by hand** is two commands, in this order:
  `systemctl --user stop garam-bot-daemon.service`, then
  `systemctl --user stop 'garam-bot-runner@*' garam-bots.slice`. A
  daemon that runs starts the bots of stopped units again. Stopping the daemon alone ends
  them through the lease below.

**The bots run under limits**
([ADR-0469](./adr/0469-a-bots-conversation-and-its-commands-are-limited-apart-each-command-in-a-group-of-its-own-that-is-ended-first.md)).
The two groups and their ceilings are built, with what ends first by
score, the lines to the bot and the person, the wait for room and
`garam-big`, the line in Settings and the named slice. The owner's
limit of all bots is the daemon's, kept in its state folder and set
through interface 12 (PLACE-4): the wait for room and each new unit
read it at once, a lower one takes hold as use falls, and a standing
ceiling is raised by the owner's change alone. A named slice holds the
bots in a slice of their own below it, `<name>-garambots.slice`, put
there by a drop-in of the runner template, so that only theirs is read
and set. The wrapper leaves no command line of garam's own where it is:
garam gives the engine its tool servers over HTTP, so it starts none
through the shell prefix.

- A bot's unit is delegated. Its runner keeps the sandbox, its helper
  and the adapter in a group with no limit of its own, has the engine
  join a group for the conversation before it starts, and moves each
  command of an engine that takes a shell prefix into a group of its own
  before it runs. So the conversation's limit ends nothing that keeps
  the workspace
  ([ADR-0472](./adr/0472-what-keeps-a-workspace-runs-outside-the-conversations-group-and-the-engine-joins-it.md)).
  Claude Code is the one engine measured; any other keeps one group
  under the bot's limit.
- Both moves are asked for over a socket the sandbox sees: the process
  that connected is moved, to the conversation's group where it is in the
  sandbox's, to a command's where it is in the conversation's, and no
  limit is set. A command's connection then says when the command is over, and
  the runner answers which limit ended it, or ends what is left where the
  wrapper is gone without saying so
  ([ADR-0471](./adr/0471-a-wrapped-commands-connection-also-says-its-end-and-a-command-whose-wrapper-is-gone-is-ended-whole.md)).
- A command of the shell tool, and one behind `garam-big`, waits until
  the daemon admits it: its runner asks over a socket in the daemon's
  runtime folder, which the sandbox does not see, and keeps the
  connection while the command runs. The daemon reads the slice's memory
  use and the PC's available memory. With no daemon to ask, the runner
  admits the command.
- A unit holds at most 64 command groups; further commands share one
  more. An empty group is removed when the next command comes.
- The daemon sets the unit's, a browser unit's and the slice's ceilings
  on the user manager, from the PC's size and the workspace's
  `resources`, which lower them. The numbers and the reason limits are
  off are in `bot/pkg/hostworkspace` and the daemon protocol
  (`bot/api/daemon/v1alpha1`, PLACE-3).
- A runner started by an earlier version runs on without limits until it
  ends. The slice's ceiling waits while one runs under it.
- Where the system delegates no memory controller, or a runner is no
  unit, bots run without limits, and the daemon says why to what asks
  it.

## What the runner keeps closed

`--die-with-parent` and the parent-death signal gave three things. Each
has a holder:

| What it gave | What gives it now |
|---|---|
| No process of a sandbox outlives its supervisor | The chain is the same with the runner at its top, and `KillMode=mixed` on the runner's unit ends what the chain would miss, once the runner itself has ended: told to stop, it first waits for its engine to have renewed its login |
| No bot works where nobody can stop it or change its rules | The lease: the daemon holds one connection open to each runner. Two minutes after it closes with no daemon back, the runner saves the end of a task that has one and ends |
| A stopped daemon leaves nothing open to the network | The runner's proxy ends with it, and no rule is widened without a daemon |

- **The two minutes** are longer than a failed start and its fallback
  and are the one interval in which a bot works with no daemon. It works
  under the rules last in force and is given no new task. The clock is
  the monotonic one, so a PC that slept does not end its bots on waking.
- **What is saved** is the end of the session's last task, where it has
  one: what the bot said, at most 1 MiB, that it called a tool, and how
  it ended. What a tool was called with or answered is left out. It is
  in the workspace's folder, mode 0600, outside the sandbox. The next
  daemon moves it to the message's record before the bot's host is
  answered: a task that finished meanwhile is not run twice.
- **A task that had not finished** after the two minutes is stopped, and
  nothing of it is saved. It runs again from its start, also where it
  had used a tool already, so what that tool did can be done twice.
- **A message of a controller's** has no record at the daemon. The saved
  end of its task is kept with the Bot's messages, until the controller
  hands the message out again and is told of it, or a conversation of
  the Bot is deleted.
- **The unit carries the daemon's hardening**, line for line:
  `NoNewPrivileges`, the system call, address family and namespace
  filters. A check in `bot/` fails when the two units differ in them.
- **The runner's folder** is `$XDG_RUNTIME_DIR/garam-bot-runners/<id>/`,
  the person's alone. The control socket takes the person's own uid
  alone, by peer credentials, as the daemon's does. It is not under the
  daemon's `RuntimeDirectory`, which systemd removes at each restart.
- **What no workspace may be shown,** as a bind or a folder that holds
  one (`otherPrincipalsPath`), gains: the runners' folders, the folder
  of the versions with its partial downloads, the launcher's state and
  the copies of data beside it, and the one folder that holds the
  `sluice` folders of every generation. One exception is by exact path:
  the adapter the workspace runs, read-only, and nothing beside it. A
  test in `bot/` holds each of these from inside a sandbox, by a write,
  a read and a listing.
- **A narrower rule applies at once.** The daemon sends the runner a
  host taken away, and open connections to it are closed. Everything
  else that changes a workspace waits until the bot is idle.
- **Developer mode turned off ends every runner at once**, busy or not,
  because a runner started under it has no sandbox. A runner of a newer
  protocol says so too, and is ended by a signal.
- **A workspace whose bot is gone or stopped is stopped,** as where the
  bot was deleted while no daemon ran. The daemon compares each
  workspace's bot, by name and identity, with those it holds, at its
  start and every minute.

## Taking runners over

A starting daemon lists the runners' folders and connects to each before
it says it is ready.

- **The protocol has a number.** A daemon speaks its own protocol and
  the one before it. Within one number, members are only added.
- **Three calls never change with the number:** the version, which also
  says whether the runner is of developer mode, the lease, and
  `finish`, which has the runner take nothing new, and once the task in
  hand has ended save its end and end itself. Any daemon can
  therefore keep any runner alive and let it end.
- **A runner runs the version its daemon names.** The daemon writes the
  version into the runner's folder before it starts the unit, and the
  launcher runs that one. While the daemon's own version is on trial it
  names the version before, where that is on disk and allowed, and moves
  no bot, so going back meets no runner newer than itself.
- **A bot moves when it is idle.** After the trial, the daemon stops the
  runner of a bot with no task and starts one of its own version. A
  runner is therefore at most one long task behind.
- **An update that would strand a runner waits.** The new version's
  manifest names the protocols it speaks. Where a runner speaks none of
  them, the running daemon stays the only daemon, sets the bots' drain
  flag so that each ends the task in hand, keeps new messages in their
  inboxes, and then lets the new one start. No task is cut; new ones
  start late, and the app says which bot it waits for. Those bots'
  runners start under the new daemon's own version, since it speaks no
  earlier one.
- **An older daemon that meets a newer protocol,** as after an
  administrator put an earlier package back, holds the lease and asks
  the runner to finish. It starts no second runner for that bot, keeps
  its messages in the inbox and says which bot it waits for. The task
  goes on with its model and its network; a tool call that needs the
  daemon is answered with an error the bot can read. The end the
  runner saved is read where the older daemon knows its form, and
  otherwise the message is given again.
- **There is never a second daemon.** Two would write one state folder,
  one set of message records and one socket.

Four things would end a running task at a takeover, and none does:

- Acquiring a workspace resolves a bot's hosts again, and a different
  answer replaces the workspace. For a bot with a task in hand the
  daemon keeps the workspace and applies the difference later.
- The host child of the next daemon meets a session of another spec. A
  session with a running task is read to its end before it is deleted.
- The host child ends. It reports nothing of the task in hand, whose end
  the next one tells.
- A task was run again on another account. The message's record holds
  the attempt, so the next host reads on the run in hand.

The account a bot runs on may change while its workspace runs on. The
next daemon reads from the workspace which account that is, holds a
limit its task meets against that one, and moves the bot to the account
chosen since only once the task has ended.

**A bot that was to stop after its task** still finishes it. The daemon
keeps which message the stop waits for; after the restart the bot is
shown as stopping, its host takes that message alone, and it stops once
the task has ended (interface 12's STOP-10).

## What a bot is served while something is replaced

| What it uses | While the daemon is replaced | While the app is replaced |
|---|---|---|
| The model over a subscription | runner's proxy; not touched | not touched |
| The model over an API key, and hosts with a secret | `sluice` under its keeper; not touched | not touched |
| A token `sluice` asks the app for | not touched | the keeper holds the request until the new core connects |
| A tool of the hub, and the screen's | the proxy beside the engine holds the call until the daemon serves the bot's tool socket again | the daemon holds a call nobody has taken, for 60 seconds in a handover instead of 5 |
| The adapter's own token | written again by the new host child | not touched |

- **No call is lost in hand.** Before either is replaced it takes no new
  call and finishes those it has. A tool call ends within two minutes by
  its own deadline, so the wait is bounded; the window stays usable
  during it.
- **A call that waits is made once.** The bot's tool sockets are the
  daemon's. They stay in the bot's folder when it ends, and the next
  daemon puts its own in their place. The adapter's proxy, which is in
  the sandbox and outlives both, tries a call again for up to five
  minutes, and only one of which the daemon had taken nothing: it sends
  the call's body once the daemon has asked for it. The daemon asks once
  it knows the task the bot has in hand, which the bot's new host tells.
- **The next app takes the calls.** The app that ends says so
  (interface 12's CALL-11), answers what it took and takes no more. A
  daemon that starts waits as long for the app it served before.
- **The keeper holds `sluice` for the apps that come and go**
  (`garam-desktop/internal/egress`). It is the app's own program, run as
  `garam-desktop egress-keeper` in `garam-egress@<generation>.service`.
  An app that hands over leaves it, and the next one connects to it. It
  ends when the person quits the app, and by itself after two minutes
  with no app. Where the unit cannot start, `sluice` is the app's own
  child and ends with it, and so it is where the home folder's path
  leaves a socket in a generation's folder no room.
- **The table is the new app's.** `sluice` keeps it in memory with its
  open connections, and the new app puts the whole table again, which
  ends none of them. The keeper listens on the socket `sluice` asks for
  a token at, passes each question on to the app, and holds one that
  comes while no app is there for up to a minute.
- **`sluice` changes only when its program does.** Its control API holds
  within one release, so a new release starts beside the old one: a
  generation, named by the first six digits of a hash of the program,
  with a folder of its own below the one that holds every generation. A
  link there names the one in use. It moves once the new one has a
  table, and each new request of a bot goes where it points. The old one
  ends when its last connection has, or at once where its table grants a
  bot something that the new one does not: a secret, a host or a model,
  or where its table has an address inside a network that the owner
  confirms no more (ADR-0454).
  A model key whose limit of the day is reached is granted no more.
  What a table grants is written down before `sluice` takes it, so a
  change that is cut off leaves none that grants more than is known.
- **What was taken back is gone, whoever gave it.** The new app may not
  put its table yet, as where the keyring is locked. Where a secret is
  taken back meanwhile, or an organization denies one, it empties
  `sluice` and ends each other generation that grants it. The bots have
  their secrets again with its first table, and the CA of each stays, so
  a process of a bot's that runs trusts the gateway still. Taking back
  answers that it failed, and is tried again each minute, where a
  gateway may hold the secret still.
- **A bot reaches the gateway in use and no other thing of it.** The
  runner outside the sandbox opens the connection, to the socket of that
  bot. The folder of the generations, with its keys and control sockets,
  is one no sandbox shows (§What the runner keeps closed).
- **A sign-in to an engine in progress** delays the daemon's replacement
  until it ends.

## Versions on disk and the launcher

- **The person's versions** are
  `$XDG_DATA_HOME/garam/versions/<version>/`, folders 0700 and files
  0500, holding the app, `garam-bot`, both adapters and `sluice`.
- **The package's version** is in `/usr/lib/garam/<part>` as root's.
- **`/usr/bin/garam-desktop` and `/usr/bin/garam-bot` are the
  launcher** (`garam-launch/`), one small static program the package
  installs. It picks the version, checks it, and executes it in its own
  place. The units, the desktop entry and the AppArmor profile go on
  naming these paths.
- **It picks for three starts:** the app, the person's own daemon, and
  the runners of that daemon. Every other command of `garam-bot`, a
  daemon with another state folder, and whatever root starts, as through
  `pkexec`, is the package's.
- **It keeps no one from starting.** Where it cannot write its record
  down, as on a full disk, it starts a version by what it reads: the one
  that last passed, the one before that, and then the newest on disk.
  One that did not pass is then on no trial and has no copy of its data,
  so it comes last. One that was undone is never run, nor one that
  cannot read the data. A runner starts from the version its daemon
  names whether that is written down or not, and from the package's
  where the version is on disk no more. Only data that could not be made
  to fit any version holds a start up (§Data written by a newer
  version).
- **An app that is opened beside one that runs** is told so. It never
  opens the data nor takes the app's name on the bus. It raises the one
  that runs, or says on the screen that that one does not answer
  ([ADR-0426](./adr/0426-a-web-page-opens-a-seat-request-in-the-desktop-app-by-a-garam-address-that-only-moves-the-screen-and-the-app-is-one-to-a-session-bus.md)).
  Any version can do that, so two package upgrades under an open app
  leave its icon working. Where the one that runs was told to end, the
  launcher waits for that, up to 10 seconds.
- **A version is run only once it is turned on.** Unpacking one turns
  nothing on. The person's press records that version as turned on, in
  the launcher's state, for the app and for the daemon apart. The
  package's version is turned on by being installed. A sign-in or a
  daemon's restart between the download and the press runs what ran
  before.
- **It runs the newer** of the version turned on and the package's, less
  those it refused. In the place of one turned on that it refused is the
  one that last passed, where that is newer than the package's. A runner
  is the exception: it runs the version its daemon names (§Taking
  runners over), if that one was turned on once.
- **Before a version's first start the launcher copies the data** the
  version will write, and only then starts it, whether a press or a
  package brought it. This start begins its trial.
- **It refuses a version of the person's below the highest that ran,**
  except the one it recorded as the version to go back to.
- **A package version that went down** is an administrator's choice. The
  launcher records the package's version at each start, sees that it
  fell, and turns the person's versions above it off. The package's
  version then runs though it was undone before, and nothing above it is
  gone back to.
- **Where an administrator turned in-app updates off,** the launcher
  runs the package's version alone, and the person's are left on disk
  unused.
- **What is kept** of the person's is, for the app and for the daemon,
  the version in use, the one that last passed and the one that passed
  before it, and any that a runner or keeper still runs from. The
  launcher writes down each
  process it becomes, by its number, when it started and the boot, and
  the cleaner takes no version one of them runs. No lock is held for a
  program's life: a descriptor a daemon inherits would reach its bots'
  sandboxes. Every other version that either part ran, or that is below
  what either runs, goes at the next start, though the other part never
  ran it: a press changes the app alone at first. One that ran and is
  brought anew, as after the package went down, is a download again. A
  download that nobody pressed goes once a later one lies there whole
  and checked, and what was begun of one goes once that version or a
  later one runs.

The launcher's state is `$XDG_DATA_HOME/garam/launcher/`, with the
copies of data beside it. The app and the daemon have a file and a lock
each, so that no daemon or runner waits while the app's database is
copied. A file is replaced whole. A third lock, held for a moment, is on
what both share: the versions on disk and which processes run from them.

**What the launcher and a program tell each other** is in
`garam-launch/internal/launch/contract.go`, and the app and the daemon
each keep their side by themselves, since `bot/` imports nothing of
garam. The program reads variables that begin `GARAM_LAUNCH_`, and takes
them out before it starts anything: the folder of this run, the launcher
to call, how long the trial still is, for a daemon the version before
and its folder, and for an app that another one runs already. It leaves
three marks in the folder, each on the disk before it goes on: `ready`,
`passed`, and `ended` with the seconds it ran, as soon as it is told to
end. Each run has a folder of its own, which goes once the launcher has
written down what it read there.

## What the checks stop and what they do not

Before each start of a version in the person's folder, the launcher
checks its manifest's signature, product and architecture, and the
SHA-256 of every file. The package's version is root's, as the launcher
is, and is not checked again.

**What every reader of a signed manifest holds to,** the launcher and
the app's download alike (`lib/versions`):

- The product, the system and the architecture are its own, and the
  version is the one asked for.
- The version is above the one that runs and not below the highest that
  ever ran. An old signature stays good, so nothing else stops an old
  release from being offered again. A person who goes back and the
  launcher that falls back run a version they recorded, and are not held
  to this.
- Whether it is a pre-release is told from the signed version itself.
  What `index.json` says of it has no signature.
- One good signature by a known key is enough, whatever others are
  beside it. `gpgv`'s exit code says only that all are good, so a script
  that uses it reads its status lines.
- The keys are those of the package, under `/usr`, and of nowhere in a
  home.
- A key that expired or was revoked is told apart from a good one, which
  `gpgv`'s exit code does not do either. A download signed by expired
  keys alone is refused. A version on disk is judged by the date of its
  signature (§Replacing the signing key).
- The size and the hash hold before anything is unpacked, and a link, a
  device, a `..`, a name given twice, a file not listed and one larger
  than listed are refused.
- The system part, the runner protocols and the forms of the data are
  compared before the version is turned on. `urgent` is shown and
  decides nothing.
- `date` is when the commit was made. It is shown, and is no proof that
  a version is the newest.
- The `update.json` a package installs has no signature, and only root
  can write it. A program takes it as the package's word about itself
  and about no other version.

- **It stops** a file that was damaged or half written, an archive that
  is not garam's or is for another machine, one the server changed, and
  a version older than one that ran.
- **It does not stop code that runs as the person.** Such code can
  change a file after the check and before it is run. The adapters and
  `sluice` are run later than the check, by the daemon and the keeper.
  It can as well change the launcher's state, or the menu entry that
  starts garam. garam has no defence against it and had none before: it
  reads the person's files and can reach the app's keys as the app does.
- **A bot is kept out by its sandbox,** and not by the check. The
  sandbox shows it neither the versions nor the launcher's state (§What
  the runner keeps closed).
- **A bot in developer mode is code that runs as the person.** Nothing
  here stands in its way.
- **AppArmor's label is no proof of a signature.** The launcher's
  profile stays on what it executes, and on what that executes. Code
  that runs as the person and changes a file after the check gets the
  user namespace Ubuntu withholds from it. It can get that today by
  running `/usr/lib/garam/bwrap`, whose profile (ADR-0361) is as open.

## What is downloaded and what is checked

A release also publishes the image of garam's programs for the Linux
of a Mac and its signed list, which this page's updates do not read;
[desktop-app.md](./desktop-app.md) §Packaging owns them
([ADR-0501](./adr/0501-on-macos-garams-programs-run-from-a-verified-read-only-disk-of-their-releases.md)).

A release tag publishes, beside the packages and under the same
immutable `garam/<version>/` path, one archive of the version's files
and `update.json` with a detached signature by the packages key,
`update.json.sig`. The archive is `garam-<version>-linux-amd64.tar.gz`
and holds the five programs of §Versions on disk and no folder.
`tooling/update-bundle.sh` makes, signs and checks the three, and is
authoritative for their form. `update.json` names:

- the product `garam`, the system and the architecture, since the same
  key signs mvmd's packages and the browser target's pin;
- the version, its date, and the oldest version it may follow;
- each file's path, size, mode and SHA-256, and the archive's;
- the runner protocols it speaks and the system part it needs;
- for the app's data and the daemon's, the form it writes and the oldest
  form whose readers can still read it;
- a line of text where it closes a hole that is urgent.

The package carries the same `update.json`, unsigned as all of a
package's files are, at `/usr/lib/garam/update.json`, so the launcher
reads one form for both. The protocols and the data forms are read off
the code as a release is made (`cmd/release-facts` in `bot/` and in
`garam-desktop/`). The version it may follow, the system part and the
urgent line are what a person sets in `packaging/release.json`.

- **Today's signatures do not reach the app.** The `.deb`, `.rpm` and
  Arch signatures and the repositories' are checked by a package manager
  or by hand. The app reads `index.json`, which is not signed, and only
  compares versions.
- **The key** is the one the package installs at
  `/usr/share/garam/packages-key.asc`, root's, so nothing in the
  person's folder decides what is trusted. The daemon checks the browser
  target's pin against the same file (`bot/pkg/browserpin`).
- **What the app refuses before it unpacks:** another product, system or
  architecture, a version other than the one asked for, one not above
  the running one, and one above what the running one may be followed
  by. In the last case it takes the release between first. The launcher
  refuses again at the start, and its refusal is the one that counts.
- **Unpacking** takes only the regular files the manifest lists, at the
  size it lists. It refuses an absolute path, a `..`, a symbolic or hard
  link, a device, a name given twice, a file the list does not have and
  a listed file that is missing. It writes into a hidden folder that is
  hashed, synced and then renamed.
- **A download cut short** continues from its partial file and is hashed
  whole. Nothing is unpacked before the hash holds.
- **A full disk** is asked about first: the download starts only with
  three times the unpacked size free. A write that fails removes what it
  wrote and leaves the running version alone.
- **A version the package installed already** is not downloaded. The
  app's next start runs it, and Settings says so.
- **A home that runs no programs,** mounted `noexec` or refused by a
  policy such as fapolicyd's, is found by running the new version's
  self-check before the button is shown. There the app offers the
  package's update instead and says why. It names the home only where
  the system refused the permission. A check that ended in any other
  way, as where a library is missing or it took too long, is said to
  have not started and no more.
- **A PC whose clock is behind** the signature's date is told to look at
  its clock, and not that its key is too old. The next check tries
  again.
- **What the app compares with is the version it is,** read once as it
  starts. A package's upgrade puts another in its folder while it runs.
- **An urgent release** shows its line beside the button, and that is
  all it does. It turns itself on for nobody and ends no task: the owner
  presses, and a busy bot moves when its task has ended, as at any
  update. The app names the bots still on the version before, and the
  owner can stop one.

**What a server that was broken into can do.** It holds no signing key,
so it can make no version of its own and bring back none older than the
one that ran. It can:

- hide a new release, or answer nothing;
- offer a release newer than the installed one that is not the newest,
  so that a hole closed since stays open;
- learn which addresses ask, and when.

The app cannot tell these from a quiet month. It shows the version and
the signed date of what it offers and of what runs, which a person can
hold against the release announced elsewhere. The repositories' listings
have the same limit (ADR-0376).

**Signing stays this way until after general availability**
([ADR-0464](./adr/0464-update-signatures-stay-openpgp-by-the-packages-key-until-after-general-availability.md)).
Metadata that expires, as TUF's does, would limit how long an old list
is taken for current, and would stop every installed copy's updates
where its signing stopped. A release can publish such metadata beside
today's files later, so installed apps can move. The security review
before general availability reads this again.

## Replacing the signing key

The signing subkey expires on 2028-12-13. ADR-0322 has a new subkey
issued under the same primary; this is how it reaches an installed
garam.

1. By 2028-06-13 the new subkey is issued, and a release still signed
   with the old one carries the public key with both. The key is root's,
   so this release raises the system part's number and the password is
   asked for once.
2. Until the old subkey expires, `update.json` carries a signature by
   each. One that verifies is enough.
   [packaging/README.md](../../packaging/README.md) §Replacing the
   signing key has the steps of the release itself.
3. After it, the new one signs alone. A PC that took no release in those
   six months cannot check what it is offered. The app says so and
   offers the package's update.

- **A version on disk stays good when its subkey expires.** A signature
  is judged by the date it was made. A version signed before the expiry
  goes on starting after it.
- **A revoked subkey** ends what it signed where the revocation says the
  key was stolen. The launcher then runs the package's version. A
  revocation that says it was replaced leaves earlier signatures good.
- **A PC registered to a repository** holds another copy of the key,
  where its registration put it. This design does not renew that one
  (§Open questions).

## The button

The download is in the background and says nothing until it is ready.
Then the notice shows **Update** and nothing else changes until it is
pressed.

1. **It waits for what cannot be handed on.** The page writes what it
   holds, as at a close, and asks the person where something cannot be
   kept. Then it waits for an open dialog, a sign-in or an upload in
   progress, a code or a secret that is typed, and every write the page
   asked of the core and has no answer to yet. Those are counted where
   the page reaches the core, whichever screen asked. The notice says so
   and offers **Later**, which leaves the version for the next start.
   The bots' tool calls go on for as long as this takes.
2. **Getting ready.** The version is recorded as turned on for the app,
   so that the app's next start runs it whatever happens below. A
   sign-in to garam that would be renewed soon is renewed now, while the
   window works on. The app takes no more tool calls (interface 12's
   CALL-11) and finishes those in hand, for 30 seconds at most. A call
   that takes longer is made again by the bot's engine or fails there,
   as at any end of the app. Where the person is busy again by then, the
   app takes the calls again and is back at step 1.
3. **The page is handed.** A still picture of it stays on the screen
   and the page ends, so that it writes nothing any more. The app closes
   the hub's database and starts the launcher. It gives its view over a
   socket pair the new process inherits, whose other end only the old
   process holds: the space, the screen shown, the scroll, what is typed
   and not sent, the open dialogs, and where the window is. The pair has
   no name in the file system for another program to open. Nothing of
   the view is written to disk or a log, because a personal page's words
   are not. A field for a secret is never in it. The launcher passes the
   descriptor on (`GARAM_HANDOVER`) and reads nothing from it. Where the
   launcher has not said `begins` after 3 seconds, the picture says that
   the data is being copied, until it does.
4. **The new version shows itself.** The launcher copies the data and
   starts the version, which migrates it, opens its window on the same
   view and says over the pair that its page is drawn. Then the old
   process exits, and only then is the version ready to the launcher and
   does its core begin to deliver, share and fire automations. The app
   is one to a session bus
   ([ADR-0426](./adr/0426-a-web-page-opens-a-seat-request-in-the-desktop-app-by-a-garam-address-that-only-moves-the-screen-and-the-app-is-one-to-a-session-bus.md)):
   the new version, started with the pair, waits in the bus's queue for
   the name, which it has as the old process lets go of it. A launch
   meanwhile reaches the old one, which passes it on over the pair. A
   self-check of a version is answered before the name is looked at.
5. **Where it does not show itself** within 20 seconds, or exits, the
   old process ends it and starts the launcher again with the version's
   number in `GARAM_HANDOVER_UNDOES`. The 20 seconds are the version's
   alone: the launcher says `begins` over the pair as it becomes the
   version, once the data is copied, which takes minutes for a large
   database on a slow disk. A launcher that says nothing for 15 minutes
   is ended too. The launcher puts the data back and starts the version
   before, on the same view over a pair of its own. A version whose
   launcher ended before its trial was written down is passed over at
   this start alone, since it never ran. The old process does not go on
   with its own window: its database is closed, and the launcher alone
   puts data back. Where that one does not come up either, the old
   window says to open garam again.
6. **The daemon follows.** The new version records itself as turned on
   for the daemon and asks the user manager to restart one that runs,
   once no sign-in to an engine is in progress. An app that finds this
   step not done, because the PC went off, does it at its next start.
   Where the daemon went back, the app says so with **Try again**.
   Settings › This computer names the bots that still run on the
   version before (interface 12's WS-3): until the daemon's trial is
   over, and then until the task in hand has ended.

**A release that asks not to wait** says why in the notice, and does
nothing by itself: it is turned on by the press alone and ends no task.

**A personal errand's bot** is a part of the app: it stops with it, and
goes on in the same conversation once the next one begins.

**Work that ran again.** A task goes on through all of this. Where a
runner found no daemon for two minutes, its task is given again from the
start, and the chat says so in one line before the answer (interface
12's MSG-15). One that is read on says nothing.

The app and the daemon are replaced one after the other, and each works
with the other's previous version, as interface 12's releases already
let them.

**Two web views on one data folder.** While both windows exist, two
processes hold WebKitGTK's data folder. Measured with WebKitGTK 2.52.6,
both writing `localStorage` and IndexedDB for six seconds, three times:
no error and nothing lost, and a third process reads what both wrote.
The second does not see what the first writes after it opened, which is
why the old page ends before the new version starts.

**On a PC that takes garam from a repository** the button is there too,
and the system update goes on working. The newer of the two runs, and
neither ends a working bot. This replaces what ADR-0376 decision 10 has
the notice say. Where an administrator turned in-app updates off, the
notice says that they manage the updates, and names no way they come:
such a PC may take them from no repository.

## A version that does not start

A version is **on trial** from its first start until it has run for ten
minutes in all since its last bad end. The app and the daemon have a
trial each. **At the second bad end with no good one between, the
launcher goes back** to the version that ran until then. That is the one
that last passed, or one whose own trial the new one began over, which
then goes on from where it was. One of those that was undone, or is not
as it was signed, is passed over. A bad end is any of these:

| Part | Before it is ready | After |
|---|---|---|
| App | no confirmation within 20 seconds, or an exit | an exit that was not a quit |
| Daemon | not ready within 30 seconds, or an exit | an exit systemd did not ask for, or a watchdog of 30 seconds not answered |

- **The launcher judges at the next start,** from the marks of the run
  before (§Versions on disk and the launcher). A run with no `ended`
  mark ended badly. One that was told to end and was not ready by then
  did so where it had 20 seconds: a person closes an app that shows
  nothing, and systemd ends a daemon that does not get ready.
- **The app confirms** once its page is drawn and listens for the close
  of the app. **The daemon is ready** once it has taken the runners over
  and before it runs a bot.
- **A quit is told apart from a failure** by its mark, which is made as
  the end is asked for: a close, a signal, or login1's word that the PC
  goes off. A quit of a version that was ready forgets the bad end
  before it, and the time it ran counts on.
- **What ends with the PC or the sign-in is no failure** of a version
  that was ready once: a loss of power, a flat battery, or a sign-out,
  at which GNOME takes the screen from an app before it can say so. The
  launcher knows it by the boot and, for the app, by the sign-in that
  logind names, each written down at the start and compared at the next.
  It asks logind since GNOME gives an app no `XDG_SESSION_ID`. A sign-in
  that logind does not name may have ended, and the end is not counted.
  The daemon is told to end at a sign-out, by systemd.
- **With nothing to go back to there is no trial,** as after the first
  install: it would decide nothing.

- **At a press the first failure is enough** for the app, since the old
  process is still there. It ends the new one and has the launcher put
  the data back and start the version before on the same view (§The
  button).
- **The daemon** is a `Type=notify` unit, ready once it has taken the
  runners over and answers its socket. systemd starts it again after a
  bad end, so going back takes no one's hand. Until it has answered on
  its socket it says nothing, and after that every 10 seconds. The
  runners' lease outlasts two failed starts and the pauses between them.
- **After it confirmed, the app** is opened again by the person. The
  opening after the second bad end gets the version before.
- **A PC that lost power before the version was ever ready** counts as
  one bad end, since nothing tells it from a version that does not
  start.
- **A package's version is on trial as well,** whoever installed it. The
  launcher goes back to the version that ran until then, in the person's
  folder or at `/usr/lib/garam-previous/<version>/`. Where neither has
  it any more it takes the one that passed before, and then the newest
  version on disk it has not refused. The package itself stays
  installed.
- **How the package knows what to keep.** Its preinstall links the
  version it replaces into that folder, beside those already there, and
  its postinstall has the launcher, as root, take away those nobody
  needs. Root reads no person's launcher state. Each person's launcher
  leaves what root goes by: an empty file
  `/var/lib/garam/passed/<app or daemon>_<version>_<random>`, in a
  folder anyone may add to and remove only their own from. Its owner
  says for whom that version last passed. What stays is every version so
  named, one for each person and part, and the one just replaced: bots
  may work on from it, and a person who has not started it yet has no
  word on it. So several bad packages in a row leave the last good one
  in place. One that failed stays for one more package at most, and no
  launcher it failed for goes back to it. A name only keeps a version on
  the disk; a launcher goes by its own state alone. The same version
  installed again changes nothing.
- **What does not count in that folder.** A name whose owner has no
  account any more keeps nothing; `getent` says so, since an account may
  come from elsewhere than `/etc/passwd`, and where it cannot say, the
  name counts. A server of accounts that does not answer can look like
  one that knows nobody, so the name counts until its owner is not found
  at a second package in a row. `/usr/lib/garam-previous/.missing` holds
  who was not found at the last. Anyone can fill the folder, so root
  reads 10,000 names at a time and takes away each that does not count.
  A folder in it is no name: an empty one goes, and one that holds
  something stays, since root deletes nothing inside another person's
  folder. Past 1,000,000 of those the names are taken as not all read. Where there were more
  it takes no version away, since one of the names unread may be
  someone's, and the next upgrade meets fewer. A person's launcher
  remembers the name it left and does not list the folder.
- **The refused version is not started or offered again**; a later one
  is. While the app runs in its place, a notice says so in one line with
  **Try again**, and Settings › This computer keeps both once the
  notice is closed. A closed notice does not come back for that version,
  unless it was tried again and failed again. Trying again has the launcher forget that it was
  undone. The next start picks it as if for the first time, on a trial
  and a copy of the data of its own.
- **After the trial nothing goes back by itself.** A later release is
  the repair, as ADR-0376 decision 11 has it for the repositories.

## Data written by a newer version

**The launcher alone puts data back,** since after a loss of power no
other process of the old version is there to do it. Before it starts any
version it makes the data fit that version, and it finishes a step that
was cut off before it does anything else.

- **The copy** is the app's or the daemon's, made before that part's
  first start of a version, when its old process writes no more: the
  app's database whole and its other files, which are replaced by
  rename, as hard links; the daemon's `state.json` and message records.
  No bot's workspace is copied. It is deleted when the trial has passed.
- **Where the new version was never ready,** going back always puts the
  copy back. Nothing is lost: a new version only migrates until it is
  ready, and the core's background work and the daemon's begin after.
  A version that cannot mark that it is ready does not begin them.
- **A copy that cannot be made,** as on a full disk, leaves the new
  version for a later start, and the version before runs.
- **Where it was ready once,** the data stays as it is wherever the
  version before can read it, and what was written meanwhile is all
  there.
- **A form changes over two releases** to make that the rule. The first
  reads both forms and writes the old one; the second writes the new
  one. An added table or column is no new form. The database records the
  oldest form whose readers can read it (`oldest_reader`), and
  `store.go` opens a database newer than itself where that allows it,
  instead of answering `ErrNewerSchema` for each. The versions with the
  launcher are the first that do. An update in the app follows no
  version that could not read its data back (§What is downloaded, the
  oldest version it may follow).
- **The daemon's Bots follow it** from the form that names a
  WorkspaceClass to the one that states resources
  ([ADR-0442](adr/0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)):
  the first release takes both and keeps the old one in `state.json`,
  with what it has no place for in a member the version before passes
  over.
- **A package can skip the release between.** If its version is then
  undone after it was ready, the version before cannot read the data,
  and the launcher puts the copy back. What was written since, by at
  most ten minutes of running, is not merged. The newer data is kept
  whole in a folder of its own, as sealed as it was, until the person
  deletes it, and the app says from when to when the writing is missing
  and where it is. Three effects follow:
  - What the server or another device holds comes back at the next sync.
  - What the copy still lists as unsent waits for the person to send it,
    since it may have gone out.
  - A message a bot finished in that time may be given to it again.
- **An app that still meets data it cannot read,** as after an
  administrator put a much earlier package back, refuses to open it and
  names the version that wrote it.

## Packages and the system part

- **The package keeps** the launcher, the units, the AppArmor profiles,
  garam's copy of bubblewrap, the polkit actions, the key, and one whole
  version, so that a first install works with no download.
- **The first package with the launcher** finds none before it, and
  keeps nothing to go back to: the programs of a package without one are
  at other paths and leave no marks.
- **`apt`, `dnf` and `pacman` cut no bot.** The postinstall restarts
  each person's daemon as now, and the runners are not in that unit. An
  open app says a restart will bring the new version, and its button
  does it.
- **A package's version falls back too** (§A version that does not
  start). The link its preinstall makes costs no space until the files
  differ.
- **The system part has a number,** `systemPart` in the installed
  `/usr/lib/garam/update.json`, raised only when a unit, a profile, a polkit action, the launcher, the
  signing key, or a library or program it depends on changes. A version that needs a
  higher one asks for the password once, through a polkit action whose
  text says what changes. The new version waits for it and is not turned
  on before.
- **The package is downloaded as a version is,** in the background, and
  the notice says that it asks for the password. The press asks for it
  before anything else, so a person who gives none has lost nothing. The
  package's scripts start the daemon again, as at any upgrade, and the
  app then changes as §The button says. A PC without `pkexec` or without
  the helper, and a session that is not the active one at the PC's own
  screen, as over a remote desktop, gets the notice that names the
  download page.
- **`packages.json`** lists a release's three packages with their sizes
  and SHA-256, and `packages.json.sig` signs it as `update.json` is
  signed. It is a file of its own because the package holds
  `update.json`, and no file can hold the hash of what it is in.
  `tooling/update-bundle.sh sign` makes both, and `check` holds a
  release to them.
- **The root helper trusts nothing the app tells it**
  (`/usr/lib/garam/garam-install`, `garam-launch/internal/install`). It
  reads `/etc/garam/update.conf` itself and does nothing where in-app
  updates are off. It runs each program by its path. It takes the signed
  list and the package on its standard input and no path of a file. It
  holds the list to the packages key as it is now, to this system and
  architecture and to a version above the installed one. It copies the
  package into a folder under `/var/lib/garam` that root alone reads,
  and holds the copy to the size and hash listed for the package manager
  that installed garam, and to the name `garam` and the architecture the
  package says itself. Then it hands the copy to `apt-get`, `dnf` or
  `pacman` with an environment of its own, and reads the installed
  version back. It is not ended with the app, which would leave a
  package half installed. A second install waits for the first and is
  checked after it, so it puts no older package over a newer one. A
  package that has not come whole within two minutes is given up, and
  holds up no other.
- **What the password buys is that one step.** The polkit action
  `sh.garam.update` runs the helper's `install` alone, asks each time,
  lets the active session at the PC ask and no other, and can do no more
  than install a newer package that garam signed.
- **An administrator turns in-app updates off** in
  `/etc/garam/update.conf`, by the line `in-app-updates = off`. Any
  value but `on`, and a file that cannot be read, turns them off as
  well. The app then downloads nothing and says
  updates come with the system's.
- **Removing the package** stops the units of everyone signed in: the
  daemon first, which would start a bot's unit again, and then the
  bots' units and `garam-bots.slice`. What is left in a
  person's folder is started by nothing.
- **A package from before the runners put back** takes no runner over,
  and would run each bot a second time beside one that goes on. The
  daemon that is stopped for it reads its own installed unit file, sees
  that the next daemon names no runner's unit, and ends every workspace
  before it exits. Where no daemon ran meanwhile, the runners' two
  minutes end them.
- **AppArmor.** No profile names a path in a home, since any program of
  the person could put a file there and gain the user namespace. The
  launcher's profile stays on the process across its exec (§What the
  checks stop and what they do not).
- **The first move to this design** cuts the bots once, because their
  workspaces are still the old daemon's children. The release notes and
  the app say so before it.

## Several people on one PC

- Each person has their own versions, launcher state, daemon, runners
  and keeper, and one person's update changes nothing of another's.
- A package upgrade changes the version of those whose own is older,
  each with a trial of their own, and restarts the daemon of each person
  signed in.
- The system part only goes up and serves every version that asks for
  its number or a lower one.

## How it is verified

By the scripts of `packaging/test/update/`, in fresh VMs with a test
account of their own; no person is asked to try it. Each on Ubuntu 24.04
and 26.04, Debian 13, Fedora and Arch. `build.sh` builds six versions of
this tree, signed by a key of the test's, and `run.sh <distro>
<scene>...` runs scenes of them. A stand-in of the engine and one of the
model number what they say, so a line that is lost or said twice is
seen, and no account is used.

- **Two bots across an update.** One writes a long answer from a
  stand-in model that numbers its words, one runs a tool that numbers
  its lines. Both logs are whole and in order after the button, after
  the package manager, and after two updates in a row, with the
  sandboxes' process IDs unchanged.
- **A tool call in hand** at the press is answered once.
- **Not turned on:** with a version downloaded and not pressed, the
  daemon restarted and the person signed in again run what ran before,
  and no data is copied.
- **Falling back:** a version whose window never opens, one whose daemon
  exits, one whose daemon hangs, one whose migration fails, one whose
  daemon is ready and then dies twice, one whose app confirms and then
  dies twice. Each by the button and by the package manager. Both bots
  go on in each, and what was written after the version was ready is
  there.
- **Signed out** of GNOME with the app open, twice, and signed out and
  restarted, twice: the version on trial goes on. Then a good package
  and bad ones in a row: each goes back to the good one.
- **Power cut** after the migration and before the confirmation, once
  and twice, and in the middle of putting the copy back. After one the
  new version starts again, after two the version before, and each opens
  on data it can read.
- **A runner of a newer protocol** under an older daemon finishes its
  task and is replaced.
- **What a bot can reach:** from inside a sandbox, no version, launcher
  state, copy or other generation of `sluice` can be written, read or
  listed, and its own adapter can be read and not written.
- **Nothing left open:** the runner killed, the daemon stopped past the
  lease, the slice stopped, the package removed. No process of a sandbox
  remains.
- **Refusals:** a changed file, a changed manifest, another key, another
  product, another architecture, an older version, an archive with a
  `..`, a link or a file not listed, a cut download, a full disk, a
  `noexec` home, a signature made after its subkey expired. The root
  helper refuses another package's name and a PC whose administrator
  turned updates off.
- **The view:** the text typed and the screen shown are there after the
  press, read through the web view's accessibility tree.
- **A bot in a container** has its files still, and works on, after an
  update from a daemon that kept its tool sockets in the folder that
  systemd removes at each restart.
- **From the release people have,** the published packages of 0.1.4, in
  the order a person meets it: its app says to install the package, the
  version after comes by the button, and two bots go on through both.
- **Back to that release** while the keeper of the version after waits
  for its next app: once the keeper is gone, the app of before answers
  the gateway's questions for a token at the path the keeper had.
- **A secret taken back over a gateway that another app filled:** the
  bot's requests are refused, and a program of its that runs all the
  while trusts the gateway still once the app has put its table.
- **The administrator's password:** a session away from the PC's screen
  is told of the package, and one at the screen is asked once and gets
  the version.
- **Two people** signed in to one PC: a package's update ends no work of
  either.
- **Drags**, which are no update but need the same window: with the
  mouse, lines and words of a page and the pages of the menu go where
  they are let go, one Ctrl+Z takes each back alone, and Escape or the
  outside of the window leaves all as it was. On Arch the same is
  done again on Wayland, on the VM's own screen with a mouse and a
  keyboard of its kernel (uinput): under labwc, which tells a window no
  Escape during a drag, and under cosmic-comp, where the window fills
  the screen and has no outside.

## Open questions

- How a PC registered to a repository gets the new signing key before
  2028-12-13. Its copy is where the person put it (ADR-0376).

## Decisions this rests on

- [ADR-0469](./adr/0469-a-bots-conversation-and-its-commands-are-limited-apart-each-command-in-a-group-of-its-own-that-is-ended-first.md)
  — the limit on what bots use
- [ADR-0471](./adr/0471-a-wrapped-commands-connection-also-says-its-end-and-a-command-whose-wrapper-is-gone-is-ended-whole.md)
  — the end of a command over the runner's socket
- [ADR-0472](./adr/0472-what-keeps-a-workspace-runs-outside-the-conversations-group-and-the-engine-joins-it.md)
  — what keeps a workspace is outside the conversation's group
- [ADR-0395](./adr/0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)
  — the design above
- [ADR-0220](./adr/0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)
  — the host sandbox the runner holds
- [ADR-0322](./adr/0322-release-packages-are-signed-with-the-garam-packages-key-a-release-without-the-secret-ships-nothing-and-key-rotation-issues-a-new-subkey-under-the-same-primary.md)
  — the key the manifest is signed with
- [ADR-0464](./adr/0464-update-signatures-stay-openpgp-by-the-packages-key-until-after-general-availability.md)
  — why the signatures are not TUF's yet
- [ADR-0361](./adr/0361-the-deb-attaches-an-apparmor-profile-to-its-own-copy-of-bubblewrap-so-the-daemons-sandbox-can-make-a-user-namespace-without-changing-any-other-programs-profile.md)
  and
  [ADR-0384](./adr/0384-the-deb-attaches-an-apparmor-profile-to-the-desktop-app-that-allows-user-namespaces-and-confines-nothing-else.md)
  — the profiles whose paths stay
- [ADR-0376](./adr/0376-each-release-tag-publishes-signed-apt-dnf-and-pacman-repositories-under-garam-on-the-release-storage-built-from-what-they-list-and-checked-before-they-are-signed.md)
  — the repositories a package upgrade comes from; its decision 10 is
  replaced in part
