/// The list of devices as this phone took it, which is what it trusts
/// (specs/remote-devices §5.3), and following it.
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:garam_remote/garam_remote.dart';

import 'phone_keys.dart';
import 'relay.dart';

/// What an approval leaves on the phone: whose list it joined, which of
/// its devices this phone is, the entries it took, the leavings of the
/// browsers that left (specs/remote-devices §5.6) and whether garam's list
/// was found to have parted from this one.
typedef KeptList = ({
  String account,
  Hash own,
  List<Signed> entries,
  List<Signed> leavings,
  bool forked,
});

/// The first entry of a new list that garam was not heard to take, whose
/// keys are kept beside those in use, and the hash of the list it takes
/// the place of.
typedef Pending = ({String account, Signed entry, Hash? replaces});

/// What last began to change what is kept, or the keys that go with it.
Future<void> _last = Future.value();

/// Runs [change] after those that began before it, so that one that holds
/// an older answer never writes over a newer one's.
Future<T> inListTurn<T>(Future<T> Function() change) {
  final done = _last.then((_) => change());
  _last = done.then((_) {}, onError: (Object _) {});
  return done;
}

/// Deletes the keys and the list: at a sign-out the person asked for, at
/// the account's deletion and on the first run after an install. A session
/// that ran out keeps both.
Future<void> forgetList(ListStore store, Future<void> Function() destroyKeys) =>
    inListTurn(() async {
      try {
        await destroyKeys();
      } finally {
        await store.clear();
      }
    });

abstract interface class ListStore {
  /// Null where this phone is in no list.
  Future<KeptList?> read();
  Future<void> write(KeptList list);

  Future<Pending?> pending();

  /// Null drops it.
  Future<void> keepPending(Pending? pending);

  /// Deletes the list and with it [confirmed] and [pending].
  Future<void> clear();

  /// The account garam last named in the session that lasts, or null where
  /// none was read in it. A kept list of another account is not shown.
  Future<String?> confirmed();
  Future<void> confirm(String account);

  /// A session began or ended.
  Future<void> unconfirm();
}

/// The wrong numbers typed on this phone. They are kept across approvals,
/// restarts and sign-outs, so none of those gives more guesses.
abstract interface class TriesStore {
  Future<Tries> read();
  Future<void> write(Tries tries);
}

class SecureTriesStore implements TriesStore {
  static const _key = 'number_tries';

  @override
  Future<Tries> read() async {
    final kept = await SecureListStore._storage.read(key: _key);
    return kept == null
        ? Tries()
        : Tries.read(jsonDecode(kept) as Map<String, Object?>);
  }

  @override
  Future<void> write(Tries tries) =>
      SecureListStore._storage.write(key: _key, value: jsonEncode(tries.json));
}

/// The Keychain or the Keystore's storage, so that nothing outside the
/// app sets what the phone trusts.
class SecureListStore implements ListStore {
  SecureListStore({this.directory = PhoneKeys.stateDirectory});

  /// Holds the app's state that no backup takes.
  final Future<Directory> Function() directory;

  /// The new list being begun is a file beside that directory, not in it,
  /// which forgetting the PCs empties. The storage's own values reach the
  /// disk only after it answers, and this one has to be there before
  /// garam is sent the list.
  Future<File> _pending() async =>
      File('${(await directory()).parent.path}/pending-list');

  static const _storage = FlutterSecureStorage(
    aOptions: AndroidOptions(resetOnError: false),
    iOptions: IOSOptions(
      accessibility: KeychainAccessibility.first_unlock_this_device,
    ),
  );
  static const _key = 'devices';
  static const _confirmed = 'confirmed';

  @override
  Future<KeptList?> read() async {
    final kept = await _storage.read(key: _key);
    if (kept == null) return null;
    final json = jsonDecode(kept) as Map<String, Object?>;
    return (
      account: json['account']! as String,
      own: Hash.read(json['own']),
      entries: (json['entries']! as List<Object?>).map(Signed.of).toList(),
      leavings: (json['leavings']! as List<Object?>).map(Signed.of).toList(),
      forked: json['forked']! as bool,
    );
  }

