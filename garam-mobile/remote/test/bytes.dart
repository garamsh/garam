import 'dart:typed_data';

import 'package:garam_remote/garam_remote.dart';

Uint8List fromHex(String text) => Uint8List.fromList([
  for (var i = 0; i < text.length; i += 2)
    int.parse(text.substring(i, i + 2), radix: 16),
]);

String toHex(List<int> bytes) =>
    bytes.map((byte) => byte.toRadixString(16).padLeft(2, '0')).join();

/// [bytes] with one bit of the byte at [at] turned.
Uint8List turned(Uint8List bytes, int at) =>
    Uint8List.fromList(bytes)..[at] ^= 1;

/// The key of a pair, as an app that reads it for each use holds it.
AgreementKey keyOf(Uint8List publicKey, Uint8List privateKey) =>
    ReadAgreementKey(publicKey, () async => Uint8List.fromList(privateKey));
