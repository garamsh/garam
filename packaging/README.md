# The `garam` package

The one install for a PC that runs bots (ADR-0217): `make package` at
the repository root builds a `.deb`, an `.rpm` and an Arch package
named `garam` that carry the desktop app and garam-bot's daemon
together. It is the only Linux package (ADR-0465). It replaces
`garam-desktop`, `garam-bot-daemon` and the host connector's
`garam-connector`, which earlier commits built and none builds now.

## Build

- `make package` writes the three into `packaging/out/dist/`. It builds
  the desktop app (Go, Node and WebKitGTK) and garam-bot's daemon
  from the in-tree module under `bot/`, taking its `packaging/` for the
  daemon's files.
- `make update-files`, which the packages build on, writes what the app
  updates itself from beside them (ADR-0395):
  `garam-<ver>-linux-amd64.tar.gz`, the version's five programs, and
  `update.json`, which names each with its size and SHA-256. The same
  commit makes the same bytes. `tooling/update-bundle.sh` makes, signs
  and checks them, and `update.json` is unsigned until a release. The
  release also writes and signs `packages.json`, which lists the three
  packages for `garam-install`.
- On Arch, `make package-arch` builds
  `packaging/out/dist/garam-<ver>-x86_64.pkg.tar.zst` alone and reads it
  back with `bsdtar`. `make package` also reads back the `.deb` and the
  `.rpm`, which takes `dpkg-deb` and `rpm`.
- `make test-package-arch` builds them and installs the Arch package in
  an unprivileged Arch container that runs no systemd, checking the
  files, the accounts, the units and the removal.
- `make test-packages` builds three stand-ins for the separate
  packages, installs them and then the bundle in unprivileged Debian
  and Fedora containers that run no systemd, and checks that the bundle
  replaces them and writes its files.
- None of these is part of `make ci`: `.github/workflows/ci.yml`'s
  `packages` job runs them, through `make packages-check`, on every push
  to `dev`, on every promotion and on a pull request that runs the whole
  set and changes more than documents and tests (ADR-0392). A pull
  request uploads nothing; a release tag uploads the three to the
  release storage (ADR-0231).

## Where the programs are

- `/usr/lib/garam/` holds the version's five programs and its
  `update.json`: `garam-desktop`, `garam-bot`, both adapters and
  `sluice`.
- `/usr/bin/garam-desktop` and `/usr/bin/garam-bot` are the launcher
  (`garam-launch/`), which starts one of the versions on the PC
  (ADR-0395). `/usr/lib/garam/garam-launch` is a link to the second, for
  the launcher's own verbs.
- `/usr/lib/garam/garam-install` is what root runs, through `pkexec` and
  the polkit action `sh.garam.update`, where a version needs a newer
  package than the one installed (desktop-update.md §Packages and the
  system part).
- `/usr/lib/systemd/user/garam-egress@.service` holds the app's egress
  gateway while the app is replaced.
- `/usr/lib/garam-previous/<version>/` holds a version an upgrade
  replaced, as hard links that `preinstall.sh` makes before the new
  files are written. The launcher goes back to one where the new version
  fails. After the files are in place the postinstall runs `garam-launch
  prune-previous`, which keeps the version just replaced and those that
  last passed for someone
  ([desktop-update.md](../docs/architecture/desktop-update.md) §A
  version that does not start). Installing the same version again
  changes nothing there, and a removal deletes the folder. A package
  from before the launcher leaves none.
- `/var/lib/garam/passed/` is where each person's launcher says which
  version passed for them, as the name of an empty file. The
  postinstall takes away the names of accounts that are gone and all but
  the last of each person's.
- `/var/lib/garam/isolation/` says which bots run without isolation
  (ADR-0451), written by `garam-bot isolation-off`. A removal of the
  package deletes it, and so does a first install; an upgrade keeps it.

## What a release says of itself

`update.json` also says what a version may follow and what it needs.
Most of that is the code's own: the runner protocols and the forms the
app's and the daemon's data are kept in, which `cmd/release-facts` of
each module prints. What no code knows is in `release.json`:

- **`follows`** is the oldest version whose app may take this one
  directly, and is below this one. It goes up to the release that
  first reads a new form of the data, in the release that first writes
  that form.
- **`systemPart`** is the number of the part only the package can
  change. It goes up with a unit, an AppArmor profile, a polkit action,
  the launcher, the signing key, or a library or program the package
  depends on.
- **`urgent`** is `null`, or `{"version": "0.1.9", "why": "…"}` where
  that version closes a hole: one line, which the app shows beside its
  button. It is told of that version alone, so the entry may stay.

## Replacing the signing key

