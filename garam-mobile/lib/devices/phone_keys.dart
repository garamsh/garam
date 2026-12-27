/// The private keys this phone has as one of the account's devices
/// (specs/remote-devices §4.1), in the places of its system (ADR-0461
/// decision 7): PhoneKeys.swift and PhoneKeys.kt.
library;

import 'package:flutter/services.dart';
import 'package:garam_remote/garam_remote.dart';

/// Why a key did not serve.
enum KeyRefusal {
  /// The person closed the system's prompt.
  cancelled,

  /// The phone has no screen lock, without which it keeps no approval
  /// key.
  noLock,

  /// The key is not there any more, or the system gave it up with the
  /// screen lock. The phone is approved anew.
  gone,
}

final class KeyRefused implements Exception {
  const KeyRefused(this.why);

  final KeyRefusal why;

  @override
  String toString() => 'KeyRefused(${why.name})';
}

class PhoneKeys {
  const PhoneKeys({this.newKey = newAgreementKey});

  /// Makes a receiving key that is handed over to be stored.
  final NewAgreementKey Function() newKey;

  static const channel = MethodChannel('sh.garam.mobile/device-keys');

  /// Destroys what keys there were and makes all three anew, the
  /// receiving key under number 1: a device that is approved again has
  /// new keys, and an iPhone's keychain keeps those of an app that was
  /// removed.
  Future<void> begin() async {
    await destroy();
    try {
      await _call<void>('begin');
      await addReceiving(1);
    } on Object {
      await destroy();
      rethrow;
    }
  }

  Future<SigningKey> identity() async =>
      _HeldSigningKey(await _public('identity'), 'identity', '');

  /// The key that signs list entries and send approvals. The system
  /// asks for the person at each signature and shows [reason].
  Future<SigningKey> approval(String reason) async =>
      _HeldSigningKey(await _public('approval'), 'approval', reason);

  Future<AgreementKey> receiving(int number) async {
    final public = await _call<Uint8List>('receivingPublic', {
      'number': number,
    });
    if (public == null) {
      throw const KeyRefused(KeyRefusal.gone);
    }
    if (await _call<bool>('holdsX25519') ?? false) {
      return _HeldAgreementKey(public, number);
    }
    return ReadAgreementKey(
      public,
      () async =>
          (await _call<Uint8List>('receivingPrivate', {'number': number}))!,
    );
  }

  /// Makes the receiving key [number]. Where the system agrees with no
  /// X25519 key it is made here and handed over to be stored.
  Future<void> addReceiving(int number) async {
    if (await _call<bool>('holdsX25519') ?? false) {
      await _call<void>('makeReceiving', {'number': number});
      return;
    }
    final made = newKey();
    try {
      await _call<void>('keepReceiving', {
        'number': number,
        'public': made.publicKey,
        'private': made.privateKey,
      });
    } finally {
      made.privateKey.wipe();
    }
  }

  Future<void> removeReceiving(int number) =>
      _call<void>('removeReceiving', {'number': number});

  Future<void> destroy() => _call<void>('destroy');

  Future<Uint8List> _public(String key) async {
    final point = await _call<Uint8List>('publicKey', {'key': key});
    if (point == null) {
      throw const KeyRefused(KeyRefusal.gone);
    }
    return point;
  }
}

Future<T?> _call<T>(String method, [Map<String, Object?>? arguments]) async {
  try {
    return await PhoneKeys.channel.invokeMethod<T>(method, arguments);
  } on PlatformException catch (error) {
    throw switch (error.code) {
      'cancelled' => const KeyRefused(KeyRefusal.cancelled),
      'no-lock' => const KeyRefused(KeyRefusal.noLock),
      'gone' => const KeyRefused(KeyRefusal.gone),
      _ => error,
    };
  }
}

final class _HeldSigningKey implements SigningKey {
  _HeldSigningKey(this.publicKey, this._key, this._reason);

  @override
  final Uint8List publicKey;

  final String _key, _reason;

  @override
  Future<Uint8List> sign(Uint8List message) async => (await _call<Uint8List>(
    'sign',
    {'key': _key, 'message': message, 'reason': _reason},
  ))!;
}

/// A receiving key that never leaves the system (Android from 13).
final class _HeldAgreementKey implements AgreementKey {
  _HeldAgreementKey(this.publicKey, this._number);

  @override
  final Uint8List publicKey;

  final int _number;

  @override
  Future<Uint8List?> agree(Uint8List peer) =>
      _call<Uint8List>('agree', {'number': _number, 'peer': peer});
}
