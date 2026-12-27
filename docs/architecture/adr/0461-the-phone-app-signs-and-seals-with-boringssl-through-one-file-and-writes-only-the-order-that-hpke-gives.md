# ADR 0461: The phone app signs and seals with BoringSSL through one file, and writes only the order that HPKE gives

> Status: accepted; superseded in part by
> [ADR-0468](./0468-a-browsers-receiving-key-is-p-256-since-webkit-does-not-keep-an-x25519-key-that-cannot-be-exported.md)
> (decision 2: a phone has the AEAD of suite 1 alone), and decision 7 is
> changed in part by [ADR-0470](./0470-a-phones-receiving-key-is-kept-where-it-was-put-and-the-app-looks-for-the-lock-below-android-15.md)
> Date: 2026-12-27

## Context

- The phone app is one of the owner's devices (ADR-0447). It signs,
  checks and seals as `specs/remote-devices/` says (ADR-0459), and it is
  written in Dart (ADR-0458).
- The spec needs P-256 signatures, X25519, SHA-256, HKDF, HPKE's base
  mode with ChaCha20-Poly1305 or AES-256-GCM, and the check of a
  passkey's signature. None of it is in Dart's own libraries.
- The private keys are better held by the system than by the app. An
  iPhone's Secure Enclave holds P-256 keys and no X25519 one. Android's
  Keystore agrees with X25519 keys from Android 13, and the app runs
  from Android 11.
- What the packages for Dart offered in December 2026:

  | | What it has | What is against it |
  |---|---|---|
  | `boring` 0.6.0 | bindings to all of BoringSSL's functions, by the Dart team | experimental, and meant for authors of packages; no HPKE among the bindings |
  | `hpke` 0.2.0 | HPKE | three days old, by one author, with an AES of its own in Dart that is not constant in time |
  | `cryptography` 2.9.0 | X25519, both AEADs | no HPKE; its AES in Dart reads tables by secret bytes |
  | `webcrypto` 0.6.4 | BoringSSL behind the browser's interface | no X25519, no ChaCha20-Poly1305, no HPKE |

## Decision

1. **BoringSSL computes everything:** curves, hashes, AEADs, random
   numbers and signatures, through `boring`. No code of ours does.
2. **We write the order of RFC 9180 and nothing else of it:** the base
   mode with DHKEM(X25519, HKDF-SHA256), HKDF-SHA256 and the AEADs of
   the spec's two suites, one message for each encapsulated key. It is
   one file, `lib/src/hpke.dart`, and does not grow into a library. It
   is held to the RFC's vectors with the values between: the shared
   secret, the key and the nonce. Its tests hold what it refuses.
3. **It goes once `boring` opens BoringSSL's own HPKE** in a way that
   works with a key the system holds.
4. **The format is a package of its own, `garam-mobile/remote/`,**
   `garam_remote`. It draws nothing, stores nothing and opens no
   connection. One of its files calls `boring`, the app calls none, and
   a test holds both.
5. **`boring` is at an exact version,** its hash is in `pubspec.lock`,
   and it checks the library it fetches against a hash it carries.
   It is an exception to ADR-0458 decision 6, which takes packages that
   are widely used: BoringSSL is, and this binding of it is not yet.
6. **A private key comes in through a port that does not give it.**
   `SigningKey` signs and `AgreementKey` agrees, so a key that never
   leaves the system serves as well as any other.
7. **Where the system agrees with no X25519 key, the app reads it for
   each use** and wipes it after. That is every iPhone, and Android
   before 13. On an iPhone it is in the keychain for this device alone,
   readable while the phone is unlocked, and in no backup and not in
   iCloud. On Android it is sealed by a key of the Keystore with the same
   meaning. On Android from 13 it stays in the Keystore.
8. **CI runs it in the app on both systems,** where the slow checks run:
   a release build on an Android 11 emulator, a build in an iPhone
   simulator, and a release for a phone that is read for BoringSSL's
   code.

## Alternatives

- **The systems' own code, CryptoKit and Tink, behind a channel.** Both
  are widely used. The format would be written in Swift, Kotlin and
  Dart, no test on a computer would see the code that ships, and Tink's
  HPKE asks for the raw key, so it could not use one in the Keystore.
- **`hpke`, or an AES written in Dart.** See the table: too young, and
  how long it takes tells of the key.
- **BoringSSL's `EVP_HPKE` through bindings of ours.** It is the same
  library built and shipped a second time, and it asks for the raw key.

## Consequences

- **`boring` is experimental.** It may change its interface with any
  version, or end. One file of ours would follow it, and BoringSSL
  itself is what Android and Chrome use. This is looked at before the
  first release.
- A build fetches BoringSSL from the package's releases on GitHub, so
  the first one needs the network. A library with another hash fails the
  build.
- A copy of a key that the runtime made as it moved memory cannot be
  wiped. A key is in memory only while it is used, which keeps this
  short and does not end it.
- The order of HPKE is in our code, and an error in it is ours.

## Signs the decision was wrong

- `boring` ends, or a version of it cannot be built for one of the two
  systems.
- Something the spec needs of HPKE is not in the one file, again and
  again.
