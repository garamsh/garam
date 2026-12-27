import 'dart:convert';
import 'dart:typed_data';

import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/boringssl.dart';
import 'package:garam_remote/src/keys.dart' show signatureOf;
import 'package:test/test.dart';

import 'bytes.dart';

/// A P-256 key and its signatures, made with Go's crypto/ecdsa.
const _point =
    '04b386f81e1ea11859d70eb5400611ceb89f6243a15fd365d38d90d9b6dc4849a5'
    'dec1966dd4992bf1c7ae9b72185f47850d35b1145322969c78ce548ede85cb9a';
const _message = "what an owner's device says";

/// Both numbers have their highest bit set, so DER puts a zero first.
const _full =
    '3046022100a5fe302c9cd67b9285dc452859615117b5b4c2d4134b8cd8582edf21'
    'dddaac5d0221008687f27a01b0b291309833dd7cde788d3ec19acfab264b7ac436'
    '9019e37be16b';

/// The first number has 31 bytes.
const _short =
    '3044021f7e32564d78f6d5dc2f0733a0b0be61af5eca78b908efc7c8b45b3f377d'
    'd52d0221009a0266e928e5997ea52376f057fb439247e1e819f8ae9975a86d2398'
    '5a674d2f';

final class _Signs implements SigningKey {
  _Signs(this.answer);

  final String answer;

  @override
  Uint8List get publicKey => fromHex(_point);

  @override
  Future<Uint8List> sign(Uint8List message) async => fromHex(answer);
}

void main() {
  final point = fromHex(_point);
  final message = utf8.encode(_message);

  test('a signature in DER is two numbers of 32 bytes', () async {
    for (final der in [_full, _short]) {
      final signature = await signatureOf(_Signs(der), message);
      expect(signature, hasLength(64));
      expect(verifyP256(point, message, signature), isTrue);
    }
    final short = await signatureOf(_Signs(_short), message);
    expect(toHex(short), startsWith('007e32564d'));
  });

  test('what is no signature in DER is refused', () async {
    final wrong = {
      'nothing': '',
      'raw': _full.substring(10),
      'more after it': '${_full}00',
      'cut': _full.substring(0, _full.length - 2),
      // The first number of _short with a zero that DER does not have.
      'a needless zero':
          '304502'
          '20'
          '00${_short.substring(8)}',
      'a number of 33 bytes': '302602210100${'00' * 31}020101',
    };
    for (final MapEntry(key: name, value: der) in wrong.entries) {
      await expectLater(
        signatureOf(_Signs(der), message),
        throwsFormatException,
        reason: name,
      );
    }
  });

  test('another key, message or signature does not hold', () async {
    final signature = await signatureOf(_Signs(_full), message);
    expect(verifyP256(point, message, signature), isTrue, reason: 'control');
    expect(verifyP256(point, turned(message, 0), signature), isFalse);
    expect(verifyP256(point, message, turned(signature, 0)), isFalse);
    expect(verifyP256(point, message, turned(signature, 63)), isFalse);
    expect(verifyP256(point, message, signature.sublist(0, 63)), isFalse);
    expect(verifyP256(point, message, fromHex(_full)), isFalse, reason: 'DER');
    expect(verifyP256(point, message, Uint8List(64)), isFalse);
  });

  test('a point is uncompressed and on the curve', () {
    expect(isP256Point(point), isTrue, reason: 'control');
    final compressed = Uint8List.fromList([
      2 + (point.last & 1),
      ...point.sublist(1, 33),
    ]);
    final wrong = {
      'off the curve': turned(point, 64),
      'compressed': compressed,
      'short': point.sublist(0, 64),
      'long': Uint8List.fromList([...point, 0]),
      'hybrid': Uint8List.fromList(point)..[0] = 6 + (point.last & 1),
      'nothing': Uint8List(0),
      'infinity': Uint8List(1),
      'zeros': Uint8List(65)..[0] = 4,
    };
    for (final MapEntry(key: name, value: other) in wrong.entries) {
      expect(isP256Point(other), isFalse, reason: name);
      expect(verifyP256(other, message, Uint8List(64)), isFalse, reason: name);
    }
  });

  test('a key that is read for each use is wiped after it', () async {
    final mine = newAgreementKey(), other = newAgreementKey();
    expect(x25519Public(mine.privateKey), mine.publicKey);
    final given = <Uint8List>[];
    final key = ReadAgreementKey(mine.publicKey, () async {
      given.add(Uint8List.fromList(mine.privateKey));
      return given.last;
    });

    final agreed = await key.agree(other.publicKey);
    expect(agreed, x25519(other.privateKey, mine.publicKey));
    expect(await key.agree(Uint8List(31)), isNull);
    expect(await key.agree(Uint8List(32)), isNull, reason: 'only zeros');
    expect(given, hasLength(3));
    expect(given, everyElement(everyElement(0)));

    final broken = ReadAgreementKey(
      mine.publicKey,
      () async => given.last = Uint8List(31)..fillRange(0, 31, 7),
    );
    await expectLater(broken.agree(other.publicKey), throwsArgumentError);
    expect(given.last, everyElement(0), reason: 'also where it failed');
  });

  test('a new key does not say its bytes', () {
    final key = newAgreementKey();
    expect('$key', 'NewAgreementKey');
    key.privateKey.wipe();
    expect(key.privateKey, everyElement(0));
  });

  test('wipe leaves zeros', () {
    final bytes = fromHex('0102ff')..wipe();
    expect(bytes, [0, 0, 0]);
  });
}
