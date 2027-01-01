# ADR 0487: The signed list of garam's Linux is one file, replaced in place, numbered and expiring, with its files, licences and sources at paths of its own

> Status: accepted; supersedes decision 6 of [ADR-0376](./0376-each-release-tag-publishes-signed-apt-dnf-and-pacman-repositories-under-garam-on-the-release-storage-built-from-what-they-list-and-checked-before-they-are-signed.md) in part; decision 6 superseded in part by [ADR-0493](./0493-the-sources-of-garams-linux-are-published-beside-it-once-by-name-and-version-and-kept-while-a-system-can-be-had.md)
> Date: 2027-01-01

The PM gave the number and decided the points below.

## Context

[ADR-0477](./0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)
decision 7 has garam's Linux go out, signed, without a new version of the
app, so the app has to find the newest list at an address it already knows.
ADR-0376 decision 6 names the paths the release storage overwrites, and no
list of this kind is among them. A list and a detached signature replaced
as two objects can be read half old and half new. ADR-0464 leaves open that
an old list is served as current.

## Decision

1. **One path more is overwritten:** `garam/linux-system/list.json`, served
   `max-age=60` and purged from the edge.
2. **The list and its signature are that one file,** `{"signed": <base64 of
   the list's bytes>, "signature": <armored detached OpenPGP signature over
   those bytes>}`. The key and the kind of signature are ADR-0464's. The app
   checks the signature over the decoded bytes, and only then reads them. The
   list names what it is, `product: "garam-linux-system"`, since the same key
   signs other manifests.
3. **The app holds it to going forward by what is signed.** The list has a
   `number`, the time of signing in seconds since 1970. The app keeps the
   highest number it has taken and takes no list below it. Neither the
   server nor a cache is relied on for this. No list's snapshot date is after
   its number. A list names the oldest release of the app that can run its
   system, and an older app takes none from it.
4. **A list expires 45 days after it is made.** From an expired list the app
   takes no new system. A system it has already taken goes on being started,
   within ADR-0477's oldest allowed, and Settings says that the list is out
   of date. A PC with no system yet cannot set up bots until a current list
   is published.
5. **Files are never overwritten.** Each publication's files stand below
   `garam/linux-system/<snapshot>-<release>/`. A file already there is taken
   where its bytes are the listed ones, so a run that was cut off is run again.
6. **Licences and sources stand with the files** and are named in the list:
   for each architecture the copyright files of every package and of the
   common licences, and a list of each package's source, by name and version,
   with the dated snapshot to get it from.
7. **A person starts every publication,** from a release's tag on whose
   commit the whole set passed. The weekly run builds and compares and holds no
   key. The key is the packages key of the `releases` environment (ADR-0322),
   and a new signing subkey signs beside the old one until the apps that are
   kept hold the new public key. A published list signed only by subkeys since
   expired or revoked is published over only where the person says so.
8. **A publication never goes back a release.** The list's `release` is not
   lower than the published one's. Development builds and candidates publish
   only until a release has, since every PC reads the one list.

## Rejected

- **The list and its signature as two files,** as the repositories' listings
  are: a reader between the two writes holds a pair that does not match.
- **Naming the list from `garam/index.json`:** the index has no signature,
  and its writer is the release of a version, which a weekly system is not.

## Consequences

- Where nobody publishes for 45 days, new setups stop until somebody does.
  The weekly run warns within two weeks of the end, in its summary alone.
- A PC whose clock is far ahead takes no new system.
