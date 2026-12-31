/// What joining a list asks of this phone's own system: its keys and a
/// clock that runs while it sleeps (specs/remote-devices §6).
library;

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:garam_remote/garam_remote.dart';

import 'joining.dart';
import 'phone_keys.dart';

class PhoneJoiningKeys implements JoiningKeys {
  const PhoneJoiningKeys();

  @override
  Future<NewKeys> make(String account) async {
    final keys = PhoneKeys(account);
    await keys.begin();
    return (
      identity: await keys.identity(),
      // Only a signature asks for the person, so there is no reason to
      // show.
      approval: (await keys.approval('')).publicKey,
      receiving: (await keys.receiving(1)).publicKey,
    );
  }

  @override
  Future<SigningKey> signer(String account, String reason) =>
      PhoneKeys(account).approval(reason);

  @override
  Future<Uint8List?> identity(String account) => _identity(PhoneKeys(account));

  @override
  Future<void> destroy(String account) => PhoneKeys(account).destroy();

  @override
  Future<NewKeys> makeNext(String account) async {
    final keys = PhoneKeys(account, next: true);
    await keys.begin();
    return (
      identity: await keys.identity(),
      approval: (await keys.approval('')).publicKey,
      receiving: (await keys.receiving(1)).publicKey,
    );
  }

  @override
  Future<SigningKey> nextSigner(String account, String reason) =>
      PhoneKeys(account, next: true).approval(reason);

  @override
  Future<void> adoptNext(String account, Uint8List identity) =>
      PhoneKeys(account).adopt(identity);

  @override
  Future<void> discardNext() => const PhoneKeys('', next: true).discard();

  @override
  Future<bool> holds(String account, Uint8List identity) async {
    final next = PhoneKeys(account, next: true);
    if (listEquals(await _identity(next), identity) && await _approves(next)) {
      return true;
    }
    return listEquals(await this.identity(account), identity);
  }

  @override
  Future<bool> approves(String account) => _approves(PhoneKeys(account));

  static Future<Uint8List?> _identity(PhoneKeys keys) async {
    try {
      return (await keys.identity()).publicKey;
    } on KeyRefused catch (refused) {
      if (refused.why != KeyRefusal.gone) rethrow;
      return null;
    }
  }

  static Future<bool> _approves(PhoneKeys keys) async {
    try {
      // Read and not signed with, so nobody is asked for.
      await keys.approval('');
      return true;
    } on KeyRefused catch (refused) {
      if (refused.why != KeyRefusal.gone) rethrow;
      return false;
    }
  }
}

const clockChannel = MethodChannel('sh.garam.mobile/clock');

/// The phone's two clocks now. The one since it started counts its sleep,
/// which Dart's own does not (MainActivity.kt, AppDelegate.swift).
Future<Moment> phoneMoment() async => Moment(
  wall: DateTime.now().millisecondsSinceEpoch,
  running: Duration(
    milliseconds: (await clockChannel.invokeMethod<int>('running'))!,
  ),
);
