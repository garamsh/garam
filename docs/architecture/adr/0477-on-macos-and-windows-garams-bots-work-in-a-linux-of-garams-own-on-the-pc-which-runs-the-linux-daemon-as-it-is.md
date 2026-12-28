# ADR 0477: On macOS and Windows garam's bots work in a Linux of garam's own on the PC, which runs the Linux daemon as it is

> Status: accepted, not built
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
had to work, and confined.

| What a bot is held to | Seatbelt, macOS 26.7.3 and 27.3.1 on arm64 | AppContainer and Job Object, Windows Server 2025 | garam's sandbox in WSL 2, the same Windows |
|---|---|---|---|
| Files, and configuration run later | held | held | held |
| Keychain or saved credentials | held, closed whole | held; the person's registry is read | held: none is in the Linux |
| Other processes | held, but their numbers are listed | held | held |
| The PC's services, screen, clipboard | held, but a notification was shown on 27.3.1 | held | held: no drive, Windows program, socket of WSL, screen or D-Bus |
| The network but the proxy | held; no loopback of its own | held | held |
| An engine login kept in a file, renewed by four at once | held | Claude Code is refused where it asks for its login | the Linux way (bot ADR 0109) |
| Memory and CPU of a bot as a whole | not held: a limit is of one process and not of its children | held | held, by the kernel's control groups |
| Nothing left at the end | what left the session stays | held | held |
| A bot's tools | git stops, where Xcode provides it | git and Git Bash do not start | run |

- **A watcher in the place of a memory limit on macOS** ended a group
  told to keep to 500 MiB at 669 MiB.
- **With the keychain in reach Claude Code moves the login there** and
  deletes the file; with it closed, it keeps to the file.
- **The tests of the host sandbox** (`bot/pkg/hostworkspace`, those of
  the browser and of real engines left out) passed whole, 246 of them,
  in a virtual machine of Ubuntu 24.04 under KVM. In WSL 2 244 passed
  and 2 failed. Neither of the two is about what a bot reaches: one
  signals a shell that may not have set its trap yet, the other compares
  a shell's output that holds one line more. They are looked at with
  part 8.
- **The daemon in a virtual machine** answered the PC over vsock 1.7 to
  2.4 s after the start, on a GitHub Linux runner. In WSL 2 it answered
  3.1 s after a start from nothing, and a call from Windows took 0.1 s.
  Alone it uses some 270 MiB of the virtual machine.
- **A virtual machine of Virtualization.framework on a Mac** (M1, 8 GB,
  macOS 27.3.1) started in 0.18 s, gave an account its namespaces, and
  its kernel held a limit of 100 MiB. The daemon in it, on a Mac, is
  measured next; GitHub's arm64 runners offer no virtualization.
- **Killed while it counted into a file,** the virtual machine started
  again with the last number it had told, or a later one, in the file.
- **The app** built for Windows started there and showed its first
  screen, with the keyring and the daemon said to be missing. `sluice`
  does not build for Windows, and need not: it runs in the Linux.

## Decision

### The place

1. **On macOS and Windows garam has a Linux of its own on the PC, and
   the bots work there.** It runs the Linux daemon, its runners, the
   host sandbox and `sluice` unchanged. On macOS it is a virtual machine
   of Virtualization.framework, on Windows a WSL 2 distribution of
   garam's own, named `garam`.
2. **What holds a bot is what holds it on Linux,** by the same code and
   the same tests. The Linux is a second wall and is counted on for
   nothing the first one holds.
3. **The app is the same on all three.** The hub, the store and the
   person's secrets stay in the app, on the PC's own system.
4. **The app runs with no Linux beside it.** Everything but the bots'
   work is there, and the screens for bots say what is missing and offer
   to set it up.

### What is in the Linux

5. **It has a system, which garam makes, and data, which the person's
   bots make:**

   | Part | From | Kept in |
   |---|---|---|
   | the kernel | Ubuntu 24.04's on macOS, Microsoft's on Windows | beside the system |
   | the root file system: systemd, bubblewrap, git, the tools a bot uses | Ubuntu 24.04's packages, for x86-64 and arm64 | the system |
   | the daemon, its adapters, `sluice` | garam's signed release files | the data, a folder for each version (ADR-0395) |
   | the engines and the browser | fetched by the daemon, as on Linux | the data |
   | bots' folders, records and logins | the bots and the person | the data |

6. **On macOS the system and the data are two disks,** and nothing in
   the Linux writes the system: its disk is given read-only, and its
   kernel is started from a file of the PC. On Windows both are in the
   one disk WSL gives a distribution.
7. **The release pipeline builds the system** from Ubuntu's packages at
   a dated snapshot, on GitHub's runners, and a weekly run builds it
   again where a security update changed a package in it. It is signed
   as every release file is, by the packages key over the version's list
   ([ADR-0464](./0464-update-signatures-stay-openpgp-by-the-packages-key-until-after-general-availability.md)).
