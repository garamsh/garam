# lib/session

The person's session with a platform endpoint: the credentials file it
is kept in between runs, the lock two processes share it under, the
device grant that signs a client in (RFC 8628) and the refresh that
keeps the session live (ADR-0120, ADR-0202). The package doc in
`store.go` is authoritative for what it holds.

- **Imported by** `garam-cli/` and `garam-desktop/`. Each names itself
  to the platform's session list and says where its credentials file
  is and what a refusal tells the person to do, so a session of either
  is listed among the person's sessions and signing one out does not
  sign the other out.
- **Gate:** `make -C lib/session ci`.
