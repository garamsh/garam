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
| The last MiB of a disk on macOS | is never part of its file system, so that only the system writes it: its last 4096 bytes say `garam-data: making` while the file system is made. A disk that says so never held data and is made again |
| What the PC tells | `/run/garam-pc/pc-addresses` and `/run/garam-pc/pc-memory` |
| The bridge on macOS | virtio-vsock port 477, held by the system manager ([ADR-0477](../../docs/architecture/adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)) |

## The signed list

`list.json` says which system a PC is to have. It is one file, `{"signed": <base64>, "signature":
<armored>}`: the list's bytes and the packages key's detached signature over them (ADR-0464,
[ADR-0487](../../docs/architecture/adr/0487-the-signed-list-of-garams-linux-is-one-file-replaced-in-place-numbered-and-expiring-with-its-files-licences-and-sources-at-paths-of-its-own.md)).
It stands at `garam/linux-system/` on the release storage and is replaced in place; the files stand below
`garam/linux-system/<snapshot>-<release>/` and are never overwritten.

| Member of the signed list | What it says |
|---|---|
| `form` | 1, the form of this list |
| `number` | the time of signing in seconds since 1970; a list is taken only where its number is not below the highest taken |
| `made`, `expires` | that time as a date, and 45 days after it; no system is taken from an expired list |
| `snapshot` | the date of Ubuntu's snapshot the system is of; Settings says a system older than 30 days |
| `oldest` | the date of the oldest system a PC may still start; one of an earlier date starts no bot |
| `release` | the release whose units the system holds |
| `architectures` | for `amd64` and `arm64`, each file with its path, size and SHA-256, and each package by name, version and SHA-256 |

Among the files of each architecture are `source/licenses.tar.zst`, the copyright files of the packages,
and `source/sources`, each package with its source's name and version and the snapshot to get it from.

`oldest` is written in the file of that name here, and a change raises it where an older system is not to
run. A list is published only where its `number` is above the published one's, and its `snapshot` and its
`oldest` are not before.

The weekly run of the `linux-system` workflow builds the newest release's system from the day's snapshot
and says in its summary where a package differs from the published list's, or that list expires within
two weeks. It signs and publishes nothing. Whoever signs a release then runs, within a week:

```sh
gh workflow run linux-system.yml --ref v<release> -f publish_snapshot=<snapshot>
```

The same command publishes the first list of a release. The signing key is `PACKAGES_SIGNING_KEY` of the
`releases` environment, which only `v*` tags may use.

## Testing

`test/` boots the macOS system in QEMU with the signed command line, and lays
the daemon and the host sandbox's tests of the commit over it from a disk of
the test's own. The daemon must answer, the tests pass, and a system with
another root hash or one changed byte must not start. A work disk that is
newer, does not say its form, names it or the logins by a link or cannot be
read is left as it was, and so is a system short of a disk. A disk whose making
was cut off is made again. The Windows system is built and compared, and no test
here imports it.
