# ADR 0477: On macOS and Windows garam's bots work in a Linux of garam's own on the PC, which runs the Linux daemon as it is

> Status: accepted, not built; decisions 5, 6 and 9 superseded in part,
> on macOS, by
> [ADR-0501](./0501-on-macos-garams-programs-run-from-a-verified-read-only-disk-of-their-releases.md);
> the part of decision 5 that has the engines fetched by the daemon as on
> Linux superseded, on macOS, by
> [ADR-0502](./0502-on-macos-the-daemon-fetches-each-engine-from-its-maker-when-the-person-asks-by-a-list-garams-release-carries.md);
> decisions 5 and 9 superseded in part, on Windows, by
> [ADR-0507](./0507-on-windows-garams-programs-run-from-the-releases-verified-image-which-the-app-puts-into-the-distribution.md)
> Date: 2026-12-28

Drafted for #3008. It answers the sandbox on macOS and on Windows that
[ADR-0220](./0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)
left open.

## Context

- **What a bot is held to on Linux:** bubblewrap, Landlock, a network of
  its own with one proxy out, a login folder of its account, and control
  groups for memory and CPU
  ([ADR-0469](./0469-a-bots-conversation-and-its-commands-are-limited-apart-each-command-in-a-group-of-its-own-that-is-ended-first.md),
  [ADR-0471](./0471-a-wrapped-commands-connection-also-says-its-end-and-a-command-whose-wrapper-is-gone-is-ended-whole.md),
  [ADR-0472](./0472-what-keeps-a-workspace-runs-outside-the-conversations-group-and-the-engine-joins-it.md)).
- **The owner's decision (2026-12-28):** the app runs bots on macOS and
  Windows before release, held as strictly as on Linux. What cannot be
  held is said and not lowered.
- **What the code does today.** The app's core builds for both. The
  daemon builds for macOS with its sandbox refusing, and not for
  Windows.
- **A bot is shown no folder of the person's** on Linux.

## What was measured

On 2026-12-28, on GitHub's runners and on one Mac, with Claude Code
2.1.358 (2.1.345 on the Mac). Each attack was made twice: free, where it
had to work, and confined. A cell says so where the free one did not
work, for then the sandbox was not tried.

| What a bot is held to | Seatbelt, macOS 26.7.3 and 27.3.1 on arm64 | AppContainer and Job Object, Windows Server 2025 | garam's sandbox in WSL 2, the same Windows |
|---|---|---|---|
| Files, and configuration run later | held | held | held |
| Keychain or saved credentials | held, closed whole | held; the person's registry is read | held: none is in the Linux |
| Other processes | held, but their numbers are listed | held | held |
| The PC's services, screen, clipboard | held, but a notification was shown on 27.3.1 | held | held: drives, Windows programs, sockets of WSL, screen, D-Bus; vsock not settled |
| The network but the proxy | held; no loopback of its own | held | held |
| An engine login kept in a file, renewed by four at once | held | Claude Code is refused where it asks for its login | held, with a stand-in of the provider |
| Memory and CPU of a bot as a whole | not held: a limit is of one process and not of its children | held | held, by the kernel's control groups |
| Nothing left at the end | what left the session stays | held | held |
| A bot's tools | git stops, where Xcode provides it | git and Git Bash do not start | run |

- **A watcher in the place of a memory limit on macOS** ended a group
  told to keep to 500 MiB at 669 MiB.
- **With the keychain in reach Claude Code moves the login there** and
  deletes the file; with it closed, it keeps to the file.
- **The attacks in WSL 2** were made inside garam's own sandbox, in a
  unit held as a bot's runner is, with the drives and the running of
  Windows programs on, so that nothing but the sandbox held them: a
  drive of the PC, a mount of one, Windows programs by three ways, the
  sockets, the shared folder and the screen of WSL, D-Bus, a server of
  the PC by two addresses, one of the Linux's own, and the internet.
  Made again with garam's settings beside a distribution that has
  Windows programs on, the drives and the Windows programs are closed
  before the sandbox. A server of the PC at a vsock port was reached by
  neither side, so that line is **not settled**.
