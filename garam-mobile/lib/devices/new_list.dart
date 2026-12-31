/// A new list of devices in the place of the account's (ADR-0447 §1 item
/// 13, specs/remote-devices §5.8). Nothing this phone has is replaced
/// until garam holds the new list: its keys are made beside the ones in
/// use, and its first entry is kept until it is known whether garam took
/// it.
library;

import 'package:flutter/foundation.dart';
import 'package:garam_remote/garam_remote.dart';

import 'kept_list.dart';
import 'link_port.dart';
import 'relay.dart';

/// Where a new list that was being begun stands.
enum Begun {
  /// None is being begun, also where the keys of one were gone and it
  /// was dropped.
  none,

  /// garam holds it, and this phone's keys and list are its own.
  taken,

  /// garam was not heard to take it, so it is still kept.
  unknown,

  /// garam holds another list than this one and the one it replaces.
  moved,
}

class NewList {
  const NewList({
    required this.relay,
    required this.store,
    required this.holdsKeys,
    required this.adoptKeys,
    required this.discardKeys,
    required this.forgetPeers,
  });

  final Relay relay;
  final ListStore store;

  /// Whether the keys of the identity key given are still here.
  final Future<bool> Function(String account, Uint8List identity) holdsKeys;

  /// Puts the keys whose identity key is given in the place of those in
  /// use.
  final Future<void> Function(String account, Uint8List identity) adoptKeys;

  /// Destroys the keys made for the new list and no others.
  final Future<void> Function() discardKeys;

  final Future<void> Function() forgetPeers;

  /// Compares what is being begun with what garam holds. [again] gives
  /// garam the entry once more where it still has what it had, which is
  /// done only where the person asks. It throws [SignInTooOld] where that
  /// takes a newer sign-in, and keeps what is being begun.
  ///
  /// The caller holds the list's turn.
  Future<Begun> settle({bool again = false}) async {
    final pending = await store.pending();
    if (pending == null) return Begun.none;
    final state = await relay.state();
    // Another person's is left for when they are back.
    if (state == null || state.account != pending.account) {
      return Begun.unknown;
    }
    final list = DeviceList.read(pending.account, [pending.entry]);
    if (state.listId == list.id) return _take(pending, list);
    if (state.listHash != pending.replaces) {
      await drop();
      return Begun.moved;
    }
    return again ? give(pending, keepWhenOld: true) : Begun.unknown;
  }

  /// Gives garam the entry of [pending]. Where garam refuses it, the keys
  /// made for it are destroyed, but where [keepWhenOld] says an earlier
  /// try may still arrive, only once garam's list shows that it cannot.
  Future<Begun> give(Pending pending, {bool keepWhenOld = false}) async {
    final list = DeviceList.read(pending.account, [pending.entry]);
    // A list without its keys would serve nobody.
    if (!await _held(pending, list)) return Begun.none;
    try {
      await relay.begin(pending.entry, replaces: pending.replaces);
    } on RelayRefused catch (refused) {
      if (refused.reason == 'sign_in_again') {
        if (!keepWhenOld) await drop();
        throw SignInTooOld();
      }
      // It may be this entry that came first, its answer lost.
      final moved = refused.reason == 'remote.list_moved';
      final passes = relayMayPass(refused);
      if (!moved && !passes && !keepWhenOld) {
        await drop();
        rethrow;
      }
      return _look(pending, list, moved: moved || !passes);
    } on Exception catch (error) {
      debugPrint('list not answered: ${error.runtimeType}');
      return _look(pending, list);
    }
    return _take(pending, list);
  }

  /// What garam holds says what became of an entry whose answer does not.
  /// It is given up only where garam was heard to hold another list: with
  /// no answer it may hold this one.
  Future<Begun> _look(
    Pending pending,
    DeviceList list, {
    bool moved = false,
  }) async {
    RelayState? state;
    try {
      state = await relay.state();
    } on Exception catch (error) {
      debugPrint('list not looked at: ${error.runtimeType}');
    }
    if (state == null || state.account != pending.account) {
      return Begun.unknown;
    }
    // Outside the try: a list garam holds is never dropped for a failure
    // to take it.
    if (state.listId == list.id) return _take(pending, list);
    if (!moved || state.listHash == pending.replaces) return Begun.unknown;
    await drop();
    return Begun.moved;
  }

  /// Gives up what is being begun. The record goes first: keys left over
  /// are destroyed by the next ones made, and a record left without them
  /// would be sent.
  Future<void> drop() async {
    await store.keepPending(null);
    await discardKeys();
  }

  Future<bool> _held(Pending pending, DeviceList list) async {
    final held = await holdsKeys(
      pending.account,
      list.devices.single.identityKey,
    );
    if (!held) await drop();
    return held;
  }

  Future<Begun> _take(Pending pending, DeviceList list) async {
    if (!await _held(pending, list)) return Begun.none;
    final device = list.devices.single;
    await adoptKeys(pending.account, device.identityKey);
    await forgetPeers();
    await store.write((
      account: pending.account,
      own: device.id,
      entries: list.entries,
      leavings: const [],
      forked: false,
    ));
    await store.keepPending(null);
    return Begun.taken;
  }
}