The signing subkey expires on 2028-12-13. Its replacement is a new
subkey under the same primary (ADR-0322), in this order, begun by
2028-06-13. desktop-update.md §Replacing the signing key says why.

1. The holder of the primary key issues the new subkey and exports the
   public key, which then holds both. The new public key replaces
   `packaging/packages-key.asc` and what
   `https://dl.garam.sh/signing-key.asc` answers.
2. `systemPart` in `release.json` goes up, and a release is made with
   `PACKAGES_SIGNING_KEY` unchanged. An installed garam checks it by the
   key it has, and gets the new public key from it.
3. Only then does `PACKAGES_SIGNING_KEY` become an export of both
   subkeys. `update.json.sig` holds a signature by each from then on, and
   a garam that knows either takes it. The packages and the
   repositories' listings hold one signature, by the newer subkey: a PC
   registered to a repository before step 1 has to take the new public
   key there first.
4. Once the old subkey expired it signs no more, and the next export of
   the secret leaves it out.

`tooling/update-bundle.sh sign` fails where the secret holds a subkey
that `packages-key.asc` does not, so steps 1 and 3 cannot change places.
A subkey that was stolen is revoked at once, and the order above does
not wait for it: garam then needs an update by the package.

## Install

Released packages, the desktop app included, are downloaded from
[garam.sh/download](https://garam.sh/download), which also shows the
signing key's fingerprint and how to check a download. A package built
locally installs as below.

- Debian: `sudo apt install ./packaging/out/dist/*.deb`
- Fedora: `sudo dnf install ./packaging/out/dist/*.rpm`
- Arch: `sudo pacman -U ./packaging/out/dist/*.pkg.tar.zst`

The RHEL 10 family (Rocky Linux, AlmaLinux) needs EPEL for the app's
WebKitGTK 6 library, which its own repositories do not carry: where
`dnf install` ends with `nothing provides webkitgtk6.0`, run
`sudo dnf install epel-release` and
`sudo dnf config-manager --set-enabled crb`, and install again. dnf
resolves the dependencies before any script of the package runs, so the
package cannot say this itself; the download page and this file are
where it is said.

A PC registered to one of the repositories the release publishes
(ADR-0376) takes new releases with its system update, and no
pre-release above the highest release (ADR-0443). Each command
registers and installs:

- Debian and Ubuntu:
  `curl -fsSL https://dl.garam.sh/signing-key.asc | sudo tee /etc/apt/keyrings/garam.asc >/dev/null && echo 'deb [signed-by=/etc/apt/keyrings/garam.asc arch=amd64] https://dl.garam.sh/garam/apt stable main' | sudo tee /etc/apt/sources.list.d/garam.list && sudo apt update && sudo apt install garam`
- Fedora:
  `sudo curl -fsSLo /etc/yum.repos.d/garam.repo https://dl.garam.sh/garam/rpm/garam.repo && sudo dnf install garam`
- Arch:
  `curl -fsSL https://dl.garam.sh/signing-key.asc | sudo pacman-key --add - && sudo pacman-key --lsign-key 316A510DE4AEFE154CBD340202891D015243F346 && { grep -q '^\[garam\]' /etc/pacman.conf || printf '\n[garam]\nSigLevel = Required\nServer = https://dl.garam.sh/garam/arch/$arch\n' | sudo tee -a /etc/pacman.conf; } && sudo pacman -Syu garam`
- RHEL 10 family (Rocky Linux, AlmaLinux), EPEL first:
  `sudo dnf install -y epel-release && sudo dnf config-manager --set-enabled crb && sudo curl -fsSLo /etc/yum.repos.d/garam.repo https://dl.garam.sh/garam/rpm/garam.repo && sudo dnf install garam`

An older release is `sudo apt install garam=0:<version>`,
`sudo dnf downgrade garam-<version>`, or `sudo pacman -U` with the
package's address under `https://dl.garam.sh/garam/arch/x86_64/`, where
`<version>` is written with `~` for `-` (`0.1.0~rc.1`). `make
test-repositories` publishes stand-ins of the package with a throwaway
key and installs and upgrades from them in Debian, Fedora and Arch
containers.

What an update does to an open app and to bots at work is tried in
virtual machines, which need `qemu` and KVM:
`packaging/test/update/build.sh`, and then
`packaging/test/update/run.sh <distro> <scene>...`
([desktop-update.md](../docs/architecture/desktop-update.md) §How it is
verified). It is not part of `make ci`.

It replaces any of the separate packages already installed. It makes
no system account and starts no system service. The daemon is each
person's own `systemd --user` service (garam-bot ADR 0100): the package
installs its unit under `/usr/lib/systemd/user/` and makes no account
for it. A first install enables it for every account with
`systemctl --global enable` (ADR-0359), so it starts at each person's
next login and nobody runs a command; it does not start it in a session
already open. An upgrade leaves the setting as an administrator left it
and restarts the daemon of each person signed in, while the bots go on
working: each bot's workspace is a unit of its own
(`garam-bot-runner@.service`, in `garam-bots.slice`), which the new
daemon takes over (ADR-0395). The upgrade from a release without that
unit ends the bots' tasks once, and so does a downgrade to one. A
removal disables the daemon for every account and stops it and every
bot, so an install after a removal enables it
again, though dpkg reports that install as an upgrade. A person who does not want it runs
`systemctl --user mask garam-bot-daemon.service`.

An upgrade from a release that carried the host connector stops
`garam-connector.service` and no longer enables it (ADR-0331). It
leaves the connector's account, its state and an edited
`/etc/garam/connector.env`, which a person removes with:

- `sudo userdel garam-connector`
- `sudo rm -r /var/lib/garam-connector`
- `sudo rm -f /etc/garam/connector.env /etc/garam/server-root.crt`

The `.deb` also installs an AppArmor profile, `/etc/apparmor.d/garam-bwrap`,
and loads it. Ubuntu 23.10 and later refuse a program they do not know a
user namespace, and Ubuntu 26.04's own profile of `/usr/bin/bwrap` takes the
capabilities the sandbox needs to bring its loopback up; without this the
host sandbox is not linked and a Bot never gets a workspace. The profile is
attached to `/usr/lib/garam/bwrap`, a hard link of `/usr/bin/bwrap` (a copy
where they are on different file systems) that the postinstall makes and a
dpkg trigger on `/usr/bin/bwrap` keeps current after an upgrade of
bubblewrap, and the daemon runs that path (`--sandbox-bwrap`, set by the
`.deb`'s drop-in `garam-bot-daemon.service.d/bwrap.conf`). No profile of
`/usr/bin/bwrap` is changed, so Flatpak and every other user of it stay under
Ubuntu's (ADR-0361). The profile adds no confinement; a person's additions go
in `/etc/apparmor.d/local/garam-bwrap`. A removal unloads it and deletes the
copy, and a purge deletes the profile's file.

The `.deb` installs a second profile, `/etc/apparmor.d/garam-desktop`,
attached to `/usr/bin/garam-desktop`: the app's WebKitGTK starts
`/usr/bin/bwrap`, and on Ubuntu 24.04 the app stops as it opens without it
(ADR-0384). It allows a user namespace and confines nothing; it is loaded,
unloaded and purged with the other, and a person's additions go in
`/etc/apparmor.d/local/garam-desktop`. `make package` fails where the
`.deb` holds either profile's file no longer.

It carries the daemon's files as `garam-bot-daemon` does: the
`claude-code` adapter, which every Bot of the class `standard` starts
in the host sandbox (ADR-0220), and both WorkspaceClasses, `standard`
and `container`. It recommends bubblewrap, which that sandbox needs,
and depends on git, with which every bot's home is made, and on the
`sqlite3` program (`sqlite3` in the `.deb`, `sqlite` in the others),
without which the daemon cannot remove a deleted chat from opencode's
database.

It also recommends Noto's CJK fonts (`fonts-noto-cjk`,
`google-noto-sans-cjk-fonts`, and `noto-fonts-cjk` as an Arch
optdepend). The app carries no CJK font, so a PDF that embeds none of
its Chinese, Japanese or Korean letters is drawn with the computer's.

It recommends, too, the GStreamer plugins the app's web view plays a
video with: `gstreamer1.0-plugins-good` and `gstreamer1.0-libav`,
`gstreamer1-plugins-good` and `gstreamer1-plugin-libav`, and
`gst-plugins-good` and `gst-libav` as Arch optdepends.

An upgrade from a release that ran the daemon as the system account
`garam-bot` leaves that account and its state in
`/var/lib/garam-bot-daemon`; the desktop app offers to move the state
to the person's own daemon, as
`bot/docs/operations/daemon-linux.md` §Moving from the system service
says.

## Still owed

- **The workspace images are not shipped as archives.** garam-bot's
  `make local-images` builds them but saves no archive, so a Bot has no
  workspace until `daemon.env` names them
  (garam-bot `docs/operations/daemon-linux.md`); #2248 carries it.

## Uninstall

- Debian: `sudo apt remove garam`, or `apt purge` to drop the env files.
- Fedora: `sudo dnf remove garam`
- Arch: `sudo pacman -R garam`