- **The tests of the host sandbox** (`bot/pkg/hostworkspace`, those of
  the browser and of real engines left out): 246 passed in a virtual
  machine of Ubuntu 24.04 under KVM. In WSL 2 245 passed and 1 failed.
  It is about how a bot's work is told to stop, and not about what a bot
  reaches. It passes there before part 6 is merged.
- **The tests of the logins** passed in WSL 2 with Claude Code 2.1.354
  and a stand-in of its provider, four at once renewing one login among
  them.
- **The daemon in a virtual machine** answered the PC over vsock 1.7 to
  2.4 s after the start, on a GitHub Linux runner. In WSL 2 it answered
  3.1 s after a start from nothing, and a call from Windows took 0.1 s.
  Alone it uses some 270 MiB of the virtual machine. One bot that built
  garam's daemon there took some 0.9 GiB, and two at once 1.6 GiB.
- **A virtual machine of Virtualization.framework on a Mac** (M1, 8 GB,
  macOS 27.3.1) started in 0.18 s, gave an account its namespaces, and
  its kernel held a limit of 100 MiB. The daemon in it, on a Mac, is
  measured next; GitHub's arm64 runners offer no virtualization.
- **A virtual machine whose process was killed** while it counted into a
  file started again with the last number it had told, or a later one,
  in the file. This was QEMU under KVM on a Linux runner. It says
  nothing of a power cut, nor of macOS or WSL 2, for what the process
  had handed over stayed with the runner's own kernel.
- **Not measured:** Windows 11, for the runner was Windows Server 2025;
  a PC whose disk is full; a VPN; a power cut; sleep.
- **The app** built for Windows started there and showed its first
  screen, with the keyring and the daemon said to be missing. `sluice`
  does not build for Windows, and need not: it runs in the Linux.

## Decision

### The place

1. **On macOS and Windows garam has a Linux of its own on the PC, and
   the bots work there.** It runs the Linux daemon, its runners, the
   host sandbox and `sluice` as they are on Linux. On macOS it is a
   virtual machine of Virtualization.framework, on Windows a WSL 2
   distribution of garam's own.
2. **What holds a bot is what holds it on Linux,** by the same code and
   the same tests. The Linux is a second wall and is counted on for
   nothing the first one holds. garam's Linux names the versions of
   Landlock and of the control groups it needs, and where the kernel has
   less, or limits cannot be set, no bot starts: what ADR-0469 decision
   14 lets a Linux PC do without is not done without here.
3. **The app is the same on all three.** The hub, the store and the
   person's secrets stay in the app, on the PC's own system.
4. **The app runs with no Linux beside it.** Everything but the bots'
   work is there, and the screens for bots say what is missing and offer
   to set it up.

### What is in the Linux

5. **It has a system, which garam makes, and what the person's bots
   make, which is their work and their logins:**

   | Part | From | Kept in |
   |---|---|---|
   | the kernel | Ubuntu 24.04's on macOS, Microsoft's on Windows | beside the system |
   | the root file system: systemd, bubblewrap, git, the tools a bot uses | Ubuntu 24.04's packages, for x86-64 and arm64 | the system |
   | the daemon, its adapters, `sluice` | garam's signed release files | the work, a folder for each version (ADR-0395) |
   | the engines and the browser | fetched by the daemon, as on Linux | the work |
   | bots' folders and records | the bots and the person | the work |
   | the engines' logins | the person | the logins |

6. **On macOS the system, the work and the logins are three disks.**
   Nothing in the Linux writes the system: its disk is given read-only.
   At each start the holder checks the kernel, the initial RAM disk and
   the command line against the signed list, from the files it has open,
   and the Linux checks each block of the system as it reads it
   (dm-verity, its root hash in that list). The daemon's files, which
   are on the work's disk, are checked against theirs by the system
   before one of them runs. On Windows all three are in the one disk WSL
   gives a distribution.
7. **The release pipeline builds the system** from Ubuntu's packages at
   a dated snapshot, on GitHub's runners, and a weekly run builds it
   again where a security update changed a package in it. It is signed
   as every release file is, by the packages key over the version's list
   ([ADR-0464](./0464-update-signatures-stay-openpgp-by-the-packages-key-until-after-general-availability.md)),
   by whoever signs a release, within a week of that run, and it goes
   out without a new version of the app. A signature does not say that a
   list is the newest, which ADR-0464 leaves open, so the list has a
   date: a system older than 30 days is said in Settings, and one below
   the oldest that a signed list allows starts no bot.
