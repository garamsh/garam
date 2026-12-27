# lib/remote

What an owner's devices sign, seal and approve (ADR-0447, ADR-0457,
ADR-0459), as `specs/remote-devices/spec.md` fixes it. The doc comments
in the package are authoritative for each function, and that
specification for each byte.

- **To be imported by** garam-server's `platform/`, by version, and by
  `garam-desktop/`.
- **It does no input or output.** It draws random bytes and asks a
  `crypto.Signer` to sign. Storing, sending and showing are its caller's.
- **Cryptography is the standard library's.** What is composed here is
  what the specification composes.
- **Test vectors** are in `specs/remote-devices/vectors/`, for every
  language alike. `go test -run Vectors -update ./...` writes them
  anew, and the tests fail where they differ from what is committed.
- **Gate:** `make -C lib/remote ci`.
