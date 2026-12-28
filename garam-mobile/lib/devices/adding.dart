/// Allowing a new device from this phone, which is in the list already, by
/// the code that device shows (specs/remote-devices §6.3).
library;

import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:garam_remote/garam_remote.dart';

import 'devices_port.dart';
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
    required this.tries,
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
  /// What the system's prompt says as the device [name] is added.
  final String Function(String name) reason;
  final TriesStore tries;
  final Duration pause;
  final Timer Function(Duration, void Function()) timer;

  /// Begins to allow a device that shows its code for this phone to scan.
  Future<AddScan> scan({
    required DeviceKind kind,
    required Widget Function(ValueChanged<String>) scanner,
  }) async {
    final adds = switch (kind) {
      DeviceKind.computer => Kind.pc,
      DeviceKind.browser => Kind.browser,
      DeviceKind.phone => throw ArgumentError.value(kind, 'kind'),
    };
    final (:listed, :account, :list) = await _listed(adds);
    final scan = listed.beginScan(await now());
    final began = await now();
    await relay.beginApproval(scan.approvalId.text, adds);
    return _Scan(this, scan, began, account, list, scanner);
  }

  /// Begins to allow a new phone, which scans the code this one shows.
  Future<AddShow> show() async {
    final (:listed, :account, :list) = await _listed(Kind.phone);
    final shown = await listed.showCode(await now());
    final began = await now();
    final approval = shown.next.approvalId.text;
    await relay.beginApproval(approval, Kind.phone);
    final show = _Show(this, shown.next, began, account, list);
    try {
      // The new phone reads the offer as soon as it has the code.
      await show._asked(
        () =>
            relay.give(approval, 'listed-offer', {'document': shown.own.json}),
      );
    } on Exception {
      await show.cancel();
      rethrow;
    }
    return show;
  }

  /// Begins to allow a browser by two numbers.
  Future<AddNumbers> numbers() async {
    final (:listed, :account, :list) = await _listed(Kind.browser);
    final ListedNumbers first;
    try {
      first = listed.beginNumbers(await now(), await _wrongOnes());
    } on Refusal catch (refused) {
      if (refused == Refusal.tries) throw NumbersBlocked();
      rethrow;
    }
    final began = await now();
    await relay.beginApproval(
      first.approvalId.text,
      Kind.browser,
      way: Way.numbers,
    );
    return _Numbers(this, first, began, account, list);
  }

  /// The wrong numbers typed so far. A count that cannot be read allows
  /// nothing, and is not taken for none.
  Future<Tries> _wrongOnes() async {
    try {
      return await tries.read();
    } on Object catch (error) {
      debugPrint('wrong numbers not read: ${error.runtimeType}');
      throw const AddRefused('tries');
    }
  }

  Future<({AsListed listed, String account, Hash list})> _listed(
    Kind adds,
  ) async {
    final followed = await _list();
    final account = followed.list.account;
    return (
      listed: AsListed(
        list: followed.list,
        device: followed.list.device(followed.own)!,
        identity: await keys.identity(account),
        adds: adds,
      ),
      account: account,
      list: followed.list.id,
    );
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

/// What both ways of an approval do with it.
abstract class _Approval {
  _Approval(this._adding, this._began, this._account, this._list);

  final Adding _adding;
  final Moment _began;
  final String _account;
  final Hash _list;

  final _left = Completer<void>();

  String get _approval;

  Future<void> _inTime() async {
    final passed = (await _adding.now()).running - _began.running;
    if (_left.isCompleted) throw const AddRefused('cancelled');
    if (passed >= approvalLasts) throw AddTimedOut();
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

  /// The open approval as garam has it now.
  Future<Map<String, Object?>> _now() async {
    final open = await _asked(_adding.relay.approval);
    _mine(open);
    return open!;
  }

  void _mine(Map<String, Object?>? open) {
    if (open == null || open['approval'] != _approval) throw const AddEnded();
  }

  /// The part [name] of the open approval, once it is there.
  Future<Object> _part(String name) async {
    while (true) {
      final part = (await _now())[name];
      if (part != null) return part;
      await _rest();
    }
  }

  Future<Duration> left() async {
    final passed = (await _adding.now()).running - _began.running;
    return passed < approvalLasts ? approvalLasts - passed : Duration.zero;
  }

  /// One look at garam. An error that passes says nothing either way.
  Future<void> _check() async {
    await _inTime();
    final Map<String, Object?>? open;
    try {
      open = await _adding.relay.approval();
    } on Exception catch (error) {
      if (!mayPass(error)) rethrow;
      return;
    }
    _mine(open);
  }

  /// Signs the entry and gives it to garam. False where the person turned
  /// back from the phone's own check.
  Future<bool> _allow(Newcomer newcomer) async {
    await _inTime();
    final followed = await _adding._list();
    if (followed.list.id != _list) throw const AddRefused('list');
    final key = await _adding.keys.approval(
      _account,
      _adding.reason(newcomer.device.name),
    );
    // Nobody is asked for where the person turned back while the list was
    // read, or garam has ended the approval.
    await _now();
    final Signed entry;
    try {
      entry = await followed.list.signAdd(newcomer, await _adding.now(), key);
    } on KeyRefused catch (refused) {
      if (refused.why == KeyRefusal.cancelled) return false;
      rethrow;
    }
    // It may have ended while the person was at the prompt. Not looked at
    // once the entry is sent: the new device ends it on reading that.
    await _now();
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

class _Scan extends _Approval implements AddScan {
  _Scan(
    Adding adding,
    this._scan,
    Moment began,
    String account,
    Hash list,
    this._scanner,
  ) : super(adding, began, account, list);

  final ListedScan _scan;
  final Widget Function(ValueChanged<String>) _scanner;

  @override
  String get _approval => _scan.approvalId.text;

  @override
  Widget scanner(ValueChanged<String> onCode) => _scanner(onCode);

  @override
  Future<AddAsk> read(String code) async {
    final scanned = _scan.scan(code, await _adding.now());
    // The PC may show its code before garam has its offer.
    final shown = await _part('newOffer');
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
}

class _Show extends _Approval implements AddShow {
  _Show(Adding adding, this._showing, Moment began, String account, Hash list)
    : super(adding, began, account, list);

  final ListedShowing _showing;

  @override
  String get _approval => _showing.approvalId.text;

  @override
  String get code => _showing.code;

  @override
  Future<AddAsk> scanned() async {
    while (true) {
      final open = await _now();
      final offer = open['newOffer'];
      final proof = open['proof'];
      // Each is given by itself, so one may be there before the other.
      if (offer != null && proof is String) {
        final newcomer = _showing.offer(
          Signed.of(offer),
          Hash.read(proof),
          await _adding.now(),
        );
        return _Ask(this, newcomer);
      }
      await _rest();
    }
  }
}

class _Numbers extends _Approval implements AddNumbers {
  _Numbers(Adding adding, this._first, Moment began, String account, Hash list)
    : super(adding, began, account, list) {
    // The browser's half is carried while the person reads its number.
    _exchanged = _exchange();
    unawaited(
      _exchanged.then<void>((_) {}, onError: (Object error) => _failed = error),
    );
  }

  final ListedNumbers _first;
  late final Future<ListedTyping> _exchanged;
  Object? _failed;

  @override
  String get _approval => _first.approvalId.text;

  Future<ListedTyping> _exchange() async {
    final commitment = Hash.read(await _part('commitment'));
    final (:own, :next) = await _first.commitment(
      commitment,
      await _adding.now(),
    );
    await _asked(
      () =>
          _adding.relay.give(_approval, 'listed-offer', {'document': own.json}),
    );
    final offer = Signed.of(await _part('newOffer'));
    return next.offer(offer, await _adding.now());
  }

  @override
  Future<void> check() async {
    if (_failed case final Exception failed) throw failed;
    await _check();
  }

  @override
  Future<({String number, AddAsk ask})> type(String number) async {
    final typing = await _exchanged;
    // Not taken where the browser ended the approval meanwhile.
    await _now();
    final tries = await _adding._wrongOnes();
    final now = await _adding.now();
    try {
      final (:second, :newcomer) = typing.typed(number, now, tries);
      return (number: second, ask: _Ask(this, newcomer));
    } on Refusal catch (refused) {
      if (refused != Refusal.number && refused != Refusal.tries) rethrow;
      // Stored before the refusal is told.
      await _adding.tries.write(tries);
      throw tries.isOpen(now.wall) ? WrongNumber() : NumbersBlocked();
    }
  }
}

class _Ask implements AddAsk {
  _Ask(this._from, this._newcomer);

  final _Approval _from;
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
  Future<void> check() => _from._check();

  @override
  Future<bool> allow() => _from._allow(_newcomer);
}
