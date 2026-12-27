import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/dpop.dart';

void main() {
  /// A DER signature of the two numbers as written.
  Uint8List der(List<int> r, List<int> s) => Uint8List.fromList([
    0x30,
    r.length + s.length + 4,
    2,
    r.length,
    ...r,
    2,
    s.length,
    ...s,
  ]);

  test('a signature is written as two numbers of 32 bytes', () {
    final high = [0, 0x80, ...List.filled(31, 7)];

    final joined = joseSignature(der(high, [5]));

    expect(joined, hasLength(64));
    expect(joined.sublist(0, 32), high.sublist(1));
    expect(joined.sublist(32), [...List.filled(31, 0), 5]);
  });

  test('what is not a P-256 signature is refused', () {
    expect(
      () => joseSignature(Uint8List.fromList([0x30, 0])),
      throwsFormatException,
    );
    expect(
      () => joseSignature(der(List.filled(33, 1), [1])),
      throwsFormatException,
    );
  });

  // The server computes the same from the proof's key (AppNonce in
  // garam-server); the value was computed apart from this code.
  test('the nonce names the provider and the key', () {
    final point = Uint8List.fromList([
      4,
      ...List.filled(32, 1),
      ...List.filled(32, 2),
    ]);

    expect(
      appNonce('google', point),
      'NKlzDqR7PrbG2qXv6BrtaLPovheKunS-2liQhCc1gHQ',
    );
  });
}