8. **The app downloads it when bots are set up,** checks it and only
   then unpacks it. The app does not carry it, so that a person with no
   bot on the PC takes none of it. It is 111 MB for x86-64 and 106 MB
   for arm64 (zstd), and on macOS a kernel of 59 MB before it is
   compressed, as the test's build made them; the app's own download does not grow.

### Updating it and going back

9. **The daemon follows the app's version** by the way of
   [ADR-0395](./0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md):
   the app hands the signed files in, the new daemon takes the runners
   over, and one that does not answer is undone to the one before.
10. **On macOS a new system replaces the old one whole,** at a time when
    no bot works. The old one is kept until the daemon answered from the
    new one, and is started again where it does not. The data disk is
    the same through both.
11. **On Windows the packages are brought to the new list in place,** by
    root in the distribution, from Ubuntu's signed snapshot of the date
    the list names, since a second disk needs an administrator. Where
    the daemon does not answer after it, garam makes the distribution
    again from the signed root file system and moves the data over by
    WSL's own export.

### What of the PC the Linux has

12. **No folder of the PC in the first version,** which is what a bot
    has on Linux. macOS shares none. The Windows distribution turns off
    the drives, the running of Windows programs, the PATH and the
    graphics driver in its `wsl.conf`, which root alone writes. A file
    reaches a bot as one of its chat or its Cowork.
13. **Where a later decision lets a person show a bot a project folder,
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
      of work. On Windows 2000 small files took 7.2 to 7.9 s to write in
      the share and 0.1 s beside it.
14. **No screen, clipboard, keychain or saved credential.** Isolation
    cannot be turned off on macOS and Windows in the first version
    ([ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)):
    such a bot would have garam's Linux and not the PC, which is not
    what the setting says. The setting is not drawn there.
15. **A bot has Linux tools.** One that needs Xcode, or a Windows
    program, is not served, and the screen that makes a bot says so.

### The ways between the PC and the Linux

16. **One bridge carries named sockets and nothing else:** the daemon's
    API, a bot's screen, `sluice`'s control socket and, the other way,
    the app's token broker. It writes the gateway's lists as whole files
    at one fixed folder. It opens no address given to it.
17. **On macOS it is virtio-vsock.** The process that holds the virtual
    machine gives the app Unix sockets in a folder of the person's, mode
    0700, and the Linux side takes connections of the PC alone. **On
    Windows it is the standard input and output of `wsl.exe -d garam`,**
    started by the app. No TCP port is opened on either.
18. **Who can connect is who can on Linux:** the programs of the
    person's account, and no other account of the PC. The daemon admits
    the bridge by its account.
19. **A bot's sandbox opens no vsock.** The runner's unit refuses the
    address family already; a test holds that inside garam's Linux.
20. **A bot goes out by its proxy alone,** in a network of its own, as
    on Linux. The Linux has the PC's network behind an address
    translation, the system's own on both, so that a VPN of the PC holds
    for bots too.
21. **The PC's localhost and the home network are refused** by the
    proxy, which connects to public addresses alone and to a private one
    only by a passage the person made
    ([ADR-0452](./0452-a-sandboxed-bot-has-logins-of-its-own-and-reaches-a-private-network-by-passages-garam-holds-outside-the-sandbox.md)).
    What is new is that the PC's own addresses are not the Linux's: the
    app tells the daemon them at each start and change of the network,
    and the proxy counts them as the host's own. Until it was told, a
    bot goes nowhere.

### Starting, ending, sleep

22. **The Linux starts at the first need of a bot,** and at sign-in
    where the owner lets bots go on with the window closed. The app's
    window waits for none of it. On macOS a login item of the app holds
    it, on Windows a process without a window that starts at sign-in,
    since a distribution ends once no program of Windows holds it.
    Neither asks for an administrator.
23. **Closing the window ends nothing. Quitting garam for good ends the
    Linux,** after the bots' runners were told to end and a login's
    renewal under way is done (bot ADR 0109 decision 22).
24. **Where the holder is killed or the PC loses power** the Linux is
    gone at once, and the next start is one after a power cut on Linux:
    the disk's journal is replayed, the daemon finds what ran, and work
    that was cut is run again or told as cut. Writes a program asked to
    have on disk are on the PC's disk before it is answered.
25. **The PC sleeps as it would without garam.** Bots stand still and go
    on after it. The holder sets the Linux's clock on waking before
    anything is sent, since a login's end and a certificate are read by
    it, and connections the sleep cut are made again as on Linux.

### Memory

26. **The rule is the PC's: all bots have at most half of its memory**
    (ADR-0469 decision 10). The app tells the daemon the PC's memory,
    and the limits inside are computed from that and not from what the
    Linux sees. The Linux itself may have that half and 1 GiB more: 5 of
    8 GiB, 9 of 16, 17 of 32. The virtual machine cannot be given more,
    so the half is held by it as well.
27. **The memory is taken as it is used and goes back.** On macOS the
    holder asks for what is unused by the balloon once no command runs
    and when the system says memory is short. On Windows WSL gives it
    back by itself. garam does not write `.wslconfig`, which is the
    person's and holds for every distribution: where it leaves less than
    decision 26, the smaller number counts and Settings says so.
