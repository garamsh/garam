# lib/session

The person's session with a platform endpoint: the credentials file it
is kept in between runs, the lock two processes share it under, the
device grant that signs the CLI in (RFC 8628), the authorization code
with PKCE over a loopback redirect that signs the desktop app in
(RFC 8252, ADR-0340), and the refresh that keeps the session live
(ADR-0120, ADR-0202). A native client's session is bound to a P-256
device key: each code redemption and refresh carries its DPoP proof
(RFC 9449, ADR-0367 decision 4), and the session is named by the
device. The credentials, key included, are kept in a `Vault` the client
supplies (the desktop's is the keyring, or memory where none answers)
and in no file; the CLI keeps its file. `issuertest/` is a stand-in for garam's issuer
that tests of a native client sign in through. The package doc in
`store.go` is authoritative for what it holds.

- **Imported by** `garam-cli/` and `garam-desktop/`. Each names itself
  to the platform's session list and says where its credentials file
  is and what a refusal tells the person to do, so a session of either
  is listed among the person's sessions and signing one out does not
  sign the other out.
- **Gate:** `make -C lib/session ci`.