8. **The app downloads it when bots are set up,** checks it and only
   then unpacks it. The app does not carry it, so that a person with no
   bot on the PC takes none of it. It is 111 MB for x86-64 and 106 MB
   for arm64 (zstd), and on macOS a kernel of 59 MB before it is
   compressed, as the test's build made them; the app's own download
   does not grow.

### Updating it and going back

9. **The daemon follows the app's version** by the way of
   [ADR-0395](./0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md):
   the app hands the signed files in, the new daemon takes the runners
   over, and one that does not answer is undone to the one before.
10. **On macOS a new system replaces the old one whole,** at a time when
    no bot works. The old one is kept until the daemon answered from the
    new one, and is started again where it does not. That is the one way
    back, and to the one before alone. The other two disks are the same
    through both.
11. **On Windows the packages are brought to the new list in place,** by
    root in the distribution, from Ubuntu's signed snapshot of the date
    the list names, since a second disk needs an administrator. Bots are
    ended first. Each package must match the list's SHA-256, not its
    name and version alone. An update that was cut is finished before a
    bot starts. The system there can be changed after it was checked,
    which the macOS one cannot.
12. **Where the daemon does not answer after it, garam makes a new
    distribution beside the old one,** under a name of its own version,
    from the signed root file system. Bots and renewals are ended first.
    Only the folders of the work and the logins are copied, by a program
    of garam's, and are counted and checked. The old one is unregistered
    only after the new daemon has answered and the person's data was
    read from it, and none is made where the PC lacks room for both.
    Once the new one has renewed a login, going back carries the login
    folder back too, and the two never run at once. garam touches no
    distribution that lacks the mark it wrote when it made it.

### What of the PC the Linux has

13. **No folder of the PC in the first version,** which is what a bot
    has on Linux. macOS shares none. On Windows the signed system's
    `wsl.conf`, which root alone writes, turns off the drives, the
    mounts of `fstab`, the running of Windows programs, the PATH, the
    graphics driver and the copy of the PC's `hosts` file. At each
    start, before a bot, garam checks as root the account, that no drive
    is mounted, that Windows programs are off and which kernel runs, and
    starts no bot otherwise. A file reaches a bot as one of its chat or
    its Cowork.
14. **Where a later decision lets a person show a bot a project folder,
    on any system, it is held so here:**
    - One folder is one share: virtiofs on macOS, one mount of that
      folder on Windows. No parent of it, no home and no drive is ever
      given to the Linux.
    - It is bound in the sandbox of the one bot it was chosen for, and
      is read-only unless the person chose writing. Read-only is set by
      the PC's side too where that side can (macOS).
    - A link in it is followed by the Linux and not by the PC, so it
      ends at what the Linux has. Tried on Windows with a symbolic link,
      a junction, `..` and a Windows path: none led out.
    - Configuration that a program would run later is read-only in it,
      as in the bot's own repository (bot ADR 0099 decision 3).
    - A bot's repositories, builds and packages stay on the Linux's own
      disk. The share is slower, does not tell a bot of a change made on
      the PC, and may hold two names that differ in case as one; the bot
      is told so, and garam looks at the folder again before each piece
      of work. On Windows 2000 small files took 5 to 8 s to write in the
      share and 0.1 s beside it.
15. **No screen, clipboard, keychain or saved credential.** The first
    version on macOS and Windows has no bot without isolation
    ([ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)):
    it would have garam's Linux and not the PC, which is not what the
    setting says. No screen there, the one that makes a bot among them,
    shows the choice, and the daemon in garam's Linux refuses it: it
    reads neither the entry of ADR-0451 nor developer mode's file nor
    its flag, and marks every bot as requiring a sandbox.
16. **A bot has Linux tools.** One that needs Xcode, or a Windows
    program, is not served, and the screen that makes a bot says so in
    one line.

### The ways between the PC and the Linux

