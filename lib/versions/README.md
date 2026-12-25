# lib/versions

What a version of garam in a folder on a PC says of itself, and whether
it is the one that was signed (ADR-0395): `manifest.go` reads its
`update.json`, `signature.go` holds that to the packages key and
`folder.go` holds the folder's files to it.

- **Imported by** `garam-launch/`, which checks a version of the
  person's before each start of it.
- **What it takes is a version that is on the PC.** A signature is
  judged by the date it was made, so a version stays good when its
  subkey expires. That date is the signer's word, so it is no check of a
  version that is new to the PC.
- **`tooling/update-manifest.mjs`** makes `update.json` and is
  authoritative for its form.
- **Tests** make versions and keys with `versionstest`.
- **Gate:** `make -C lib/versions ci`.
