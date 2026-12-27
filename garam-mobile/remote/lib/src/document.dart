import 'dart:convert';
import 'dart:typed_data';

import 'boringssl.dart';
import 'codec.dart';
import 'keys.dart';
import 'refusal.dart';

/// What a signature or a hash is for, so that one made for one thing is
/// refused for every other.
enum Purpose {
  deviceId('device-id'),
  listEntry('list-entry'),
  keys('key-document'),
  offer('approval-offer'),
  commitment('approval-commit'),
  qrCode('approval-qr'),
  numbers('approval-numbers'),
  leaving('leaving'),
  session('session'),
  envelope('envelope'),
  seal('seal'),
  send('send-approval');

  const Purpose(this.label);

  final String label;

  /// What is signed or hashed over [data].
  Uint8List input(List<Uint8List> data) {
    final all = BytesBuilder(copy: false)
      ..add(ascii.encode('remote-devices/v1/$label'))
      ..addByte(0);
    data.forEach(all.add);
    return all.takeBytes();
  }

  Hash hash(List<Uint8List> data) => Hash.of(sha256(input(data)));
}

/// A document and its signature.
final class Signed {
  Signed(Uint8List document, Uint8List signature)
    : document = document.asUnmodifiableView(),
      signature = signature.asUnmodifiableView();

  Signed.read(Members members)
    : this(members.bytes('document'), members.bytes('signature'));

  static Signed of(Object? value) => Members.all(value, Signed.read);

  /// Writes [document] and signs it.
  static Future<Signed> sign(
    Purpose purpose,
    Json document,
    SigningKey key,
  ) async {
    final bytes = encode(document);
    if (bytes.length > maxDocument) throw Refusal.size;
    return Signed(bytes, await signatureOf(key, purpose.input([bytes])));
  }

  final Uint8List document, signature;

  Json get json => {
    'document': toBase64(document),
    'signature': toBase64(signature),
  };

  /// Whether the signature is that of the P-256 key at [point].
  bool isBy(Uint8List point, Purpose purpose) =>
      verifyP256(point, purpose.input([document]), signature);
}
