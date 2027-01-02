# garam's Linux

The Linux garam's bots work in on macOS and Windows
([ADR-0477](../../docs/architecture/adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)).
On a Linux PC there is none: the bots run on the PC itself.

`build.sh` makes it from Debian 13's `main` at the time of
[snapshot.debian.org](https://snapshot.debian.org/) that `snapshot` names, for
the architecture it runs on
([ADR-0511](../../docs/architecture/adr/0511-garams-linux-is-made-from-debian-13-and-states-for-itself-what-the-base-it-left-set-for-it.md)).
apt trusts Debian's published keys of `keys/` alone, which `keys.sh` holds to
their fingerprints. `packages` says what is asked for, and
`lock-amd64` and `lock-arm64` every package that comes of it, by name, version
and SHA-256. A build whose packages are not those fails and leaves what it got
in `<out>/lock`: moving the snapshot or the packages is a change of the two
lock files with it. The same inputs make the same files, which `make
reproducible` checks.

```sh
make build          # on Ubuntu, with mmdebstrap, squashfs-tools, cryptsetup-bin, cpio, gpg, xz and zstd
make reproducible   # a second build, compared with the first
make programs       # the image of garam's programs of this commit, which the boot tests run
make test           # boots the x86-64 system on KVM
make test-engines   # holds the system to what the fetched engines need; needs Go, and fetches every engine
make test-boot      # starts the system once without KVM, by emulating its processor
```

## What is made

| File | What it is |
| --- | --- |
| `macos/system.img` | the system, a read-only squashfs with its dm-verity hashes after it |
| `macos/vmlinuz` | the kernel, not compressed |
| `macos/initrd.img` | opens the system and garam's programs through dm-verity and the disk of the logins with the PC's key, and turns the machine off where it cannot |
| `macos/cmdline` | the kernel's command line, with the root hash and where the hashes begin |
| `windows/system.tar.zst` | the file system WSL imports, once unpacked from zstd |

The system holds Debian's packages, the units of
[`bot/packaging`](../../bot/packaging) as they are, and what they are told
beside them in drop-ins. It holds none of garam's programs: on macOS the daemon,
its adapters, `sluice` and the bridge are in an image of their release, below,
which both systems mount at `/usr/lib/garam/programs` and run from by the same
units. Its kernel on macOS is Debian's `linux-image-cloud-amd64` and, on arm64,
`linux-image-arm64`: the cloud kernel there does not hear the power button.

garam's Linux is made from Debian 13, with files of garam's added. garam is not
affiliated with Debian. Debian is a registered trademark owned by Software in the
Public Interest, Inc. Debian's terms for its marks are at
<https://www.debian.org/trademark>.

## garam's programs

A Windows PC takes the same image made for x86-64,
`garam-<version>-linux-amd64-programs.img`, listed in
`linux-programs-amd64.json`
([ADR-0507](../../docs/architecture/adr/0507-on-windows-garams-programs-run-from-the-releases-verified-image-which-the-app-puts-into-the-distribution.md)).
It is compressed with gzip, not zstd, which WSL's kernel does not read from a
squashfs. The release builds and checks it and does not publish it. What follows
is a Mac's.

`programs.sh` makes the image a release of the app runs in its Linux on macOS
([ADR-0501](../../docs/architecture/adr/0501-on-macos-garams-programs-run-from-a-verified-read-only-disk-of-their-releases.md)):
a squashfs of the programs with its dm-verity hashes after it,
`garam-<version>-linux-arm64-programs.img`, and `linux-programs.json`, which the
release signs with the packages key:

| Member | What it says |
|---|---|
| `product` | `garam-linux-programs` |
| `version`, `architecture` | the release of the app, and `arm64` |
| `image` | the file's name, size and SHA-256 |
| `rootHash`, `hashOffset` | the root of its dm-verity hashes, and where they begin in the file |

Both stand beside the release's other files, at `garam/<version>/`. The holder
attaches the image read-only, as the virtio disk `garam-programs`, and adds
`garam.programs=<rootHash> garam.programsoffset=<hashOffset>` to the signed
command line. The initial RAM disk opens it by that hash alone and mounts it at
`/usr/lib/garam/programs` without setuid files and devices; without the words or
the disk, or where the hash does not match, the machine turns off. The app holds
the list and the image with `lib/versions`, which `linux-programs-check` runs for
the release and for the boot tests.

The app brings the image in the set-up that brings the system, into
`programs/<version>/` beside the disks. The holder reads it whole against its
list at each start. It starts the image of its own release, and the one whose
daemon answered last while that one is not there or does not start, and no other
older one. A release's holder that finds neither starts no Linux.

On macOS the account's manager runs `sluice` from that image
(`garam-egress.service`), with the arguments and the settings of the unit a
Linux PC runs it in (`garam-egress@.service`) and the PC's addresses, and starts
it again however it ends, with an empty table. Once no app was connected to it
for two minutes, the bridge has it start again, so that what the app gave does
not stay without the app (ADR-0444). Its folder is `/run/garam-egress`: the
daemon is told it, and the bridge carries the control socket, the token broker
and the lists of it. The daemon shows no bot that folder, by a socket folder or
a read-only path. Once the app gave a bot's list of served destinations, those
are not reached while `sluice` does not run. Until then, as after each start of
the Linux, such a request goes out by the bot's own proxy, within the bot's
rules and carrying the placeholder, not the value.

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
| File system of each on macOS | ext4, labelled as its disk is named, without `orphan_file` and `metadata_csum_seed` |
| The disks on macOS, by their virtio identifier | `garam-work`, `garam-logins`, `garam-programs`; the system is the first disk, `/dev/vda` |
| A new disk on macOS | says `garam-data: making` in its last 4096 bytes, zeros after it, which the holder writes as it makes one. The system gives it its file system, as the PC cannot make ext4. No other disk is given one, however empty it looks |
| The last MiB of a disk on macOS | is never part of its file system, so that only the system and the holder write it, and `garam-data: making` stands there until the file system is made. A disk that says so and does not hold its form never held data and is made again; one that holds it is not. A disk that the PC made larger has its file system grown to that MiB, or is used at its size where that fails. A disk that still says it is new is not made larger, as its mark would no longer be in its last block: the holder makes it anew at the new size |
| What the PC tells | `/run/garam-pc/pc-addresses`, `/run/garam-pc/pc-memory` and `/run/garam-pc/pc-disk` |
| The disk of the logins on macOS | LUKS2, aes-xts-plain64 with a key of 512 bits, one key slot, opened by 64 random bytes. A header of another form is not opened. What is in it says `garam-data: making` in its own last 4096 bytes, by the write that takes this from the disk |
| The key of the logins on macOS | virtio-vsock port 478, once in a start and to the initial RAM disk: `garam-logins 1` in a line and the 64 bytes, answered in a line: `opened`; `unreadable` where the key is not that of the disk or the disk has no LUKS header, so that the logins are lost to this PC; `failed` for anything else, which says nothing of the disk, so that the holder leaves the disk where it is. An answer that a holder does not know is read as `failed` |
| The words of garam's programs on macOS | `garam.programs=<rootHash>` and `garam.programsoffset=<hashOffset>` on the command line, both required |
| Where garam's programs are on macOS | `/usr/lib/garam/programs` |
| The files of the image that the system names | `garam-bot`, `garam-linux-bridge`, and the adapters beside `garam-bot` |
| The gateway on macOS | `sluice` of the image, run by `garam-egress.service` with `--control`, `--state`, `--keys`, `--create-key`, `--token-broker`, `--fake-ip-range` and `--host-addresses-file`; its folder `/run/garam-egress`, its control socket `sock/control` in it. The bridge of the image names the unit |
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
| `product` | `garam-linux-system` |
| `number` | the time of signing in seconds since 1970; a list is taken only where its number is not below the highest taken |
| `made`, `expires` | that time as a date, and 45 days after it; no system is taken from an expired list |
| `snapshot` | the time of snapshot.debian.org the system is of; Settings says a system older than 30 days |
| `oldest` | the date of the oldest system a PC may still start; one of an earlier date starts no bot |
| `release` | the release whose units the system holds |
| `oldestApp` | the oldest release of the app that can run this system |
| `architectures` | for `amd64` and `arm64`, each file with its path, size and SHA-256, and each package by name, version and SHA-256 |
| `sources` | each source of those packages by name and version, its files each with its path, size and SHA-256 |

Among the files of each architecture are `source/licenses.tar.zst`, the copyright files of the packages,
and `source/sources`, each package with its source's name and version.

The source files stand at `garam/linux-system/sources/<name>/<version>/`, `:` of an epoch written `_`,
once for each name and version whichever systems hold it
([ADR-0493](../../docs/architecture/adr/0493-the-sources-of-garams-linux-are-published-beside-it-once-by-name-and-version-and-kept-while-a-system-can-be-had.md)).
The publication fetches them (`sources.sh`) from the snapshot, which keeps the versions it held, and holds
each file to the hashes of its `.dsc`; one that cannot be had stops it. A source stands beside the systems
that hold its package, and is not removed while one can be had, nor within three years of the last
publication of one.

`oldest` is written in the file of that name here, and a change raises it where an older system is not to
run. A change that raises the form of a disk of garam's Linux raises `oldest` to its system: an older
one leaves the disk as it is and brings no daemon up. `oldestApp` is in `oldest-app`, and a change raises it where the units of a system need a newer
daemon than an older app brings. A system from here does not start without the two words of garam's
programs: `oldest-app` is not below the first release whose holder passes them, and no list of a
system is published before that release. A list is published only where its `number` is above the published one's,
its `snapshot`, `oldest` and `release` are not before, and its `snapshot` is not after it was made. A
development build or a candidate publishes only until a release has.

The weekly run of the `linux-system` workflow builds the newest release's system from the day's snapshot
and says in its summary where a package differs from the published list's, or that list expires within
two weeks. It signs and publishes nothing. Whoever signs a release then runs, within a week:

```sh
gh workflow run linux-system.yml --ref v<release> -f publish_snapshot=<snapshot>
```

The same command publishes the first list of a release, and only on a commit the whole set passed on. A
run that the storage cut off is run again: it sends what is lacking. Where the published list is signed
only by subkeys that have since expired or been revoked, `-f publish_past_key=true` publishes over it. The
signing key is `PACKAGES_SIGNING_KEY` of the `releases` environment, which only `v*` tags may use.

## What an app holds the list to

The first released app fixes these.

- **Signature.** One good signature of the packages key is enough (`CheckNew`, not `CheckSigned`).
- **What it is.** A `product` that is not `garam-linux-system` is refused. A `form` it does not know is
  refused, and the system it has is kept. A member it does not know is passed over.
- **Which list.** A `number` below the highest taken is refused, and so is one more than a day ahead of the
  PC's clock. The highest number is kept with the fingerprint of the packages key's primary key: an app
  that holds another primary key starts from none, and a new subkey changes nothing. It is written before
  the list is kept. Where it cannot be read the kept list's number counts, and where neither can, no list
  is taken.
- **Which files.** The kernel and the initial RAM disk start from copies that were made as their hashes were
  checked and that have no path. The app keeps the system it has and the one before, and removes older ones, but never one that a
  machine runs. One older than `oldest` is not kept to go back to.
- **Which system.** An app older than `oldestApp` takes no system from the list.
- **Sizes.** The app sets a largest size for `list.json`, for each file and for each unpacked file, and
  stops reading a file at its listed size.
- **Paths.** A path that is not exactly `<snapshot>-<release>/<arch>/<system>/<name>` is refused, and the
  names of local files come from the app's own table. An app takes nothing from `sources`.
- **Growing the work's disk.** `resize2fs` is given a size that ends 1 MiB before the disk's end. Without
  one the file system would take in the last block.

## Testing

`test/` boots the macOS system in QEMU with the signed command line and the
commit's image of garam's programs, and brings the host sandbox's tests on a disk
of the test's own. The daemon in the image must answer, the tests pass, and
neither a system nor an image with another root hash or one changed byte may
start. A work disk that is
newer, does not say its form, names it or the logins by a link or cannot be
read is left as it was, and so is a system short of a disk and an empty disk
that does not say it is new. The egress gateway answers, is started again once
killed, and while it is stopped a bot's proxy does not dial what it serves. A disk whose making was cut off is made again, and one
that was used and still says it is being made is not. One that cannot be
grown is used at its size. A disk of the logins in another form, or whose
reading fails, is answered `failed` and is not written.

GitHub's arm64 runners give no KVM, so the arm64 system is started once by
emulation, in the weekly run, in a run by hand and before a publication, and
only there: it is given the key of a new disk of logins, the daemon must answer,
the system be as it says, and the machine turn off when its power button is
pressed. The Windows system is built and compared, and no test
here imports it.
