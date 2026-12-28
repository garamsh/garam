/// Allowing a new device from this phone, which is in the list already, by
/// the code that device shows (specs/remote-devices §6.3).
library;

import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:garam_remote/garam_remote.dart';

import 'devices_port.dart' show AddAsk, AddScan, DeviceKind, ResultUnknown;
import 'joining.dart';
import 'kept_list.dart';
import 'phone_keys.dart';
import 'relay.dart';

/// The keys this phone signs an approval with.
abstract interface class AllowingKeys {
  Future<SigningKey> identity(String account);

  /// Asks for the person at each signature and shows [reason].
  Future<SigningKey> approval(String account, String reason);
}

/// No approval can be begun or taken on: the list is not one to add to,
/// the time is over or the person turned back.
class AddRefused implements Exception {
  const AddRefused(this.why);

  final String why;

  @override
  String toString() => 'AddRefused($why)';
}

/// Gives [entry] to garam by [give] and answers only where the list then
/// holds it. It throws what [give] did where the list does not, and
/// [ResultUnknown] where the list cannot be read. Where [sent] says that
/// nothing was sent, the list is not asked.
Future<void> giveEntry({
  required Future<Followed?> Function() follow,
  required ListStore store,
  required Signed entry,
  required Future<void> Function() give,
  bool Function()? sent,
}) async {
  Exception? refused;
  try {
    await give();
  } on Exception catch (error) {
    if (!(sent?.call() ?? true)) rethrow;
    refused = error;
  }
  Future<bool> check() async {
    final there = await landed(follow, store, entry);
    if (there == null) throw ResultUnknown(check);
    return there;
  }

  if (!await check()) throw refused ?? const AddRefused('list');
}

class Adding {
  Adding({
    required this.relay,
    required this.store,
    required this.follow,
    required this.keys,
    required this.now,
    required this.reason,
    this.pause = const Duration(seconds: 1),
    this.timer = Timer.new,
  });

  final Relay relay;
  final ListStore store;

  /// Takes what was added to the kept list, as [ListFollower.follow] does.
  final Future<Followed?> Function() follow;
  final AllowingKeys keys;
  final Future<Moment> Function() now;

  /// What the phone's own check says it is asked for.
  final String reason;
  final Duration pause;
  final Timer Function(Duration, void Function()) timer;

  /// Begins the approval, which the new device finds and shows its code
  /// for.
  Future<AddScan> begin({
    required DeviceKind kind,
    required Widget Function(ValueChanged<String>) scanner,
  }) async {
    final followed = await _list();
    final account = followed.list.account;
    final adds = switch (kind) {
      DeviceKind.phone => Kind.phone,
      DeviceKind.computer => Kind.pc,
      DeviceKind.browser => Kind.browser,
    };
    final scan = AsListed(
      list: followed.list,
      device: followed.list.device(followed.own)!,
      identity: await keys.identity(account),
      adds: adds,
    ).beginScan(await now());
    final began = await now();
    await relay.beginApproval(scan.approvalId.text, adds);
    return _Scan(this, scan, began, account, followed.list.id, scanner);
  }

  /// Only a list that agrees with garam's is added to.
  Future<Followed> _list() async {
    final followed = await follow();
    if (followed == null || followed.standing != Standing.latest) {
      throw const AddRefused('list');
    }
    return followed;
  }
}

class _Scan implements AddScan {
  _Scan(
    this._adding,
    this._scan,
    this._began,
    this._account,
    this._list,
    this._scanner,
  );

  final Adding _adding;
  final ListedScan _scan;
  final Moment _began;
  final String _account;
  final Hash _list;
  final Widget Function(ValueChanged<String>) _scanner;

  final _left = Completer<void>();

  String get _approval => _scan.approvalId.text;

  @override
  Widget scanner(ValueChanged<String> onCode) => _scanner(onCode);

  Future<void> _inTime() async {
    final passed = (await _adding.now()).running - _began.running;
    if (_left.isCompleted) throw const AddRefused('cancelled');
    if (passed >= approvalLasts) throw const AddRefused('ended');
    // Signed out since, the list is gone or another's.
    if ((await _adding.store.read())?.account != _account) {
      throw const AddRefused('list');
    }
  }

  Future<void> _rest() async {
    final over = Completer<void>();
    final timer = _adding.timer(_adding.pause, over.complete);
    await Future.any([over.future, _left.future]);
    timer.cancel();
  }

  /// Asks again, for as long as the approval lasts, where the answer is an
  /// error that passes.
  Future<T> _asked<T>(Future<T> Function() ask) async {
    while (true) {
      await _inTime();
      try {
        return await ask();
      } on Exception catch (error) {
        if (!mayPass(error)) rethrow;
        debugPrint('not answered: ${error.runtimeType}');
      }
      await _rest();
    }
  }

  @override
  Future<AddAsk> read(String code) async {
    final scanned = _scan.scan(code, await _adding.now());
    // The PC may show its code before garam has its offer.
    Object? shown;
    while (shown == null) {
      final open = await _asked(_adding.relay.approval);
      if (open == null || open['approval'] != _approval) {
        throw const AddRefused('ended');
      }
      shown = open['newOffer'];
      if (shown == null) await _rest();
    }
    final answer = await scanned.offer(Signed.of(shown), await _adding.now());
    await _asked(
      () => _adding.relay.give(_approval, 'listed-offer', {
        'document': answer.own.json,
      }),
    );
    await _asked(
      () =>
          _adding.relay.give(_approval, 'proof', {'value': answer.proof.text}),
    );
    return _Ask(this, answer.newcomer);
  }

  /// Signs the entry and gives it to garam. False where the person turned
  /// back from the phone's own check.
  Future<bool> _allow(Newcomer newcomer) async {
    await _inTime();
    final followed = await _adding._list();
    if (followed.list.id != _list) throw const AddRefused('list');
    final key = await _adding.keys.approval(_account, _adding.reason);
    // The person may have turned back while the list was read.
    await _inTime();
    final Signed entry;
    try {
      entry = await followed.list.signAdd(newcomer, await _adding.now(), key);
    } on KeyRefused catch (refused) {
      if (refused.why == KeyRefusal.cancelled) return false;
      rethrow;
    }
    var sent = false;
    await giveEntry(
      follow: _adding.follow,
      store: _adding.store,
      entry: entry,
      sent: () => sent,
      // Asked in time only, also where the person stayed at the prompt.
      // The same bytes sent again are answered as before.
      give: () => _asked(() {
        sent = true;
        return _adding.relay.append(_list, entry);
      }),
    );
    return true;
  }

  @override
  Future<void> cancel() async {
    if (_left.isCompleted) return;
    _left.complete();
    try {
      await _adding.relay.endApproval(_approval);
    } on Exception catch (error) {
      debugPrint('approval not ended: ${error.runtimeType}');
    }
  }
}

class _Ask implements AddAsk {
  _Ask(this._scan, this._newcomer);

  final _Scan _scan;
  final Newcomer _newcomer;

  @override
  DeviceKind get kind => switch (_newcomer.device.kind) {
    Kind.phone => DeviceKind.phone,
    Kind.browser => DeviceKind.browser,
    _ => DeviceKind.computer,
  };

  @override
  String get name => _newcomer.device.name;

  @override
  bool get hostsBots => _newcomer.device.role != Role.viewer;

  @override
  bool get seesChats => _newcomer.device.role.views;

  @override
  Future<bool> allow() => _scan._allow(_newcomer);
}
