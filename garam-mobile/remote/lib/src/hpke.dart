/// HPKE (RFC 9180) as the envelopes use it and no further: the base mode,
/// DHKEM(X25519, HKDF-SHA256), HKDF-SHA256 and the AEADs of the two
/// suites, one message for each encapsulated key. The curve, the hash and
/// the AEAD are BoringSSL's; this file holds the order the RFC gives them.
/// It goes once the binding opens BoringSSL's own HPKE (ADR-0461).
library;

import 'dart:convert';
import 'dart:typed_data';

import 'boringssl.dart';
import 'keys.dart';

/// What the sender of a message gives with it: the public half of a key
/// of its own that is used once.
typedef Sealed = ({Uint8List enc, Uint8List ciphertext});

const _kemX25519 = 0x0020;
const _kdfSha256 = 0x0001;
const _modeBase = 0;

final _none = Uint8List(0);

/// Seals [plaintext] to the X25519 key [recipient], or answers null where
/// that is no such key.
Sealed? sealHpke(
  Aead aead, {
  required Uint8List recipient,
  required Uint8List info,
  required Uint8List aad,
  required Uint8List plaintext,
}) {
  final once = newX25519();
  try {
    return sealHpkeWith(
      once.privateKey,
      aead,
      recipient: recipient,
      info: info,
      aad: aad,
      plaintext: plaintext,
    );
  } finally {
    once.privateKey.wipe();
  }
}

/// [sealHpke] with the key that is to be used once, which the test
/// vectors name. Used twice, it gives away what both messages say.
Sealed? sealHpkeWith(
  Uint8List once,
  Aead aead, {
  required Uint8List recipient,
  required Uint8List info,
  required Uint8List aad,
  required Uint8List plaintext,
}) {
  final enc = x25519Public(once);
  final agreed = x25519(once, recipient);
  if (agreed == null) return null;
  final keys = HpkeKeys.of(
    aead,
    agreed: agreed,
    enc: enc,
    recipient: recipient,
    info: info,
  );
  try {
    return (
      enc: enc,
      ciphertext: aeadSeal(aead, keys.key, keys.nonce, aad, plaintext),
    );
  } finally {
    agreed.wipe();
    keys.wipe();
  }
}

/// What [ciphertext] says to the holder of [recipient], or null where it
/// was not sealed so.
Future<Uint8List?> openHpke(
  Aead aead, {
  required AgreementKey recipient,
  required Uint8List enc,
  required Uint8List info,
  required Uint8List aad,
  required Uint8List ciphertext,
}) async {
  if (enc.length != x25519Bytes) return null;
  final agreed = await recipient.agree(enc);
  // The RFC has the recipient refuse a result of zeros, which a key that
  // a system holds may give.
  if (agreed == null || agreed.length != x25519Bytes || agreed.isZero) {
    return null;
  }
  final keys = HpkeKeys.of(
    aead,
    agreed: agreed,
    enc: enc,
    recipient: recipient.publicKey,
    info: info,
  );
  try {
    return aeadOpen(aead, keys.key, keys.nonce, aad, ciphertext);
  } finally {
    agreed.wipe();
    keys.wipe();
  }
}

/// What the RFC derives for one message.
final class HpkeKeys {
  HpkeKeys._(this.shared, this.key, this.nonce);

  /// Derives them from what the two keys [agreed] on (RFC 9180, sections
  /// 4.1 and 5.1).
  factory HpkeKeys.of(
    Aead aead, {
    required Uint8List agreed,
    required Uint8List enc,
    required Uint8List recipient,
    required Uint8List info,
  }) {
    final kem = _Labels([...ascii.encode('KEM'), ..._two(_kemX25519)]);
    final prk = kem.extract(_none, 'eae_prk', agreed);
    final shared = kem.expand(
      prk,
      'shared_secret',
      _joined([enc, recipient]),
      sha256Bytes,
    );
    final suite = _Labels([
      ...ascii.encode('HPKE'),
      ..._two(_kemX25519),
      ..._two(_kdfSha256),
      ..._two(aead.id),
    ]);
    final context = _joined([
      const [_modeBase],
      suite.extract(_none, 'psk_id_hash', _none),
      suite.extract(_none, 'info_hash', info),
    ]);
    final secret = suite.extract(shared, 'secret', _none);
    final keys = HpkeKeys._(
      shared,
      suite.expand(secret, 'key', context, 32),
      // The nonce of the first message is the base nonce itself.
      suite.expand(secret, 'base_nonce', context, aeadNonceBytes),
    );
    prk.wipe();
    secret.wipe();
    return keys;
  }

  final Uint8List shared, key, nonce;

  void wipe() {
    shared.wipe();
    key.wipe();
    nonce.wipe();
  }
}

/// LabeledExtract and LabeledExpand of RFC 9180, section 4.
final class _Labels {
  _Labels(this._suite);

  static final _version = ascii.encode('HPKE-v1');

  final List<int> _suite;

  Uint8List extract(Uint8List salt, String label, Uint8List secret) {
    final labeled = _joined([_version, _suite, ascii.encode(label), secret]);
    final key = hkdfExtract(salt, labeled);
    labeled.wipe();
    return key;
  }

  Uint8List expand(Uint8List key, String label, Uint8List info, int length) =>
      hkdfExpand(
        key,
        _joined([_two(length), _version, _suite, ascii.encode(label), info]),
        length,
      );
}

/// A number in two bytes, the higher first.
List<int> _two(int number) => [number >> 8, number & 0xff];

Uint8List _joined(List<List<int>> parts) {
  final all = BytesBuilder(copy: false);
  parts.forEach(all.add);
  return all.takeBytes();
}

extension on Uint8List {
  /// It reads every byte whatever the first ones are.
  bool get isZero => fold(0, (all, byte) => all | byte) == 0;
}
