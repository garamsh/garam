# ADR 0467: The approved browser's format is a TypeScript package of its own that holds the viewer's part alone and loads no library

> Status: accepted
> Date: 2026-12-28

## Context

- ADR-0457 lets an approved browser talk with the bots of the owner's
  PC. It decides the browser's keys, its suite, and that HPKE is put
  together from WebCrypto's calls in a module of ours, with no
  cryptography library loaded.
  The versions it names that have X25519 are Chrome 133, Firefox 130
  and Safari 17; none has ChaCha20-Poly1305 or HPKE as one call.
- It leaves open where that code lives and how much of the format it
  holds. The page is served by garam-server, and `specs/remote-devices/`
  is here.
- `lib/remote/` is the Go form of the spec and `garam-mobile/remote/`
  the Dart one (ADR-0461).

## Decision

1. **It is the package `lib/remote-ts/`,** `@garam/remote-ts`, which
   ships TypeScript source. The web takes it by a commit of this
   repository, as it takes `lib/design/`. It has no runtime dependency,
   and its lint refuses an import from the app that compiles it.
2. **It holds what a browser does, and no more:** its own keys, being
   approved, checking the list and the key documents, sealing and
   opening, the words, `opened` and leaving. It signs no entry of the
   list and has no part of a host or a relay.
3. **Every vector a viewer can be given runs in its tests,** those it
   refuses with them. What only a host or a relay refuses, of a send
   approval and of a session claim, has no code here: of those two files
   the tests check the bytes a browser writes and signs. A browser
   approves no device and scans no code, so of `approvals.json` the tests
   run what a new device makes and is given, and the listed device's
   checks of an offer and the reading of a code have no code here.
4. **Values are as the documents write them:** hashes, keys and
   signatures are base64url text. A list is a value that does not
   change, so a refused entry leaves nothing half taken.
5. **It draws no screen, stores nothing and calls no server.** Its keys
   are WebCrypto keys that no script can export, which its caller stores
   as they are.

## Alternatives

- **In garam-server's web.** The vectors would be read from another
  repository by a pin, and a change to the format could merge here
  without the browser's code having run against it.
- **`lib/remote/` compiled to WebAssembly.** Go's cryptography takes a
  key's bytes, so the private keys would be in the page's memory, where
  WebCrypto keeps them out of a script's reach. It is also several
  megabytes on the one page where code is the weak part.
- **A package for HPKE from outside.** ADR-0457 rules out a
  cryptography library on this page.

## Consequences

- The spec has three implementations to keep to the vectors: Go, Dart
  and TypeScript.
- The order of HPKE and the rules of a list are written a third time,
  and an error in them is ours.

## Signs the decision was wrong

- A rule of the format changes and one of the three is left behind
  while its tests stay green.
- The web needs a host's part of the format.