17. **One bridge carries named sockets and nothing else:** the daemon's
    API, a bot's screen, `sluice`'s control socket and, the other way,
    the app's token broker. It writes the gateway's lists as whole files
    at one fixed folder. It opens no address given to it.
18. **On macOS it is virtio-vsock.** The process that holds the virtual
    machine gives the app Unix sockets in a folder of the person's, mode
    0700, and checks the account of who connects to each. **On Windows
    it is the standard input and output of `wsl.exe` in garam's
    distribution,** started by the app from its full path. No TCP port
    is opened on either.
19. **Every connection of the bridge is begun by the PC.** The PC
    listens at no vsock port; the token broker's calls travel back over
    a connection the PC opened. The Linux side is one unit that takes a
    connection from the PC (CID 2) alone, refuses the local CID and its
    own, and joins only the named sockets.
20. **Who can connect is who can on Linux:** the programs of the
    person's account, and no other account of the PC. The daemon cannot
    tell what is behind the bridge, so whatever passes it is the owner.
    The checks of decisions 18 and 19 are the wall.
21. **A bot's sandbox opens no vsock, by any call of the kernel that
    makes a socket.** This is held where the calls are, by the units of
    the daemon, the runner and `sluice`, and by no setting of the
    kernel, which on Windows the person's other distributions share. A
    test tries each such call inside garam's Linux, in the real runner
    unit, with an engine and the browser at work under the same rule.
22. **A bot goes out by its proxy alone,** in a network of its own, as
    on Linux. The Linux has the PC's network behind an address
    translation, the system's own, or on Windows what the person's
    `.wslconfig` says. No connection comes into the Linux from outside
    it, and the daemon there opens no loopback port for a sign-in: Codex
    shows a code.
23. **While a VPN is up, bots go out by it as far as the PC's routes
    do.** Whether a VPN's block on traffic outside it holds for the
    Linux is measured on both systems before release (part 8). Where it
    does not, or until it is measured, the app says so.
24. **The PC's localhost and the home network are refused.** Three
    programs decide it, each by the addresses of the machine it is on:
    every runner's proxy, the daemon and `sluice`. In garam's Linux
    those are not the PC's. So the holder tells the three the PC's
    addresses, each with its network's prefix, IPv6 and those of virtual
    interfaces among them, and they count as the machine's own.
25. **What the holder told holds for 30 seconds** and is told again
    before that, and at once on a change and on waking. Past that time
    each of the three opens no new connection, and an address that
    became the PC's closes the open ones to it. Until it was told first,
    a bot goes nowhere.
26. **A private address is reached only where the owner confirmed it**
    ([ADR-0449](./0449-a-name-a-bots-secret-or-service-goes-to-is-reached-inside-a-network-only-at-the-addresses-the-owner-confirmed.md),
    [ADR-0454](./0454-the-egress-gateway-is-given-the-addresses-the-owner-confirmed-for-each-name-and-for-the-host-of-a-model-key.md)).
    The passages of
    [ADR-0452](./0452-a-sandboxed-bot-has-logins-of-its-own-and-reaches-a-private-network-by-passages-garam-holds-outside-the-sandbox.md)
    are not served on macOS and Windows until their far end runs on the
    PC and its socket is one the bridge names: a passage is tied to a
    tunnel of the PC, which garam's Linux does not have.

### Starting, ending, sleep

27. **The Linux starts at the first need of a bot,** and at sign-in
    where the owner lets bots go on with the window closed. The app's
    window waits for none of it. On macOS a login item of the app holds
    it, on Windows a process without a window that starts at sign-in,
    since a distribution ends once no program of Windows holds it.
    Neither asks for an administrator.
28. **Closing the window ends nothing. Quitting garam for good ends the
    Linux,** after the bots' runners were told to end and a login's
    renewal under way is done (bot ADR 0109 decision 22).
29. **An end that comes from the system leaves seconds and not that
    time:** the PC shuts down, the person signs out, the Store or an
    update closes the app, `wsl --shutdown`. At its notice no renewal
    begins and the one under way is waited for before anything else is
    ended. An update of the app does not end the holder, or waits until
    no bot works.
