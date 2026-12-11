# ADR 0231: Releases are published on garam.sh from a release storage that CI writes and the site lists

> Status: accepted
> Date: 2026-12-12

Drafted for #2486, which reserves no number: 0231 is the next free one
after 0230 in the open pull requests.

## Context

- **The decision.** Releases, the desktop app included, are published on
  garam.sh, not on GitHub Releases or GitHub Pages. CI may run on
  GitHub; the finished files go to garam.sh. The packages carry no open
  license, and the package signing key's fingerprint is shown on the
  site
  ([discussion 9, comment 20320894](https://github.com/garamsh/discussions/discussions/9#discussioncomment-20320894),
  [comment 20320931](https://github.com/garamsh/discussions/discussions/9#discussioncomment-20320931)).
- **What exists.** `.github/workflows/release.yml` publishes images and
  the chart on a `v*` tag and makes a GitHub release that carries image
  digests only. `make package` builds the `garam` `.deb`, `.rpm` and
  Arch package ([ADR-0217](./0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md))
  and nothing uploads them. The site is a Next.js app with no data of
  its own.

## Decision

1. **The release storage is an object store addressed by a URL.** Under
   it, `<version>/<file>` holds a release's packages and their `.sig`
   files, `index.json` lists releases newest first, and
   `signing-key.asc` is the public key. The site reads it by address
   (`site.releasesUrl`, `GARAM_RELEASES_URL`) and holds no credential
   for it. The storage is aurora's (#2554), and nothing in the code names
   a vendor: another store replaces it by changing configuration alone.
2. **A release tag's `packages` job writes it, over plain HTTPS.** It
   builds with `make package`, PUTs each file, then builds the new
   `index.json` with `tooling/release-index.mjs` from the one in
   storage and PUTs it last, so the index never names a file the
   storage lacks. The destination is the repository variable
   `RELEASES_UPLOAD_URL` and the credential a bearer token in the secret
   `RELEASES_UPLOAD_TOKEN`; while either is unset the job fails at its
   first step, and no address or credential is in the workflow. A
   version already listed is merged per product, since garam and mvmd
   upload under one version, so a re-run repairs a partial release. Only
   a 404 on reading `index.json` starts an empty list; any other answer
   fails the job rather than overwrite the list. `mvmd` uploads its own
   packages under the same prefix from its repository.
3. **The index is the release list API.** Each entry holds version,
   pre-release flag, date and files (name, product, kind, size,
   sha256, signature name). The site serves it at `/releases` with each
   file's address added, and answers 503 while the storage is unset or
   unreadable, so a script does not take an empty list for no release.
4. **`/download` shows it.** The page lists releases, each file with
   its checksum and signature, the signing key's fingerprint
   (`site.signingKeyFingerprint`) and the commands that check a download.
   With no fingerprint configured it links garamsh/mvmd#952, which
   publishes it, and shows no value.
5. **Packages declare the license `Proprietary`**, not an SPDX
   identifier of an open license and not `LicenseRef-Proprietary`.

## Consequences

- A release needs a storage address, a token and a fingerprint that this
  change does not create; until they exist the `packages` job fails and the
  page says no release is published.
- Signing is a separate step (#863); the index records a `.sig` beside a
  package when one exists and none otherwise.
- The index is read and rewritten by one job per tag, so two tags
  pushed together can lose one entry; a re-run of the lost tag's job
  restores it.
