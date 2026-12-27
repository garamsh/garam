# ADR 0468: A browser's receiving key is P-256, since WebKit does not keep an X25519 key that cannot be exported

> Status: accepted; supersedes in part
> [ADR-0457](./0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)
> (decision 9: suite 2's KEM, the one receiving key for both suites and
> the versions X25519 set) and
> [ADR-0461](./0461-the-phone-app-signs-and-seals-with-boringssl-through-one-file-and-writes-only-the-order-that-hpke-gives.md)
> (decision 2: the AEADs a phone has)
> Date: 2026-12-28

## Context

- ADR-0457 §8 has a browser's receiving key be a WebCrypto key that
  cannot be exported, kept in IndexedDB. §9 makes it X25519.
- `make -C lib/remote-ts check-browsers` and `check-safari` make the
  keys, store them and read them back, at once, after a reload and,
  where the engine can be closed, after a restart.
- **WebKit loses the X25519 key.** Playwright's WebKit 26.5 on Linux
  and Safari 27.2 on macOS 26 do not read back a stored X25519 key pair,
  and WebKit not even its public key alone. Chromium and Firefox do.
- The same engines keep the ECDSA P-256 pair, the AES-GCM key and an
  ECDH P-256 pair that cannot be exported.

## Decision

1. **Suite 2 is DHKEM(P-256, HKDF-SHA256), HKDF-SHA256, AES-256-GCM.**
   No new number: suite 2 is a browser's alone, and no released app has
   made a key or an envelope of it. Suite 1 stays.
2. **A key is of one suite.** A host's key document holds an X25519 key
   for suite 1 and a P-256 key for suite 2. Both change weekly and are
   destroyed by one rule. A browser's holds the P-256 one, a phone's the
   X25519 one. The limit of 4 keys holds them.
3. **The suite gives the form.** A suite 2 key and `enc` are the 65
   bytes of an uncompressed point, held to the curve before use. Not
   every engine checks the curve, so the library does, and relies on
   none. The check for a secret of zeros is suite 1's.
4. **No browser version comes from the suite.** ECDH P-256, HMAC and
   AES-GCM were in Chrome, Edge, Firefox and Safari before the versions
   ADR-0457 names for X25519, which the page no longer needs. The two
   checks hold the engines of the day to it.
5. **A phone has no suite 2.** `garam-mobile/remote/` neither seals nor
   opens by it, and reads a host's key of it.

## Alternatives

- **Keep X25519 and store it wrapped by an AES key that cannot be
  exported.** It reads back in all three engines. But any script of the
  origin can take the wrapping key and unwrap the private key as one that
  can be exported, which was done in Chromium, Firefox and WebKit. What
  §8 gives, that no script takes the key, would be gone.
- **Keep X25519 and support no Safari.** An iPhone's browser and a Mac's
  Safari are among the ones an owner has.

## Consequences

- A host keeps two private receiving keys where it kept one.
- HPKE in `lib/remote-ts/` is held to the CFRG vector of P-256 with
  AES-256-GCM, and `lib/remote/` takes the curve from the suite.
- A script on the page can still use the key while it runs, as before.