30. **Where the holder is killed or the PC loses power** the Linux is
    gone at once, and the next start is one after a power cut on Linux:
    the disk's journal is replayed, the daemon finds what ran, and work
    that was cut is run again or told as cut. On macOS the disks use the
    `full` synchronization mode, the one Virtualization.framework says
    loses nothing at a power cut. What WSL keeps at one is not known and
    is measured in part 8. The state of the memory is never saved and
    restored, since an old login would come back with it.
31. **The PC sleeps as it would without garam.** Bots stand still and go
    on after it. The holder sets the Linux's clock on waking before
    anything is sent, since a login's end and a certificate are read by
    it, and connections the sleep cut are made again as on Linux.

### Memory and disk

32. **The rule is the PC's: all bots have at most half of its memory**
    (ADR-0469 decision 10). The app tells the daemon the PC's memory,
    and the limits inside are computed from that and not from what the
    Linux sees. The holder also tells what is free on the PC, which the
    check of ADR-0469 before a command reads beside the Linux's own. On
    macOS the Linux itself may have that half and 1 GiB more: 5 of 8
    GiB, 9 of 16, 17 of 32. On Windows garam sets no size, and WSL's own
    is half of the PC.
33. **The memory is taken as it is used and goes back.** On macOS the
    holder asks for what is unused by the balloon once no command runs
    and when the system says memory is short, and lets the balloon go
    before a command starts. The balloon is a request that the Linux may
    refuse, so no limit counts on it. On Windows WSL gives memory back
    by itself. garam does not write `.wslconfig`, which is the person's
    and holds for every distribution: where it leaves less than decision
    32, the smaller number counts and Settings says so. The daemon and
    `sluice` use no swap, which WSL keeps in a file of the PC.
34. **A PC of less than 8 GB has the app and no bots,** by the memory
    installed and not by what is left beside the graphics. Whether 8 GB
    is enough is measured on a Mac of 8 GB, with the app open and one
    and then two bots at work: where even one is not usable, the number
    is decided again.
35. **The disk of the work has a largest size,** which the person sees
    and can raise. The holder watches the PC's free room and tells the
    daemon. Below 10 GiB no command starts and the app says so; below 5
    GiB the bots are stopped in order, before a write of the Linux can
    fail. Freed blocks are given back to the PC.

### Logins and secrets

36. **An engine's login is a file in the Linux alone,** in the login
    folder of its account (bot ADR 0109). The person signs in once for
    each account from the app, in their own browser, which shows a code
    to bring back. The login of the person's own Claude Code on the PC
    is neither read nor copied. No program in the Linux can reach the
    PC's keychain or credential store.
37. **garam's own secrets stay with the PC's system:** in the keychain
    on macOS, as items of garam's signed app, and on Windows sealed
    under the person's account by its data protection. They reach
    `sluice` sealed, over the bridge.
38. **On macOS the logins are on a disk of their own, encrypted** in the
    Linux (LUKS2) under a key made on the PC. The key is an item of the
    data protection keychain, which gives it to the app and the holder
    by their signature and to no other program. That disk is left out of
    backups, since a login put back from one is refused by its provider
    and stops every bot of the account; whether macOS's snapshots on the
    same disk leave it out too is looked at in part 7. Where the key is
    lost the person signs in again, and nothing else is lost.
39. **The key is given over the bridge once in a start,** to the initial
    RAM disk, before any account or bot exists. It is on no command
    line, disk, log or environment. After the disk is open the port is
    closed.
40. **The disk of the work is not encrypted by garam and is in the
    person's backups,** as a home on Linux is. A disk that cannot be
    read is never made anew or written: the app says so. What a backup
    does not hold is said in Settings.
41. **This keeps a login from a copied file, a backup and a changed
    system.** It does not keep it from a program of the person's that
    rewrites the disk of the work: that has a bot do what it wants, and
    a bot reads its own login. The same program does so on Linux.
42. **On Windows nothing keeps the person's other programs from it:**
    any of them can enter a WSL distribution of the account, as its root
    and with no password. For reading files that is what holds on Linux
    for `~/.local/state`; for root it is not. Other accounts of the PC
    are kept out by the disk file's own permissions. The disk has no
    encryption of garam's, so where BitLocker is off a login can be read
    from a PC that was taken. The app says this in one line.

### What is supported

