# lib/versions

What a version of garam in a folder on a PC says of itself, and whether
it is the one that was signed (ADR-0395): `manifest.go` reads its
`update.json`, `signature.go` holds that to the packages key and
`folder.go` holds the folder's files to it.

- **Imported by** `garam-launch/`, which checks a version of the
  person's before each start of it, and by `garam-desktop/`, which
  brings one to the PC.
- **`CheckSigned` is for a version that is on the PC.** A signature is
  judged by the date it was made, so a version stays good when its
  subkey expires. That date is the signer's word, so a version that is
  new to the PC is held to `CheckNew`, by the keys as they are now.
- **`Report`** is what `garam-launch state` prints and the app reads.
- **`tooling/update-manifest.mjs`** makes `update.json` and is
  authoritative for its form.
- **Tests** make versions and keys with `versionstest`.
- **Gate:** `make -C lib/versions ci`.