  @override
  Future<void> write(KeptList list) => _storage.write(
    key: _key,
    value: jsonEncode({
      'account': list.account,
      'own': list.own.text,
      'entries': [for (final entry in list.entries) entry.json],
      'leavings': [for (final leaving in list.leavings) leaving.json],
      'forked': list.forked,
    }),
  );

  @override
  Future<Pending?> pending() async {
    final file = await _pending();
    if (!await file.exists()) return null;
    final json = jsonDecode(await file.readAsString()) as Map<String, Object?>;
    final replaces = json['replaces'];
    return (
      account: json['account']! as String,
      entry: Signed.of(json['entry']),
      replaces: replaces == null ? null : Hash.read(replaces),
    );
  }

  /// A file is whole or is not there.
  @override
  Future<void> keepPending(Pending? pending) async {
    final file = await _pending();
    if (pending == null) {
      if (await file.exists()) await file.delete();
      return;
    }
    final half = File('${file.path}.half');
    await half.writeAsString(
      jsonEncode({
        'account': pending.account,
        'entry': pending.entry.json,
        'replaces': pending.replaces?.text,
      }),
      flush: true,
    );
    await half.rename(file.path);
  }

  @override
  Future<void> clear() async {
    await keepPending(null);
    await _storage.delete(key: _key);
    await unconfirm();
  }

  @override
  Future<String?> confirmed() => _storage.read(key: _confirmed);

  @override
  Future<void> confirm(String account) =>
      _storage.write(key: _confirmed, value: account);

  @override
  Future<void> unconfirm() => _storage.delete(key: _confirmed);
}

/// Where this phone's list stands against garam's.
enum Standing {
  latest,

  /// garam's ends earlier, or goes on by an entry that keeps no rule.
  behind,

  /// garam's holds another entry in the place of one that is here.
  forked,

  /// The person signed in is not whose list this is.
  otherAccount,

  /// The account has begun a list anew.
  otherList,

  /// The deployment has not turned remote devices on.
  off,
}

/// The list after following it: its devices, which this phone is and where
/// it stands.
typedef Followed = ({DeviceList list, Hash own, Standing standing});

class ListFollower {
  ListFollower({
    required this.relay,
    required this.store,
    required this.identity,
    required this.destroyKeys,
    required this.forgetPeers,
    this.settle,
    this.now = DateTime.now,
  });

  final Relay relay;
  final ListStore store;

  /// The identity key this phone made for [account].
  final Future<SigningKey> Function(String account) identity;

  /// Destroys the keys made for [account].
  final Future<void> Function(String account) destroyKeys;

  /// Deletes what was kept of each PC.
  final Future<void> Function() forgetPeers;

  /// Takes up a new list this phone began, where garam turns out to hold
  /// it.
  final Future<void> Function()? settle;
  final DateTime Function() now;

  /// Takes what was added to the list since, and tells garam which device
  /// this session is unless the two have parted. Null where this phone is
  /// in no list: it never was, or the list removed it, and then its keys
  /// and the list are deleted. It fails where garam cannot be reached or
  /// answers out of form, and what was kept stays.
  Future<Followed?> follow() => inListTurn(_follow);

  /// The kept list as it was last taken, without garam: null where the
  /// phone is in none. Its standing is [Standing.otherAccount] where garam
  /// has not named its account in this session.
  Future<Followed?> held() => inListTurn(() async {
    final kept = await store.read();
    if (kept == null) return null;
    final list = DeviceList.read(kept.account, kept.entries, kept.leavings);
    if (list.device(kept.own) == null) return null;
    return (
      list: list,
      own: kept.own,
      standing: await store.confirmed() != kept.account
          ? Standing.otherAccount
          : kept.forked
          ? Standing.forked
          : Standing.latest,
    );
  });

