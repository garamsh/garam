/// The private keys this phone has as one of the account's devices
/// (specs/remote-devices §4.1), in the places of its system (ADR-0461
/// decision 7, ADR-0470): PhoneKeys.swift and PhoneKeys.kt.
library;

import 'dart:io';

import 'package:flutter/services.dart';
import 'package:garam_remote/garam_remote.dart';

/// Why a key did not serve.
enum KeyRefusal {
  /// The person closed the system's prompt.
  cancelled,

  /// The phone has no screen lock, without which it keeps no approval
  /// key.
  noLock,

  /// The phone is locked. The key serves again once it is unlocked, so
  /// nothing that waits for it is given up.
  locked,

  /// The account has no such key here: it was never made, was destroyed
  /// or was given up by the system with the screen lock. The phone is
  /// approved anew.
  gone,
}

final class KeyRefused implements Exception {
  const KeyRefused(this.why);

  final KeyRefusal why;

  @override
  String toString() => 'KeyRefused(${why.name})';
}

/// The keys of [account] on this phone. Another account's are not read.
class PhoneKeys {
  const PhoneKeys(
    this.account, {
    this.newKey = newAgreementKey,
    this.next = false,
  });

  final String account;

  /// The keys made for a new list, which are kept beside those in use
  /// until garam has it. Nobody owns them until [adopt].
  final bool next;

  Map<String, Object?> get _slot => next ? {'next': true} : const {};

  /// Makes a receiving key that is handed over to be stored.
  final NewAgreementKey Function() newKey;

  static const channel = MethodChannel('sh.garam.mobile/device-keys');

  /// What last began to change the keys. Changes take turns, so that two
  /// never leave the parts of each.
  static Future<void> _last = Future.value();

  static Future<T> _inTurn<T>(Future<T> Function() change) {
    final done = _last.then((_) => change());
    _last = done.then((_) {}, onError: (Object _) {});
    return done;
  }

  /// Destroys what keys there were and makes all three anew, the
  /// receiving key under number 1: a device that is approved again has
  /// new keys, and an iPhone's keychain keeps those of an app that was
  /// removed.
  Future<void> begin() => _inTurn(() async {
    if (next) {
      await _call<void>('discardNext');
      try {
        await _call<void>('beginNext');
        await _make(1);
      } on Object {
        await _call<void>('discardNext');
        rethrow;
      }
      return;
    }
    await _call<void>('destroy');
    try {
      await _call<void>('begin');
      await _make(1);
      // Last, so that keys half made are nobody's.
      await _call<void>('own', {'account': account});
    } on Object {
      await _call<void>('destroy');
      rethrow;
    }
  });

  Future<SigningKey> identity() async =>
      _HeldSigningKey(await _public('identity'), 'identity', '', _slot);

  /// The key that signs list entries and send approvals. The system
  /// asks for the person at each signature and shows [reason].
  Future<SigningKey> approval(String reason) async =>
      _HeldSigningKey(await _public('approval'), 'approval', reason, _slot);

  Future<AgreementKey> receiving(int number) async {
    await _mine();
    final found = await _call<Map<Object?, Object?>>('receiving', {
      'number': number,
      ..._slot,
    });
    if (found == null) {
      throw const KeyRefused(KeyRefusal.gone);
    }
    final public = found['public']! as Uint8List;
    // Where this key is, and not what the system could do by now.
    if (found['held']! as bool) {
      return _HeldAgreementKey(public, number);
    }
    return ReadAgreementKey(
      public,
      () => _secret('receivingPrivate', {'number': number}),
    );
  }

  /// Makes the receiving key [number], which must be a new one.
  Future<void> addReceiving(int number) => _inTurn(() async {
    await _mine();
    await _make(number);
  });

  Future<void> removeReceiving(int number) => _inTurn(() async {
    await _mine();
    await _call<void>('removeReceiving', {'number': number});
  });

  Future<void> destroy() => _inTurn(() => _call<void>('destroy'));

  /// Puts the keys of the new list in the place of those in use, where
  /// [identity] is theirs, and destroys those. Asked again, it changes
  /// nothing more.
  Future<void> adopt(Uint8List identity) => _inTurn(
    () => _call<void>('adopt', {'account': account, 'identity': identity}),
  );

  /// Destroys the keys of the new list and no others.
  Future<void> discard() => _inTurn(() => _call<void>('discardNext'));

  /// The directory of the app for what no backup takes, beside the keys.
  static Future<Directory> stateDirectory() async =>
      Directory((await _call<String>('stateDirectory'))!);

  /// The system makes the key and keeps it where it can agree with it,
  /// and otherwise it is made here and handed over to be stored.
  Future<void> _make(int number) async {
    final at = {'number': number, ..._slot};
    if ((await _call<bool>('makeReceiving', at))!) return;
    final made = newKey();
    try {
      await _call<void>('keepReceiving', {
        ...at,
        'public': made.publicKey,
        'private': made.privateKey,
      });
    } finally {
      made.privateKey.wipe();
    }
  }

  Future<void> _mine() async {
    if (next) return;
    if (await _call<String>('owner') != account) {
      throw const KeyRefused(KeyRefusal.gone);
    }
  }

  Future<Uint8List> _public(String key) async {
    await _mine();
    final point = await _call<Uint8List>('publicKey', {'key': key, ..._slot});
    if (point == null) {
      throw const KeyRefused(KeyRefusal.gone);
    }
    return point;
  }
}

/// A secret the system answers, as bytes that can be wiped. What a
/// channel hands over cannot be written, so the message's own are left
/// to be collected.
Future<Uint8List> _secret(
  String method,
  Map<String, Object?> arguments,
) async => Uint8List.fromList((await _call<Uint8List>(method, arguments))!);

Future<T?> _call<T>(String method, [Map<String, Object?>? arguments]) async {
  try {
    return await PhoneKeys.channel.invokeMethod<T>(method, arguments);
  } on PlatformException catch (error) {
    throw switch (error.code) {
      'cancelled' => const KeyRefused(KeyRefusal.cancelled),
      'no-lock' => const KeyRefused(KeyRefusal.noLock),
      'locked' => const KeyRefused(KeyRefusal.locked),
      'gone' => const KeyRefused(KeyRefusal.gone),
      _ => error,
    };
  }
}

final class _HeldSigningKey implements SigningKey {
  _HeldSigningKey(this.publicKey, this._key, this._reason, this._slot);

  @override
  final Uint8List publicKey;

  final String _key, _reason;
  final Map<String, Object?> _slot;

  @override
  Future<Uint8List> sign(Uint8List message) async => (await _call<Uint8List>(
    'sign',
    {'key': _key, 'message': message, 'reason': _reason, ..._slot},
  ))!;
}

/// A receiving key that never leaves the system (Android from 13).
final class _HeldAgreementKey implements AgreementKey {
  _HeldAgreementKey(this.publicKey, this._number);

  @override
  final Uint8List publicKey;

  final int _number;

  /// Null only for a [peer] that is no key to agree with. A key that
  /// does not serve throws, so that what it was to open is kept.
  @override
  Future<Uint8List?> agree(Uint8List peer) async {
    // A key made for this question agrees with any peer the system's can.
    final any = newAgreementKey();
    final probe = await ReadAgreementKey(
      any.publicKey,
      () async => any.privateKey,
    ).agree(peer);
    if (probe == null) return null;
    probe.wipe();
    return _secret('agree', {'number': _number, 'peer': peer});
  }
}
