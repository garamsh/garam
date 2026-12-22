# ADR 0376: Each release tag publishes signed apt, dnf and pacman repositories under `garam/` on the release storage, built from what they list and checked before they are signed

> Status: accepted
> Date: 2026-12-22

Drafted for the package repositories the owner decided on 2026-12-21,
which the PM relayed with this number.

## Context

- **The decision it carries out.** garam runs its own apt, dnf and
  pacman repositories on `dl.garam.sh`. No AUR, distribution repository
  or Flathub yet. The repository metadata is signed with the key the
  releases are signed with. After one registration, updates arrive with
  the system's update. The release pipeline updates the repositories for
  each tag; nobody does it by hand.
- **What stands.** A release tag uploads a signed `.deb`, `.rpm` and
  Arch package to `garam/<version>/` and then rewrites
  `garam/index.json`
  ([ADR-0231](./0231-releases-are-published-on-garam-sh-from-a-release-storage-that-ci-writes-and-the-site-lists.md),
  [ADR-0322](./0322-release-packages-are-signed-with-the-garam-packages-key-a-release-without-the-secret-ships-nothing-and-key-rotation-issues-a-new-subkey-under-the-same-primary.md)).
  The release key puts under `garam/` alone and cannot list or delete
  ([ADR-0242](./0242-a-release-upload-sends-a-large-file-as-multipart-and-marks-each-object-with-its-cache-lifetime.md)).
  The workflow has no concurrency group.

## Decision

1. **Layout.** Each repository is a directory of its own under `garam/`
   and holds its own copy of every package it serves, so that each can
   be moved or removed without the others or the download page.
   - `garam/apt/`: `pool/<file>.deb`, and `dists/stable/` with
     `InRelease` and `main/binary-amd64/` (`Packages`, `Packages.gz`,
     `by-hash/SHA256/<hash>`).
   - `garam/rpm/`: `garam.repo`, and `x86_64/` with the `.rpm` files and
     `repodata/`, `repomd.xml.asc` included.
   - `garam/arch/x86_64/`: every release's `.pkg.tar.zst` and `.sig`,
     `garam.db` and `garam.db.sig`.
2. **One channel.** Every release the storage holds is listed,
   pre-releases included, which is every release there is until launch
   ([ADR-0157](./0157-until-launch-a-release-is-v0-1-0-dev-n-or-v0-1-0-rc-n-and-no-development-build-takes-those-tags.md)).
   A second channel is a later decision.
3. **A `repositories` job of `release.yml`** runs
   `tooling/repo-publish.sh` after `packages`, in the `releases`
   environment. For each repository it reads the published listing,
   keeps it only where its signature verifies with the committed
   `packaging/packages-key.asc`, and adds the releases that
   `garam/index.json` and the running tag name and the listing lacks.
   Nothing else is stored between runs.
4. **Nothing unchecked is signed.** A package is taken from
   `garam/<version>/` and listed only where its signature verifies with
   the committed public key and the name and version inside it are those
   of its file name. A listing altered in the storage does not verify
   and is built again from the packages.
5. **Signing** is with the packages key: apt's `InRelease` is
   clearsigned, dnf's `repomd.xml` and pacman's `garam.db` have detached
   signatures. The packages keep the signatures of ADR-0322, and both
   dnf and pacman check packages and listings.
6. **Order.** Packages and files named by their hash go first; the file
   a reader starts from goes last (`InRelease`, `repomd.xml`,
   `garam.db`). A reader never sees a listing that names a missing file.
   Files replaced in place are served `no-cache` and purged from the
   edge; every other file is immutable for a year.
7. **A run stopped partway** leaves apt as it was: `InRelease` is one
   object and it names its `Packages` by hash. dnf and pacman each keep
   a listing and its signature in two objects, so a run stopped between
   the two leaves a pair that clients refuse until the next run. That
   run finds it unverifiable and builds it again from every release.
   Running the job again is the repair.
8. **Two tags at once.** The job alone has a concurrency group, so one
   run writes at a time. GitHub keeps one run waiting and cancels an
   older waiting one; the run that replaced it lists every release, the
   cancelled one's included. The group is not the workflow's, where a
   cancelled run would publish no packages.
9. **Old versions stay installable.** apt and dnf list every release.
   pacman keeps one version of a name in a database, so `garam.db` lists
   the newest and an older one is installed from its own address with
   `pacman -U`. No file is removed.
10. **The app.** `UpdateService.CheckUpdate` also says whether this PC
    takes updates from one of these repositories: the running program is
    the package's `/usr/bin/garam-desktop` and apt's sources, a dnf
    `.repo` file or `pacman.conf` names a repository under the release
    address. The update notice then says to get the release through the
    system update and offers no download. Otherwise it is unchanged.

## Consequences

- A release stores three more copies of its packages, about 180 MB, and
  none can be deleted with the release key. The first run lists every
  release already published.
- `apt` takes `garam=0:<version>` to install an older release; the
  epoch the package carries is part of its version.
- The app may name a release a few minutes before the repositories hold
  it, and for as long as the `repositories` job fails.
- A registered PC holds the public key it fetched. The signing subkey
  expires on 2028-12-13; a new one must reach those PCs before then,
  which this decision does not arrange.
- The `no-cache` of the replaced files relies on the edge honouring it;
  the purge covers a zone rule that does not.
- A repository is one `baseurl`, `Server` or `deb` line, so another
  store replaces `dl.garam.sh` only with registered PCs changing it.

## Signs the decision was wrong

- A system update reports a hash mismatch or a bad signature for one of
  these repositories after its release job succeeded.
- A release is on the download page and missing from a repository after
  the `repositories` job of the last tag succeeded.
- A run's downloads, which grow when a listing is built again, make the
  job too slow to run for each tag.