43. **macOS 14 or later on Apple silicon.** An Intel Mac is not served:
    Apple's last macOS for one is 26 (Platforms State of the Union, WWDC
    2025), and each would need a system and a check of its own.
44. **Windows 11 on x86-64, with WSL 2.** It is not measured on Windows
    11 yet, and is before it is offered. Windows 10's support ended on
    2025-10-14. Setting up bots turns WSL on by Microsoft's own
    installer, which asks for an administrator once and may need a
    restart. garam says both before it begins, and after the restart
    goes on where it was.
45. **Where WSL 2 cannot run, the app says why in one sentence,** and
    everything but this PC's bots works:

    | Found | The app says |
    |---|---|
    | virtualization is off in the firmware | that it is off, that it is turned on in the PC's firmware settings, and Microsoft's page on it |
    | a policy forbids WSL | that the organization that manages this PC does not allow it, and to ask its administrator |
    | an administrator refused or was not there | that bots were not set up, with the same button again |
    | a WSL too old | that it has to be updated, with a button that has Microsoft's installer do it |
    | anything else | WSL's own message, and the button again |

### Installing, signing and updating the app

46. **macOS: a signed and notarized app in a disk image,** under the
    Developer ID of the Apple account garam has. The membership (99 USD
    a year) is the one the iPhone app needs and covers this; what is new
    is a Developer ID Application certificate, which the Account Holder
    alone makes. The app and the program that holds the virtual machine
    carry `com.apple.security.virtualization`.
47. **Windows: the Microsoft Store first, as an MSIX package.** The
    Store signs it and registration is free, so no one is warned. An
    installer from garam.sh follows once a certificate is bought, and is
    not published unsigned: Windows says "Windows protected your PC" of
    it, and Smart App Control may block it.

    | Way | A year | For whom |
    |---|---|---|
    | Microsoft Store, MSIX | 0 | a person or a company |
    | Azure Artifact Signing, Basic | 119.88 USD (9.99 a month) | an organization in South Korea, not a person there |
    | Certum Standard, in its cloud | from 209 EUR | a person or an organization |
    | SSL.com, with eSigner | 309 USD (129 and 180) | a person or an organization |

    A bought certificate shows the name and does not take the warning
    away at once: it goes as downloads add up. Prices were read on
    2026-12-28 at azure.microsoft.com/pricing/details/artifact-signing,
    shop.certum.eu, ssl.com, developer.apple.com/support/enrollment and
    learn.microsoft.com/windows/apps/package-and-deploy.
48. **Updates.** From the Store, the Store's. On macOS the app takes its
    own as on Linux: the signed list, the check and the person's press
    of ADR-0395, then the whole app is replaced by one that carries the
    same Developer ID team, and the one before is kept until the new
    one's page was shown.

### The order of the work

49. **The app without bots goes first,** in the parts 1 to 3; no part of
    4 to 8 holds it back.

    1. The app on both systems: the PC's own keychain or credential
       store in the place of the Secret Service, one app at a time, the
       language, the screens that say bots are not set up, and a build
       of it: for Windows on every pull request that touches it, for
       macOS after the merge and where the slow checks run before it.
    2. The packages: the macOS app, signed and notarized, and the MSIX.
       What needs an account, a certificate or a payment waits for the
       owner's word.
    3. The macOS app's own updates.
    4. The system for both architectures, built weekly and signed by a
       release, with the daemon for arm64.
    5. The bridge, `sluice`'s keeper beside the daemon, the PC's memory
       and addresses told to the daemon, tried on Linux.
    6. Windows: the distribution, its setup, its holder and its end.
    7. macOS: the virtual machine, its holder, the three disks, the
       balloon, the clock and sleep.
    8. The host sandbox's own tests run inside garam's Linux on both. On
       Windows CI runs them; on macOS a person does, on a Mac, for
       GitHub's arm64 runners start no virtual machine. With them:
       - the attacks are made again in the real runner unit, once with
         Windows programs and drives on, so that the sandbox alone is
         what holds, and once beside another distribution that has them
         on;
       - Windows 11, a VPN's block, a power cut and a full disk.

    Parts 4 to 7 are merged after a security review of each, as this
    record is.

## Lines that are not the same

