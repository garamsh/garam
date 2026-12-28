# What the phone app encrypts with

Every use of cryptography in `garam-mobile/`, for the app for iPhone and
Android ([mobile-app.md](./mobile-app.md)).

**Built in part, and released to nobody**, as the app is. The rows under
§Remote use run only in a build with remote use.

## Current decisions

- **No cryptographic algorithm is the app's own.** Each cipher, hash,
  signature and key agreement below is a published standard, done by
  the system or a library. One construction is written here: HPKE's key
  schedule (RFC 9180), in Dart over BoringSSL's HKDF and AEAD
  (`remote/lib/src/hpke.dart`), tested against the RFC's vectors.
- **Not all of it is the system's.** BoringSSL comes with the app, in
  the `boring` package and in the Dart runtime.
- **Apple is told that no document is owed.** Every algorithm here is a
  published standard, and part of it is not the system's, for which
  Apple's table asks a French declaration alone, and only of an app the
  App Store offers in France. So `ios/Runner/Info.plist` sets
  `ITSAppUsesNonExemptEncryption` to false. Before the store offers the
  app in France, the declaration is filed and this answer is read again.
- **The list changes with the code.** A change that adds, drops or
  replaces a use of cryptography changes this page.

"BoringSSL" below is the package `boring` 0.6.0, and every P-256
signature is ECDSA over SHA-256.

### In every build

| What for | Scheme and key | Implementation | System |
|---|---|---|---|
| Connection to garam and its relay | TLS | the Dart runtime of Flutter 3.47.7 (its BoringSSL), against the system's trusted roots | both |
| Connections of Google's sign-in, the in-app browser and notifications | TLS | the system, and Google's libraries over it | both |
| Binding a session to the phone (DPoP, RFC 9449) | ECDSA P-256 | Secure Enclave through Security.framework | iPhone |
| | | Android Keystore | Android |
| Digests of that proof and of the sign-in nonce | SHA-256 | Dart `crypto` 3.0.8 | both |
| Random values of a sign-in and a session | 32 bytes | Dart `Random.secure`, the system's generator | both |
| Session tokens at rest | Keychain item, this device only, after first unlock | `flutter_secure_storage` 11.2.0 (`flutter_secure_storage_darwin` 0.4.3) over the Keychain | iPhone |
| | AES-128-GCM, its key wrapped by RSA-2048 OAEP (SHA-256, MGF1 with SHA-1) in the Keystore | `flutter_secure_storage` 11.2.0; it links Tink 1.23.0 to read what its older releases stored | Android |
| Sign in with Apple | an ID token that garam's server verifies | AuthenticationServices | iPhone |
| Sign in with Google | OAuth with PKCE (SHA-256), an ID token that garam's server verifies | GoogleSignIn 10.1.0 with AppAuth 3.1.0 and GTMAppAuth 6.1.0 | iPhone |
| | an ID token that garam's server verifies | Credential Manager and Google Play services, through `google_sign_in` 7.2.0 | Android |
| App lock | no encryption; the system says who unlocked | `local_auth` 3.0.4 over LocalAuthentication and BiometricPrompt | both |

### Remote use

The envelopes, documents and keys are those of
[remote-devices.md](./remote-devices.md).

| What for | Scheme and key | Implementation | System |
|---|---|---|---|
| Sealing what goes to another device | HPKE base mode: DHKEM(X25519, HKDF-SHA256), HKDF-SHA256, ChaCha20-Poly1305 with a 256-bit key | `hpke.dart` over BoringSSL | both |
| Signing envelopes, key documents and the device list | ECDSA P-256 with the identity or approval key | Secure Enclave through Security.framework | iPhone |
| | | Android Keystore; the approval key asks for the person through BiometricPrompt | Android |
| Verifying another device's signatures, and digests of documents | ECDSA P-256, SHA-256 | BoringSSL | both |
| Receiving key | X25519 | made and used by BoringSSL, kept as a Keychain item of this device only, when unlocked | iPhone |
| | | Android Keystore where it agrees with X25519 (Android 13 and later) | Android |
| | | elsewhere BoringSSL, the private half sealed by an AES-128-GCM key of the Keystore | Android |
| Proof of a scanned code, numbers two devices compare | HMAC-SHA256 with a 256-bit secret, SHA-256 | BoringSSL | both |
| What is kept of each PC | ChaCha20-Poly1305 with a 256-bit key | BoringSSL; the key is drawn by `Random.secure` and kept as the session tokens are | both |
| The list of devices the phone trusts | as the session tokens | `flutter_secure_storage` 11.2.0 | both |
| Random values | | BoringSSL `RAND_bytes` | both |

A notification carries nothing the app seals or opens: the system's
push service delivers it (Firebase Cloud Messaging 26.0.3 on Android,
APNs on iPhone).

## Rationale

The envelopes' schemes are the specification's
([ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)),
BoringSSL and the system keys are
[ADR-0461](./adr/0461-the-phone-app-signs-and-seals-with-boringssl-through-one-file-and-writes-only-the-order-that-hpke-gives.md)'s,
and a phone has suite 1 alone
([ADR-0468](./adr/0468-a-browsers-receiving-key-is-p-256-since-webkit-does-not-keep-an-x25519-key-that-cannot-be-exported.md)).

## Open questions

None.