  Future<Followed?> _follow() async {
    try {
      await settle?.call();
    } on Exception catch (error) {
      debugPrint('new list not settled: ${error.runtimeType}');
    }
    final kept = await store.read();
    if (kept == null) return null;
    final list = DeviceList.read(kept.account, kept.entries, kept.leavings);
    // A removal that was kept and not yet acted on.
    if (list.device(kept.own) == null) return _removed(kept.account);
    Followed held(Standing standing) =>
        (list: list, own: kept.own, standing: standing);

    final state = await relay.state();
    if (state == null) return held(Standing.off);
    if (await store.confirmed() != state.account) {
      await store.confirm(state.account);
    }
    if (state.account != kept.account) return held(Standing.otherAccount);
    if (state.listId != list.id) return held(Standing.otherList);
    if (kept.forked) return held(Standing.forked);

    final sequence = list.sequence;
    var standing = Standing.latest;
    var whole = false;
    try {
      standing = await _take(list, state);
      for (final leaving in await relay.leavings()) {
        try {
          list.leave(leaving);
        } on Refusal catch (refusal) {
          debugPrint('leaving refused: ${refusal.reason}');
        }
      }
      whole = true;
    } finally {
      // What held is kept also where something after it did not: a
      // removal counts from its entry on.
      final forked = standing == Standing.forked;
      if (forked ||
          list.sequence > sequence ||
          list.leavings.length != kept.leavings.length) {
        await store.write((
          account: kept.account,
          own: kept.own,
          entries: list.entries,
          leavings: list.leavings,
          forked: forked,
        ));
      }
      if (!whole && list.device(kept.own) == null) {
        await _removed(kept.account);
      }
    }
    if (list.device(kept.own) == null) return _removed(kept.account);
    if (standing == Standing.forked) return held(standing);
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
    return held(standing);
  }

  /// The keys first: a list left over is read again and ends here.
  Future<Null> _removed(String account) async {
    await destroyKeys(account);
    await forgetPeers();
    await store.clear();
  }

  /// Takes into [list] what garam has after it.
  Future<Standing> _take(DeviceList list, RelayState state) async {
    final hash = state.listHash!;
    if (hash == list.newest && state.sequence == list.sequence) {
      return Standing.latest;
    }
    if (!list.has(hash)) {
      for (final entry in await relay.entries(list.id, after: list.sequence)) {
        try {
          list.take(entry);
        } on Refusal catch (refusal) {
          debugPrint('entry refused: ${refusal.reason}');
          return switch (refusal) {
            Refusal.fork => Standing.forked,
            Refusal.previous => _judge(list),
            _ => Standing.behind,
          };
        }
      }
      if (list.has(hash)) return Standing.latest;
    }
    return _judge(list);
  }

  /// Reads garam's whole list where it does not go on from [list]: it may
  /// have parted from it or end earlier.
  Future<Standing> _judge(DeviceList list) async {
    final newest = list.entries.last.document;
    var older = true;
    for (final entry in await relay.entries(list.id, after: 0)) {
      if (listEquals(entry.document, newest)) older = false;
      if (list.entries.any((e) => listEquals(e.document, entry.document))) {
        continue;
      }
      try {
        DeviceList.read(list.account, list.entries, list.leavings).take(entry);
      } on Refusal catch (refusal) {
        return refusal == Refusal.fork ? Standing.forked : Standing.behind;
      }
      // It goes on from the last entry and was not given as such, so
      // garam's answers do not agree.
      return Standing.behind;
    }
    return older ? Standing.behind : Standing.latest;
  }
}

/// Whether [entry], which was given to garam, is in the list, or null where
/// that cannot be read. An answer may be lost, so this decides and not the
/// answer to giving it (as the desktop's `give` does).
Future<bool?> landed(
  Future<Followed?> Function() follow,
  ListStore store,
  Signed entry,
) async {
  bool holds(DeviceList list) =>
      list.entries.any((e) => listEquals(e.document, entry.document));
  Followed? followed;
  try {
    followed = await follow();
  } on Exception catch (error) {
    debugPrint('list not taken: ${error.runtimeType}');
  }
  if (followed != null && holds(followed.list)) return true;
  if (followed?.standing == Standing.latest) return false;
  // What following kept before it failed.
  final kept = await store.read();
  if (kept == null) return null;
  final list = DeviceList.read(kept.account, kept.entries, kept.leavings);
  return holds(list) ? true : null;
}
