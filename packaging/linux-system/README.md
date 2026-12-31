# garam's Linux

The Linux garam's bots work in on macOS and Windows
([ADR-0477](../../docs/architecture/adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)).
On a Linux PC there is none: the bots run on the PC itself.

`build.sh` makes it from Ubuntu 24.04's packages at the snapshot `snapshot`
names, for the architecture it runs on. `packages` says what is asked for, and
`lock-amd64` and `lock-arm64` every package that comes of it, by name, version
and SHA-256. A build whose packages are not those fails and leaves what it got
in `<out>/lock`: moving the snapshot or the packages is a change of the two
lock files with it. The same inputs make the same files, which `make
reproducible` checks.

```sh
make build          # on Ubuntu, with mmdebstrap, squashfs-tools, cryptsetup-bin, cpio and zstd
make reproducible   # a second build, compared with the first
make test           # boots the x86-64 system on KVM
```

## What is made

| File | What it is |
| --- | --- |
| `macos/system.img` | the system, a read-only squashfs with its dm-verity hashes after it |
| `macos/vmlinuz` | the kernel, not compressed |
| `macos/initrd.img` | opens the system through dm-verity, and turns the machine off where it cannot |
| `macos/cmdline` | the kernel's command line, with the root hash and where the hashes begin |
| `windows/system.tar.zst` | the file system WSL imports, once unpacked from zstd |

The system holds Ubuntu's packages, the units of
[`bot/packaging`](../../bot/packaging) as they are, and what they are told
beside them in drop-ins. It holds none of garam's programs: the daemon, its
adapters and the bridge are release files, which go on the disk of the work (ADR-0477
decision 5).

On macOS names are asked of the network's own name servers, again after one
second and five times in all (`garam-resolv.service`), and not through
systemd-resolved, which asks a lost question again only after the daemon has
given up. resolved stays to learn the servers. WSL has a way of its own.

On macOS the system's clock is kept at the machine's real-time clock, which is the PC's
(`garam-clock.service`). It stands still while the PC sleeps, and until it is set the bridge takes no
address of the PC's, so no bot reaches anything. The holder of a WSL distribution sets it there.

## What cannot change after a release

A system that replaces another meets the work and the logins the other left
(ADR-0477 decision 10), so these stay:

| What | Value |
| --- | --- |
| The account the daemon and every bot run as | `garam`, uid 1000, gid 1000; no other account has a uid from 1000 up |
| The work | `/home/garam` |
| The logins | `/home/garam/.local/state/garam-bot/logins` |
| The form of the work and of the logins | `1`, in `.garam-data` at the root of each; a greater number is not opened and nothing is written |
| File system of each on macOS | ext4, labelled as its disk is named |
| The disks on macOS, by their virtio identifier | `garam-work`, `garam-logins`; the system is the first disk, `/dev/vda` |
| A disk handed over blank | is given its file system by the system, as the PC cannot make ext4 |
| What the PC tells | `/run/garam-pc/pc-addresses` and `/run/garam-pc/pc-memory` |
| The bridge on macOS | virtio-vsock port 477, held by the system manager ([ADR-0477](../../docs/architecture/adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)) |

## Testing

`test/` boots the macOS system in QEMU with the signed command line, and lays
the daemon and the host sandbox's tests of the commit over it from a disk of
the test's own. The daemon must answer, the tests pass, and a system with
another root hash or one changed byte must not start. A work disk that is
newer, does not say its form, names it or the logins by a link or cannot be
read is left as it was, and so is a system short of a disk. The Windows system is
built and compared, and no test here imports it.