None of what holds a bot is lower. These differ, and the app says each:

- **A bot has no tool of the PC's own system** (decision 16).
- **Isolation cannot be turned off** (decision 15).
- **On Windows the distributions of WSL share one kernel and one
  network.** The root of one the person has beside garam's can read
  garam's logins.
- **On Windows any program of the person's becomes root in garam's Linux
  with no password** (decision 42). On Linux it needs theirs.
- **On Windows the disk has no encryption of garam's** (decision 42).
- **A VPN's block on traffic outside it may not hold for bots,** until
  it is measured (decision 23).
- **A private network by a passage is not served** (decision 26).

## Hard to change after release

Each is filled in here before the part that first writes it is merged.

| What | The rule | Before part |
|---|---|---|
| the distribution's name | garam's, with the system's version; a development build has another, so neither touches the other's | 6 |
| the mark garam writes in it | a file of root's that names garam, the build and an identity of this PC's setup | 6 |
| where its disk file is | outside the package's own folder, which Windows empties when the app is removed; removing the app says what stays | 6 |
| the accounts' numbers | the daemon's account and the bots' have fixed uid and gid, for the macOS system is replaced under data that names them | 4 |
| where the work and the logins are mounted | one path each, the same on both systems | 4 |
| the file system and LUKS | ext4; LUKS2 with one key slot of garam's | 7 |
| the form of the data | a version number in each disk, read before anything is written; a newer one than the daemon knows is not opened | 4 |
| the vsock ports | one for the bridge and one for the key, fixed | 5 |
| the bridge | says its version first, and each side refuses one it does not know | 5 |

## Rejected

- **Seatbelt for macOS** (bot ADR 0099 decision 2). It holds files, the
  keychain, the services of the PC and the way out, and lets Claude Code
  renew a login kept in a file. It does not hold memory and CPU for a
  bot as a whole, gives no loopback of its own and does not end what
  left the session, as measured above. It would also be a second sandbox
  to keep as strict as the first, on a tool whose own manual page (macOS
  26) calls it deprecated. It comes back if bots need Xcode, as a choice
  with these lines named.
- **AppContainer and a Job Object for Windows.** They held every attack
  tried but reading the person's own registry, and memory, CPU and the
  end of a bot better than macOS does. A bot cannot work in them: `NUL`,
  which git opens, and the named objects Git Bash makes are refused to
  such a process, and Claude Code answers "Access is denied" where it is
  asked for its login.
- **Opening the keychain to a bot.** One keychain file can be shown
  alone, but not one item of it, and Claude Code moves a login from the
  file to the keychain wherever it reaches one.
- **The person's own WSL distribution or Docker.** Their settings, root
  and files are in it.
- **Drives shared with the Linux.** Each would be a folder of the
  person's that a bot's kernel reads.
