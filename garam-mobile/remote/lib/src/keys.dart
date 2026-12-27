/// The private keys of this device, as the app hands them in. Neither
/// port gives the key itself, so that one the system holds can serve
/// where it never leaves it (ADR-0461).
library;

import 'dart:typed_data';

import 'boringssl.dart' as ssl;

/// The identity key of this device, a P-256 key that the system holds.
abstract interface class SigningKey {
  /// The uncompressed point, 65 bytes that begin with 0x04.
  Uint8List get publicKey;

  /// The ECDSA signature over the SHA-256 of [message], in DER as
  /// Security.framework and Android Keystore give it.
  Future<Uint8List> sign(Uint8List message);
}

/// A receiving key of this device, an X25519 key.
abstract interface class AgreementKey {
  /// 32 bytes.
  Uint8List get publicKey;

  /// What the key and the public key [peer] agree on, 32 bytes, or null
  /// where [peer] is no such key.
  Future<Uint8List?> agree(Uint8List peer);
}

/// An [AgreementKey] whose private half is read for each use and wiped
/// after it, for a system that agrees with no X25519 key itself: the
/// iPhone, and Android before 13.
final class ReadAgreementKey implements AgreementKey {
  /// [read] answers the 32 private bytes in a list of its own, which is
  /// wiped.
  ReadAgreementKey(this.publicKey, this._read);

  @override
  final Uint8List publicKey;

  final Future<Uint8List> Function() _read;

  @override
  Future<Uint8List?> agree(Uint8List peer) async {
    final private = await _read();
    try {
      return ssl.x25519(private, peer);
    } finally {
      private.wipe();
    }
  }
}

/// A new receiving key, for the app to store at once. It then wipes
/// [privateKey] with [WipeBytes.wipe].
final class NewAgreementKey {
  NewAgreementKey._(this.publicKey, this.privateKey);

  final Uint8List publicKey, privateKey;

  /// Without the bytes, so that no log or report has them.
  @override
  String toString() => 'NewAgreementKey';
}

NewAgreementKey newAgreementKey() {
  final (:publicKey, :privateKey) = ssl.newX25519();
  return NewAgreementKey._(publicKey, privateKey);
}

/// The signature of [key] over [message] as the format has it: two
/// numbers of 32 bytes, one after the other.
Future<Uint8List> signatureOf(SigningKey key, Uint8List message) async {
  final numbers = ssl.p256Signature(await key.sign(message));
  if (numbers == null) {
    throw const FormatException('the key gave no P-256 signature in DER');
  }
  return numbers;
}

/// Whether what [key] signs is verified by its public key.
Future<bool> provesItself(SigningKey key, Uint8List message) async =>
    ssl.verifyP256(key.publicKey, message, await signatureOf(key, message));

extension WipeBytes on Uint8List {
  /// Overwrites these bytes with zeros. A copy the runtime made as it
  /// moved them is out of reach.
  void wipe() => fillRange(0, length, 0);
}