28. **A PC of less than 8 GiB is offered no bots.**

### Logins and secrets

29. **An engine's login is a file in the Linux alone,** in the login
    folder of its account (bot ADR 0109). The person signs in once for
    each account from the app, in their own browser, and by a code where
    the browser cannot come back. The login of the person's own Claude
    Code on the PC is neither read nor copied. No program in the Linux
    can reach the PC's keychain or credential store.
30. **garam's own secrets stay in the PC's keychain or credential
    store,** and reach `sluice` sealed, over the bridge.
31. **On macOS the data disk is encrypted** in the Linux (LUKS), under a
    key made on the PC and kept in the keychain as an item of garam's
    signed app alone. Another program that copies the disk's file, or a
    backup of it, has no login, and one that asks for the key is stopped
    by the keychain's question. The file is left out of Time Machine as
    well, since a login put back from a backup is refused by its
    provider and stops every bot of the account.
32. **On Windows nothing keeps the person's other programs from it:**
    any of them can enter a WSL distribution of the account. That is
    what holds on Linux for `~/.local/state`; other accounts of the PC
    are kept out by the disk file's own permissions.

### What is supported

33. **macOS 14 or later on Apple silicon.** An Intel Mac is not served:
    Apple's last macOS for one is 26 (Platforms State of the Union, WWDC
    2025), and each would need a system and a check of its own.
34. **Windows 11 on x86-64, with WSL 2.** Windows 10's support ended on
    2025-10-14. Setting up bots turns WSL on by Microsoft's own
    installer, which asks for an administrator once and may need a
    restart; garam says so first and goes on by itself after it.
35. **Where WSL 2 cannot run, the app says which of these it is,** and
    everything but this PC's bots works, the owner's bots on another PC
    among it:

    | Found | The app says |
    |---|---|
    | virtualization is off in the firmware | that it is off, that it is turned on in the PC's firmware settings, and Microsoft's page on it |
    | a policy forbids WSL | that the organization that manages this PC does not allow it, and to ask its administrator |
    | an administrator refused or was not there | that bots were not set up, with the same button again |
    | a WSL too old | that it has to be updated, with a button that has Microsoft's installer do it |
    | anything else | WSL's own message, and the button again |

### Installing, signing and updating the app

36. **macOS: a signed and notarized app in a disk image,** under the
    Developer ID of the Apple account garam has. The membership (99 USD
    a year) is the one the iPhone app needs and covers this; what is new
    is a Developer ID Application certificate, which the Account Holder
    alone makes. The app and the program that holds the virtual machine
    carry `com.apple.security.virtualization`.
37. **Windows: the Microsoft Store first, as an MSIX package.** The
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
38. **Updates.** From the Store, the Store's. On macOS the app takes its
    own as on Linux: the signed list, the check and the person's press
    of ADR-0395, then the whole app is replaced by one that carries the
    same Developer ID team, and the one before is kept until the new
    one's page was shown.

### The order of the work

39. **The app without bots goes first,** in the parts 1 to 3; no part of
    4 to 8 holds it back.

    1. The app on both systems: the PC's own keychain or credential
       store in the place of the Secret Service, one app at a time, the
       language, the screens that say bots are not set up, and a build
       of it for both on every pull request that touches it.
    2. The packages: the macOS app, signed and notarized, and the MSIX.
    3. The macOS app's own updates.
    4. The system for both architectures, built weekly and signed by a
       release, with the daemon for arm64.
    5. The bridge, `sluice`'s keeper beside the daemon, the PC's memory
       and addresses told to the daemon, tried on Linux.
    6. Windows: the distribution, its setup, its holder and its end.
    7. macOS: the virtual machine, its holder, the encrypted data disk,
       the balloon, the clock and sleep.
    8. The host sandbox's own tests run inside garam's Linux on both. On
       Windows CI runs them; on macOS a person does, on a Mac, for
       GitHub's arm64 runners start no virtual machine.

    Parts 4 to 7 are merged after a security review of each, as this
    record is.

## Lines that are not the same

None of what holds a bot is lower. These differ, and the app says the
first two:

- **A bot has no tool of the PC's own system** (decision 15).
- **Isolation cannot be turned off** (decision 14).
- **On Windows the distributions of WSL share one kernel and one
  network.** One the person has beside garam's, with root in it, is
  trusted as a program of the person's with root is on Linux.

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
- A PC of 8 GB runs few bots at once: its Linux has 5 GiB, of which bots
  have 4.
- An owner whose company forbids WSL has the app without bots.
- bot ADR 0099's macOS part (decisions 2 and 8) is replaced.

## Signs the decision was wrong

- People turn bots off for the memory or the disk they take.
- Bots are asked for work that needs the PC's own tools more often than
  work Linux serves.
- WSL is missing or forbidden on many of the PCs garam is installed on.
- An update of macOS or WSL stops garam's Linux from starting.
- The bridge grows calls that the daemon's API on Linux does not have.