- **A virtual machine for each bot,** 1 GiB and a boot for each, for a
  wall that Linux PCs do not have either (#3007).

## Consequences

- One daemon, one sandbox and one set of tests serve three systems. What
  is new is the holder, the bridge and the root file system.
- garam ships a Linux and answers for its updates.
- Setting up bots downloads the Linux and an engine, some 300 MB, and
  takes some GB of disk.
- A PC of 8 GB runs few bots at once: its Linux has 5 GiB on macOS and 4
  on Windows, of which bots have at most 4.
- garam answers for the security updates of a kernel on macOS and of a
  system on both, so the weekly build has to be signed in time.
- An owner whose company forbids WSL has the app without bots.
- bot ADR 0099's macOS part (decisions 2 and 8) is replaced.

## Signs the decision was wrong

- People turn bots off for the memory or the disk they take.
- Bots are asked for work that needs the PC's own tools more often than
  work Linux serves.
- WSL is missing or forbidden on many of the PCs garam is installed on.
- An update of macOS or WSL stops garam's Linux from starting.
- The bridge grows calls that the daemon's API on Linux does not have.

## Errata

- 2026-12-28 — §Hard to change after release says that each row is filled
  in before its part is merged, and a merged body is frozen, so the rows
  of part 5 are filled in here.
  - The bridge listens at the vsock port 477 and the key is told at 478.
    Both are below 1024, where a program needs a capability to listen, so
    none of an account's own answers the PC in the place of either. The
    service manager holds the bridge's socket and hands it to the bridge,
    which takes one at no other port.
  - The bridge's version is 1 and stays: what the bridge learns to do
    later has a name of its own, and a side refuses a name that it does
    not know.
  - No way of making garam's Linux anew goes over the bridge, since a
    side of another version is not joined.
- 2026-12-28 — The same sentence, for the rows of part 4, filled in here.
  - The daemon and every bot run as one account, `garam`, uid 1000 and
    gid 1000. No other account of the system has a uid from 1000 up.
  - The work is mounted at `/home/garam` and the logins at
    `/home/garam/.local/state/garam-bot/logins`, on both systems.
  - The form of each is 1, written in `.garam-data` at its root. A greater
    number is not opened and nothing is written.
  - On macOS the holder names the two disks by their virtio identifiers,
    `garam-work` and `garam-logins`. The PC cannot make ext4, so the system
    makes it. The holder hands a new disk over blank but for its last block
    of 4096 bytes, which says `garam-data: making`. The system makes a file
    system only on a disk that says so, and leaves any other as it is,
    however empty it looks.
- 2027-01-01 — Decision 46 says that the app and the program that holds
  the virtual machine carry `com.apple.security.virtualization`. Only
  that program carries it: the app holds no virtual machine.
- 2027-01-01 — The table of §Hard to change after release has no row for
  the names by which the app and the program that holds garam's Linux on
  macOS find what an earlier release left. They cannot change once
  released, and are filled in here.
  - The program's bundle identifier, which is also the login item, is
    `sh.garam.desktop.linux`. The app starts it with `--by-app`; one
    started without it is a start at sign-in.
  - The key of the logins is the keychain item of service
    `sh.garam.desktop.linux` and account `logins`, in the access group
    whose name ends in `.sh.garam.desktop.logins`.
  - `logins.img.fingerprint` holds the form's version, `1`, on its first
    line and on its second the SHA-256, in hexadecimal, of
    `garam-logins key`, a newline and the key.
  - A disk of the logins put aside is `logins-<time>.img`, the time in
    UTC as `20060102T150405.000`.
  - Beside the disks, `holder.why` holds why the program last ended,
    `login.off` says that the person turned the start at sign-in off, and
    `removing` that a removal of all of it has not ended.
  - `holder.lock` in the bridge's folder holds the process number of the
    program that holds the Linux, and nothing once it ended.
- 2027-01-02 — §Hard to change after release says that each row is filled
  in before its part is merged, and a merged body is frozen, so the first
  three rows, which are of part 6, are filled in here.
  - The distribution's name is `garam-linux-<snapshot>`, where
    `<snapshot>` is the date of the system it was made from, as the
    signed list writes it. A development build's is
    `garam-linux-dev-<snapshot>`.
  - The mark is `/etc/garam/mark.json`, root's, mode 0644:
    `{"product":"garam-linux","form":1,"build":…,"setup":…}`, where
    `build` is `release` or `development` and `setup` is 32 hexadecimal
    digits drawn once for the PC's setup and kept in the file `setup`
    beside the disks. It goes into the distribution as the first files of
    what WSL imports, so that none of garam's is ever without it. A build
    touches a distribution only where all four members are its own.
  - The disk file of each distribution is in a folder of its own,
    `<name>-<digits>`, under `%USERPROFILE%\.garam\linux`. Only the
    person's account, the system and the administrators have access to
    that folder and what is in it.
- 2027-01-02 — The row of the mark, as filled in above, does not say how
  an import that was cut is told from a whole one: a cut at the end of
  one file of the tar reads as its end. The last file of an import is
  `/etc/garam/whole`, root's, mode 0644, holding `whole`.
- 2027-01-02 — The table of §Hard to change after release has no row for
  the name by which an app has the holder of a Windows PC end, which an
  app of a later release says to a holder that an earlier one started.
  It is the event `Global\garam-linux-holder-end-<name>`, `<name>` being
  32 hexadecimal digits that each holder draws and writes, before it
  takes `holder.lock`, to the file `end-<pid>` of the bridge's folder,
  `<pid>` being its process number. The event's access is the account's
  and the system's alone.
