/// The list of devices as this phone took it, which is what it trusts
/// (specs/remote-devices §5.3), and following it.
library;

import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:garam_remote/garam_remote.dart';

import 'relay.dart';

/// What an approval leaves on the phone: whose list it joined, which of
/// its devices this phone is and the entries it took.
typedef KeptList = ({String account, Hash own, List<Signed> entries});

abstract interface class ListStore {
  /// Null where this phone is in no list.
  Future<KeptList?> read();
  Future<void> write(KeptList list);
  Future<void> clear();
}

/// The Keychain or the Keystore's storage, so that nothing outside the
/// app sets what the phone trusts.
class SecureListStore implements ListStore {
  static const _storage = FlutterSecureStorage(
    aOptions: AndroidOptions(resetOnError: false),
    iOptions: IOSOptions(
      accessibility: KeychainAccessibility.first_unlock_this_device,
    ),
  );
  static const _key = 'devices';

  @override
  Future<KeptList?> read() async {
    final kept = await _storage.read(key: _key);
    if (kept == null) return null;
    final json = jsonDecode(kept) as Map<String, Object?>;
    return (
      account: json['account']! as String,
      own: Hash.read(json['own']),
      entries: (json['entries']! as List<Object?>).map(Signed.of).toList(),
    );
  }

  @override
  Future<void> write(KeptList list) => _storage.write(
    key: _key,
    value: jsonEncode({
      'account': list.account,
      'own': list.own.text,
      'entries': [for (final entry in list.entries) entry.json],
    }),
  );

  @override
  Future<void> clear() => _storage.delete(key: _key);
}

/// The list after following it: its devices, and which this phone is.
typedef Followed = ({DeviceList list, Hash own});

class ListFollower {
  ListFollower({
    required this.relay,
    required this.store,
    required this.identity,
    required this.destroyKeys,
    this.now = DateTime.now,
  });

  final Relay relay;
  final ListStore store;

  /// The identity key this phone made for [account].
  final Future<SigningKey> Function(String account) identity;

  /// Destroys the keys made for [account].
  final Future<void> Function(String account) destroyKeys;
  final DateTime Function() now;

  /// Takes what was added to the list since, and tells garam which device
  /// this session is. Null where this phone is in no list: it never was,
  /// or the list removed it, and then its keys and the list are deleted.
  /// What is kept is answered where garam cannot be asked about it.
  Future<Followed?> follow() async {
    final kept = await store.read();
    if (kept == null) return null;
    final list = DeviceList.read(kept.account, kept.entries);
    final held = (list: list, own: kept.own);

    final state = await relay.state();
    // Another account's list, or one begun anew, changes nothing here.
    if (state == null ||
        state.account != kept.account ||
        state.listId != list.id.text) {
      return held;
    }
    final taken = list.sequence;
    if (state.sequence > taken) {
      for (final entry in await relay.entries(list.id.text, after: taken)) {
        try {
          list.take(entry);
        } on Refusal catch (refusal) {
          // The rest of the chain goes on from the refused entry.
          debugPrint('entry refused: ${refusal.reason}');
          break;
        }
      }
    }
    if (list.device(kept.own) == null) {
      // The keys first: a list left over is read again and ends here.
      await destroyKeys(kept.account);
      await store.clear();
      return null;
    }
    if (list.sequence > taken) {
      await store.write((
        account: kept.account,
        own: kept.own,
        entries: list.entries,
      ));
    }
    await relay.claim(
      kept.own,
      await signClaim(
        account: kept.account,
        at: now().millisecondsSinceEpoch,
        device: kept.own,
        session: state.session,
        identity: await identity(kept.account),
      ),
    );
    return held;
  }
}
