# ADR 0368: The browser target's pin is made from a version file in the repository, signed by each release tag, and is the one path the release storage overwrites

> Status: accepted; supersedes decision 2 of [ADR-0231](./0231-releases-are-published-on-garam-sh-from-a-release-storage-that-ci-writes-and-the-site-lists.md) in part; decision 3 superseded in part by [ADR-0376](./0376-each-release-tag-publishes-signed-apt-dnf-and-pacman-repositories-under-garam-on-the-release-storage-built-from-what-they-list-and-checked-before-they-are-signed.md)
> Date: 2026-12-21

Drafted for the PR that follows #3243, which reads the pin. The number
is the next free one after 0367 on `dev` and in the open pull requests;
no issue reserved it. The publisher, the address and the key's place were
decided by the PM on 2026-12-21.

## Context

- **What reads the pin.** The daemon reads `browser-pin.json` and its
  detached signature daily while a Bot declares an enabled browser target
  ([ADR-0366](./0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md)
  §2, bot ADR 0106 decision 4, #3243). It checks the signature against a
  file of keys, refuses a pin older than the one it holds, and turns the
  browser off at the pin's `notAfter`. Nothing wrote the pin and nothing
  put the keys file on a PC.
- **What the storage allows.** Decision 2 of ADR-0231 never replaces a
  published file, which the year-long `immutable` header of
  [ADR-0242](./0242-a-release-upload-sends-a-large-file-as-multipart-and-marks-each-object-with-its-cache-lifetime.md)
  depends on. The release key puts, gets and aborts multipart uploads
  under `garam/` alone (ADR-0242 decision 3).
- **What the pin must be.** A file at one address that a later release
  replaces: a PC reads the same address every day and must find the newest
  pin there. A `notAfter` is a date that moves forward, so a pin that
  could never be replaced would turn every PC's browser off at its first
  `notAfter`.

## Decision

1. **The pin's content has one source in the repository:**
   `bot/browser/chrome-for-testing.json`, holding the Chrome for Testing
   `version` and the `sha256` of its `linux64` `chrome-headless-shell`
   zip. Only a pull request changes it, and nothing updates it by itself:
   moving the browser is a reviewed change, as ADR-0366 has the PM move
   it within 7 days of a Chrome stable security release.
2. **Each release tag makes and signs the pin.** The `packages` job runs
   `tooling/browser-pin.sh` after the packages are built: it writes
   `browser-pin.json` from the source with a `notAfter` 21 days from the
   run, signs it with the packages key
   ([ADR-0322](./0322-release-packages-are-signed-with-the-garam-packages-key-a-release-without-the-secret-ships-nothing-and-key-rotation-issues-a-new-subkey-under-the-same-primary.md))
   into `browser-pin.json.sig`, and checks the signature against a keyring
   holding the committed `packaging/packages-key.asc` alone, so a secret
   that is not that key's fails the release, before anything is published.
   A pull request that changes the source downloads the zip it names and
   compares its sha256 (`bot-ci.yml`, `browser-source`). The pin and
   its signature go to a directory of their own, not into the packages'
   `dist`.
3. **The pin is the one path the storage overwrites.**
   `tooling/release-publish.sh` takes the pin directory as an optional
   argument and, after it has checked that no file of the release is
   published and before it sends the release's files, writes
   `garam/browser/browser-pin.json.sig` and then `garam/browser/browser-pin.json`
   over what is there, each with `Cache-Control: public, max-age=60`. The
   public address is `https://dl.garam.sh/garam/browser/browser-pin.json`,
   under `garam/` because that is all the release key reaches. The rule of
   decision 2 of ADR-0231 stands for every other path, and the script
   refuses a pin directory that holds anything but the two files.
4. **The pin's cache is purged with the release's.**
   `tooling/release-purge.sh` takes the same directory and adds the two
   addresses to the URLs it purges, before the index, as it does for a
   release's files (ADR-0242's consequence for a replaced object).
5. **The public key ships in the package.** `packaging/nfpm.yaml` installs
   `packaging/packages-key.asc`, the public key published at
   `https://dl.garam.sh/signing-key.asc`, as
   `/usr/share/garam/packages-key.asc`. The daemon's
   `--browser-pin-keys` and `--browser-pin-url` default to that file and
   to the address of decision 3. A daemon on a PC without the file starts
   and reads no pin. A key rotation (ADR-0322) updates the file in the
   same change that republishes the key.

## Consequences

- A PC's browser turns off 21 days after the last release tag, because
  every pin is made at a tag and nothing else makes one. Releases at least
  every 21 days keep it on; a longer gap needs a release or a later change
  that makes the pin on a schedule.
- The pin and its signature are two objects, so a PC that reads between
  the two writes sees a pin its signature does not match, refuses it and
  tries again a minute later (#3243's backoff). The signature is written
  before the pin.
- A rerun of an older tag publishes that tag's source. If that version is
  older than the one published, PCs that hold the newer pin refuse it as
  older and keep theirs; a PC that has read none takes the older version.
- The pin is written before the release's files, and a rerun is possible
  where it fails, because it overwrites; once a file of the release is
  published a rerun stops, as before.
- A PC that has the package before it has the pin's address reachable
  reads nothing and has no browser, which is the state without a pin.
- The release key needs permission to put over an existing object under
  `garam/browser/`, which no run has used yet.

## Signs the decision was wrong

- The first release that publishes the pin fails to write it: the key
  cannot replace an object, or the store keeps versions or a lock.
- A PC's browser is off for a gap between tags that nobody can shorten.
- A PC reads a pin and its signature that do not match more than once a
  release, which means the two writes are not close enough.

## Errata

- 2026-12-23 — §Decision names the job `bot-ci.yml`, `browser-source`.
  The job is gone: `bot-ci.yml`'s `ci` job fetches the same zip and
  compares the same sha256 before its tests, on every change that ran
  `browser-source`.
