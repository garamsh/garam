import 'dart:typed_data';

import 'boringssl.dart' show isP256Point, x25519Bytes;
import 'codec.dart';
import 'device.dart';
import 'document.dart';
import 'keys.dart';
import 'refusal.dart';

/// How long a receiving key is given out, and how long its private half
/// is kept after a newer one was.
const keyLasts = Duration(days: 7);
const keyKept = Duration(days: 8);

/// Whether this package seals and opens by the suite of a number. It
/// has suite 1 alone: suite 2 is a browser's (ADR-0468).
bool opensSuite(int suite) => suite == 1;

/// One public key others seal to. Its [number] names it for good.
final class ReceivingKey {
  ReceivingKey({
    required this.key,
    required this.number,
    required List<int> suites,
  }) : suites = List.unmodifiable(suites);

  ReceivingKey._read(Members members)
    : key = members.bytes('key'),
      number = members.integer('number'),
      suites = members.list('suites', readInteger);

  final Uint8List key;
  final int number;
  final List<int> suites;

  Json get json => {'key': toBase64(key), 'number': number, 'suites': suites};
}

/// What a device says of its receiving keys.
final class KeyDocument {
  KeyDocument({
    required this.account,
    required this.at,
    required this.device,
    required List<ReceivingKey> keys,
    required this.sequence,
  }) : keys = List.unmodifiable(keys);

  KeyDocument._read(Members members)
    : account = members.text('account'),
      at = members.integer('at'),
      device = members.hash('device'),
      keys = members.list(
        'keys',
        (key) => Members.all(key, ReceivingKey._read),
      ),
      sequence = members.integer('sequence') {
    members.version();
  }

  /// Checks that [signed] is [device]'s, and answers what it says.
  factory KeyDocument.read(Signed signed, String account, Device device) {
    final document = decode(signed.document, KeyDocument._read);
    if (!signed.isBy(device.identityKey, Purpose.keys)) {
      throw Refusal.signature;
    }
    if (document.account != account) throw Refusal.account;
    final suites = [for (final key in document.keys) ...key.suites];
    final numbers = {for (final key in document.keys) key.number};
    if (document.device != device.id ||
        document.sequence < 1 ||
        document.keys.length > 4 ||
        numbers.length != document.keys.length ||
        suites.toSet().length != suites.length ||
        !suites.toSet().containsAll(device.suites) ||
        document.keys.any((key) => !key._holds)) {
      throw Refusal.device;
    }
    return document;
  }

  /// What [next] says, where it may take the place of [held], the last one
  /// taken of [device]. The same document again is no change.
  factory KeyDocument.next(
    Signed held,
    Signed next,
    String account,
    Device device,
  ) {
    final last = KeyDocument.read(held, account, device);
    final document = KeyDocument.read(next, account, device);
    if (document.sequence < last.sequence) throw Refusal.sequenceLow;
    if (document.sequence == last.sequence &&
        !sameBytes(held.document, next.document)) {
      throw Refusal.sequenceSame;
    }
    if (!document._goesOnFrom(last)) throw Refusal.device;
    return document;
  }

  final String account;
  final int at;
  final Hash device;
  final List<ReceivingKey> keys;
  final int sequence;

  Future<Signed> sign(SigningKey identity) => Signed.sign(Purpose.keys, {
    'account': account,
    'at': at,
    'device': device.text,
    'keys': [for (final key in keys) key.json],
    'sequence': sequence,
    'v': version,
  }, identity);

  /// The key that takes [suite], or null.
  ReceivingKey? keyFor(int suite) =>
      keys.where((key) => key.suites.contains(suite)).firstOrNull;

  /// The suite and the key to seal to [device] with: the first suite the
  /// device wants that is known here.
  ({int suite, ReceivingKey key}) choose(Device device) {
    for (final suite in device.suites) {
      if (!opensSuite(suite)) continue;
      if (keyFor(suite) case final key?) return (suite: suite, key: key);
    }
    throw Refusal.suite;
  }

  /// Whether each key is one of [last] under its number, or has a number
  /// higher than all of last.
  bool _goesOnFrom(KeyDocument last) {
    final before = {for (final key in last.keys) key.number: key.key};
    final highest = before.keys.fold(0, (a, b) => a > b ? a : b);
    return keys.every(
      (key) => switch (before[key.number]) {
        final held? => sameBytes(held, key.key),
        null => key.number > highest,
      },
    );
  }
}

extension on ReceivingKey {
  bool get _holds => number >= 1 && suites.isNotEmpty && suites.every(_isKeyOf);

  /// A key of a suite that is not known may be anything.
  bool _isKeyOf(int suite) => switch (suite) {
    1 => key.length == x25519Bytes,
    2 => isP256Point(key),
    _ => true,
  };
}
