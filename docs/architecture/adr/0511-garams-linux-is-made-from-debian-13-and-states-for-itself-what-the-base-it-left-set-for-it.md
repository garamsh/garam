# ADR 0511: garam's Linux is made from Debian 13, and states for itself what the base it left set for it

> Status: accepted; supersedes decisions 5, 7 and 11 of [ADR-0477](./0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md) and decisions 4 and 6 of [ADR-0493](./0493-the-sources-of-garams-linux-are-published-beside-it-once-by-name-and-version-and-kept-while-a-system-can-be-had.md) in part
> Date: 2027-01-02

## Context

garam's Linux (ADR-0477) is made from Ubuntu 24.04's packages and no system
of it has been released. It is handed to the people who run the app, with
files of garam's added to it. The conditions for distributing such a
modified system are clear with Debian: its trademark policy
(<https://www.debian.org/trademark>) and its notes for distributors
(<https://www.debian.org/CD/vendors/legal>) say what may be said and what
must be provided. Ubuntu's terms are at
<https://canonical.com/legal/intellectual-property-policy>.

Debian 13 (trixie) has a 6.12 kernel. Its `linux-image-cloud-amd64` holds
what the system uses: virtio disks, network, console and vsock,
dm-verity, dm-crypt, squashfs with zstd, overlay, nftables, seccomp,
Landlock, Yama, AppArmor and the ACPI power button. The cloud kernel for
arm64 is built without `KEYBOARD_GPIO`, the driver of the power button an
arm64 machine of Apple's has; the ordinary kernel, `linux-image-arm64`,
has it. The cloud kernels are the smaller ones.

A Mac's machine is given, by garam's holder, a Linux boot loader, virtio
block disks, a virtio console, a virtio entropy device, a virtio network
device, a virtio socket and a virtio memory balloon, and no shared folder.
The holder turns the system off by pressing the machine's power button.
The configuration of `linux-image-6.12.123+deb13-arm64` holds each,
`=y` built in and `=m` a module:

| What the Mac gives or the system needs | Setting |
|---|---|
| the boot loader's kernel and initial RAM disk | `ARM64=y`, `EFI_STUB=y`, `BLK_DEV_INITRD=y`, `DEVTMPFS=y` |
| the virtio bus | `VIRTIO=y`, `VIRTIO_PCI=y`, `PCI_HOST_GENERIC=y` |
| disks | `VIRTIO_BLK=m` |
| the console `hvc0` | `VIRTIO_CONSOLE=y`, `HVC_DRIVER=y` |
| entropy | `HW_RANDOM_VIRTIO=m` |
| network | `VIRTIO_NET=m` |
| socket | `VSOCKETS=m`, `VIRTIO_VSOCKETS=m` |
| memory balloon | `VIRTIO_BALLOON=m` |
| the clock, which `garam-clock` reads | `RTC_DRV_PL031=y` |
| the power button | `GPIO_PL061=y`, `KEYBOARD_GPIO=m`, `INPUT_EVDEV=m` |
| a shared folder, not used | `VIRTIO_FS=y` |

Debian's kernel has no `kernel.apparmor_restrict_unprivileged_userns`,
which is a change of Ubuntu's: any program may make a user namespace.

## Decision

1. **The base is Debian 13, from `main` alone.** Nothing of `contrib`,
   `non-free` or `non-free-firmware` is taken. The kernel of a Mac's system
   is Debian's: the cloud kernel on amd64, and on arm64 the ordinary one,
   for the cloud kernel there does not hear the power button. A Windows
   PC's stays Microsoft's.
2. **A system is pinned to one time of `snapshot.debian.org`,** asked of
   both `archive/debian` and `archive/debian-security`, and to a lock of
   each architecture that names every package with its version and
   SHA-256.
3. **The keys apt trusts while building are files of this repository,**
   Debian's published archive keys held to their fingerprints. The keyring
   of the machine that builds is not used. apt's checking of signatures is
   never turned off. The dated snapshot is what is asked for, so a
   `Release` past its `Valid-Until` is taken, as before.
4. **The wall around what a bot runs is what it was.** A bot's programs are
   started by garam's copy of bubblewrap, inside its seccomp filter and
   Landlock rules, which need no setting of Ubuntu's. The AppArmor profile
   `garam-bwrap` stays: it costs nothing and names that copy.
5. **garam's services that start no sandbox are refused namespaces**
   (`RestrictNamespaces=yes`): the egress gateway, and the bridge on
   macOS. The daemon and its runners may make them. This stands in, for
   those two, for the restriction Debian's kernel does not have.
6. **The settings Ubuntu's packages gave and Debian's do not are the
   system's own,** in a file of `/etc/sysctl.d`: `kernel.kptr_restrict=1`,
   `kernel.yama.ptrace_scope=1`, `vm.mmap_min_addr=65536`, beside Debian's
   `linux-sysctl-defaults`, which protects links, FIFOs and regular files
   and filters source routes.
7. **What makes a disk states what it makes.** `mkfs.ext4` is told to leave
   out `orphan_file` and `metadata_csum_seed`, which Debian turns on and
   the format a disk had does not have. The LUKS2 format is stated as
   before. No value in the README's "What cannot change after a release"
   changes; its ext4 row now says which two features are left out.
8. **The system does not carry Debian's name as its own.** `NAME` and
   `PRETTY_NAME` of `/etc/os-release` say garam's Linux; `ID`,
   `VERSION_ID` and `VERSION_CODENAME` stay Debian's, which tools read.
   `/etc/issue`, `/etc/issue.net` and `/etc/motd` name garam's Linux.
   Where the system is described it is said to be made from Debian, that
   garam is not affiliated with Debian, and that Debian is a registered
   trademark owned by Software in the Public Interest, Inc.
9. **Sources are published as ADR-0493 says,** from the same snapshot,
   which keeps the versions it held, so no second place is asked. They
   stand beside the binaries and are not removed within three years of the
   last publication of a system that holds them.

## Rejected

- **Staying on Ubuntu** and asking for approval, or removing its marks and
  building every package again: a wait on another's answer, or a
  distribution to maintain.
- **The general kernel of Debian on amd64:** larger, with drivers the
  virtual machine never meets.
- **Keeping the cloud kernel on arm64 and having the bridge tell the system
  to turn off:** a word more in the bridge's protocol, and no way to turn
  off a system whose bridge or daemon has ended.
- **Turning unprivileged user namespaces off**
  (`kernel.unprivileged_userns_clone=0`): bubblewrap needs them.
- **An AppArmor profile around the account's whole session** that denies
  user namespaces: the daemon's units run with `NoNewPrivileges`, under
  which a confined program cannot move to the profile that would allow
  them.
- **The keyring of the build machine:** it is whatever that machine's
  release carries.

## Consequences

- A program of the account that is neither the egress gateway nor the
  bridge on macOS and is not in a bot's sandbox, such as the daemon and
  its runners themselves, the session's bus or a shell someone has in the
  system, may make a user namespace, which Ubuntu's kernel refused. Such a
  program is not under a bot's sandbox either way.
- The arm64 system carries the modules of the ordinary kernel, and is
  larger by them.
- The kernel moves from 6.8 to 6.12, and systemd from 255 to 257.
- Debian 13 is supported until 2028-08-09 and, as long term support, until
  2030-06-30; the base is decided again before that.
