/// Joining this phone to the owner's list by the code a listed PC shows
/// (specs/remote-devices §6.3), as the new device.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:garam_remote/garam_remote.dart';

import 'kept_list.dart';
import 'link_port.dart';
import 'new_list.dart';
import 'relay.dart';

/// The public halves of the keys a phone made to join with, and the key
/// that signs for it.
typedef NewKeys = ({
  SigningKey identity,
  Uint8List approval,
  Uint8List receiving,
});

/// The keys as the phone's own system keeps them.
abstract interface class JoiningKeys {
  /// Destroys what keys there were and makes new ones for [account].
  Future<NewKeys> make(String account);

  /// The key that signs list entries, which asks for the person and
  /// shows [reason].
  Future<SigningKey> signer(String account, String reason);

  /// The public identity key kept for [account], or null where none is.
  Future<Uint8List?> identity(String account);
  Future<void> destroy(String account);

  /// Makes keys for a new list beside those in use, which stay.
  Future<NewKeys> makeNext(String account);

  /// The key among those that signs the new list.
  Future<SigningKey> nextSigner(String account, String reason);

  /// Puts them in the place of those in use, where [identity] is theirs.
  /// Doing so twice changes nothing more.
  Future<void> adoptNext(String account, Uint8List identity);

  /// Destroys them and no others.
  Future<void> discardNext();

  /// Whether the keys whose identity key is [identity] are here, whole:
  /// those for a new list, or those in use.
  Future<bool> holds(String account, Uint8List identity);

  /// Whether the approval key in use is here. The system gives it up
  /// with the screen lock.
  Future<bool> approves(String account);
}

/// How much longer than the approval this phone waits for the entry that
/// adds it, which the PC may sign at the last (as the desktop app does).
const joinGrace = Duration(seconds: 30);

/// The code cannot be taken: it has run out, garam has no approval open
/// for it, this phone is in its list already or the person turned back.
class JoinRefused implements Exception {
  const JoinRefused(this.why);

  final String why;

  @override
  String toString() => 'JoinRefused($why)';
}

/// The longest a join waits before it asks again, however long it has had
/// no answer.
const longestPause = Duration(seconds: 30);

class Joining {
  Joining({
    required this.relay,
    required this.store,
    required this.keys,
    required this.forgetPeers,
    required this.name,
    required this.now,
    this.pause = const Duration(seconds: 1),
    this.timer = Timer.new,
  });

  final Relay relay;
  final ListStore store;
  final JoiningKeys keys;

  /// Deletes what was kept of each PC: new keys make a new device, which
  /// takes up none of the old one's numbers or words.
  final Future<void> Function() forgetPeers;

  /// What the owner's other devices call this phone.
  final String name;

  /// The device's clocks, read anew at each step.
  final Future<Moment> Function() now;

  /// Between two looks at whether the PC has allowed the phone. It
  /// doubles with each error that passes, up to [longestPause].
  final Duration pause;

  /// What a pause is timed by.
  final Timer Function(Duration, void Function()) timer;

  /// Checks what the PC behind [code] offers. It deletes and makes
  /// nothing, and gives garam nothing: that waits until the person has
  /// said to connect.
  Future<LinkAsk> read(String code, {MyPc? chosen}) async {
    final state = await relay.state();
    if (state == null) throw const JoinRefused('off');
    final account = state.account;
    final began = await now();
    if (await relay.approval() case {
      'approval': final Object? open,
      'listedOffer': final Object shown,
    }) {
      final offer = Signed.of(shown);
      final pc = shownBy(code, offer, account: account, own: Kind.phone);
      // The approval is the one the code names, whatever garam says.
      if (open != pc.approval.text) throw const JoinRefused('ended');
      final picked = chosen?.listed;
      if (picked != null && !_same(picked, pc.device)) {
        try {
          await relay.endApproval(pc.approval.text);
        } on Exception catch (error) {
          debugPrint('approval not ended: ${error.runtimeType}');
        }
        throw NotTheChosenPc();
      }
      final kept = await store.read();
      await _refuseListed(account, pc.list.id);
      return _Ask(
        this,
        account: account,
        approval: pc.approval.text,
        code: code,
        offer: offer,
        list: pc.list.id,
        began: began,
        name: pc.device.name,
        onPhone: pc.device.kind == Kind.phone,
        erasesOther: kept != null && kept.account != account,
        chosen: picked != null,
      );
    }
    throw const JoinRefused('no approval');
  }

  /// Whether two devices have the same ID and keys.
  static bool _same(Device one, Device other) =>
      one.id == other.id &&
      listEquals(one.identityKey, other.identityKey) &&
      listEquals(one.approvalKey?.key, other.approvalKey?.key);

  /// The account's PCs to be asked, as [LinkPort.pcs] says.
  Future<List<MyPc>?> pcs() async {
    final state = await relay.state();
    if (state == null) throw RemoteOff();
    final askable = await relay.askable();
    if (askable == null) return null;
    final account = state.account;
    var listed = const <Device>[];
    var connected = const <String>{};
    if (state.listId case final id?) {
      if (await _listed(account, id) && await keys.approves(account)) {
        return null;
      }
      try {
        listed = [
          for (final device in DeviceList.read(
            account,
            await relay.entries(id, after: 0),
          ).devices)
            if (device.kind == Kind.pc && device.role.hosts) device,
        ];
      } on Refusal {
        // A list that does not hold names nothing.
        debugPrint('list of the account not read');
      }
      connected = await relay.connected();
    }
    final waiting = {for (final pc in askable) ?pc.device};
    return [
      for (final device in listed)
        MyPc(
          name: device.name,
          on:
              connected.contains(device.id.text) ||
              waiting.contains(device.id.text),
          device: device.id.text,
          listed: device,
        ),
      for (final pc in askable)
        if (pc.device == null)
          MyPc(
            name: pc.name,
            on: true,
            session: pc.session,
            outside: state.listId != null,
          ),
    ];
  }

  Future<AskAnswer> ask(MyPc pc) => relay.ask(
    RandomId.random().text,
    device: pc.device,
    session: pc.device == null ? pc.session : null,
  );

  /// What the question before a new list has to say.
  Future<StartAsk> startAsk() async {
    final state = await relay.state();
    if (state == null) throw RemoteOff();
    final account = state.account;
    final kept = await store.read();
    final pending = await store.pending();
    final listed =
        state.listId != null && await _listed(account, state.listId!);
    final unknown = pending != null && pending.account == account;
    return (
      hasList: state.listId != null,
      erasesOther:
          (kept != null && kept.account != account) ||
          (pending != null && pending.account != account),
      listed: listed,
      unknown: unknown,
      list: state.listHash?.text,
      lostApproval: listed && !await keys.approves(account),
      mayGiveUp: unknown && state.listHash?.text == pending.replaces?.text,
    );
  }

  /// Begins a new list whose first device is this phone, in the place of
  /// the account's list, which the person was asked about as [seen].
  /// [reason] is shown where the system asks for them.
  Future<void> startAnew(String reason, String? seen) async {
    final ready = await inListTurn(() async {
      final state = await relay.state();
      if (state == null) throw const JoinRefused('off');
      final account = state.account;
      if (await store.pending() case final waiting?) {
        if (waiting.account != account) {
          // The person was told it goes, and pressed on.
          await _newList.drop();
        } else {
          final came = await _newList.settle();
          if (came != Begun.none) {
            _done(came);
            return null;
          }
        }
      }
      if (state.listHash?.text != seen) throw ListMoved();
      // New keys would replace a list this phone is in.
      if (state.listId case final id?) await _refuseListed(account, id);
      final at = await now();
      try {
        final made = await keys.makeNext(account);
        return (account: account, made: made, at: at, over: state.listHash);
      } on Object {
        await keys.discardNext();
        rethrow;
      }
    });
    if (ready == null) return;
    final (:account, :made, :at, :over) = ready;
    var kept = false;
    try {
      // Outside the list's turn: the system waits for the person.
      final list = await DeviceList.begin(
        account,
        at.wall,
        await _device(account, made, at),
        await keys.nextSigner(account, reason),
      );
      await inListTurn(() async {
        final state = await relay.state();
        // Another person may have signed in, or a sign-out have come.
        if (state?.account != account ||
            !await keys.holds(account, made.identity.publicKey)) {
          throw const JoinRefused('account');
        }
        if (state!.listHash?.text != seen) throw ListMoved();
        final entry = (
          account: account,
          entry: list.entries.single,
          replaces: over,
        );
        await store.keepPending(entry);
        kept = true;
        _done(await _newList.give(entry));
      });
    } on Object {
      // What was kept to be asked about keeps its keys.
      if (!kept) await inListTurn(keys.discardNext);
      rethrow;
    }
  }

  /// Finds out what became of the new list, giving garam the same entry
  /// again where it still has what it had. It signs and makes nothing.
  Future<void> checkAnew(String? seen) => inListTurn(() async {
    final state = await relay.state();
    if (state == null) throw const JoinRefused('off');
    final account = state.account;
    if ((await store.pending())?.account == account) {
      _done(await _newList.settle(again: true));
      return;
    }
    // Taken up meanwhile, behind the screen.
    if (state.listId case final id?
        when await _listed(account, id) && await keys.approves(account)) {
      return;
    }
    if (state.listHash?.text != seen) throw ListMoved();
    throw ListNotMade();
  });

  /// Drops the new list where garam still has the one it was to replace.
  Future<void> giveUp() => inListTurn(() async {
    final state = await relay.state();
    final pending = await store.pending();
    if (state != null &&
        pending != null &&
        pending.account == state.account &&
        state.listHash?.text == pending.replaces?.text) {
      await _newList.drop();
    }
  });

  NewList get _newList => NewList(
    relay: relay,
    store: store,
    holdsKeys: keys.holds,
    adoptKeys: keys.adoptNext,
    discardKeys: keys.discardNext,
    forgetPeers: forgetPeers,
  );

  static void _done(Begun begun) {
    switch (begun) {
      case Begun.taken:
        return;
      case Begun.moved:
        throw ListMoved();
      case Begun.unknown:
        throw ListUnknown();
      case Begun.none:
        throw ListNotMade();
    }
  }

  /// Whether this phone is in the list [list], by what it keeps itself
  /// and by no word of garam's.
  Future<bool> _listed(String account, Hash list) async {
    final kept = await store.read();
    // Another account's list is another list.
    if (kept == null || kept.account != account) return false;
    final held = DeviceList.read(account, kept.entries);
    return held.id == list && held.device(kept.own) != null;
  }

  /// Refuses where this phone is in [list] already: new keys would leave
  /// it listed under keys it no longer has. One whose approval key is
  /// gone signs nothing, and may begin again.
  Future<void> _refuseListed(String account, Hash list) async {
    if (await _listed(account, list) && await keys.approves(account)) {
      throw const JoinRefused('listed');
    }
  }

  /// Deletes the keys and the list that are here, whoever's they are, and
  /// makes new ones to join [list] with. Where the deleting fails, none
  /// are made.
  Future<NewKeys> _anew(String account, Hash list) => inListTurn(() async {
    await _refuseListed(account, list);
    // The list first: keys left over are destroyed by the next ones made,
    // and a list left without keys would be read as one that serves.
    await store.clear();
    await forgetPeers();
    await keys.destroy(account);
    return keys.make(account);
  });

  /// Destroys [made], unless a later join has made other keys since.
  Future<void> _discard(String account, NewKeys made) => inListTurn(() async {
    if (listEquals(await keys.identity(account), made.identity.publicKey)) {
      await keys.destroy(account);
    }
  });

  Future<Device> _device(String account, NewKeys made, Moment at) async {
    Device of(Signed document) => Device(
      approvalKey: ApprovalKey.p256(made.approval),
      identityKey: made.identity.publicKey,
      keyDocument: document,
      kind: Kind.phone,
      name: name,
      role: Role.viewer,
      suites: const [1],
    );
    final unsigned = of(Signed(Uint8List(0), Uint8List(0)));
    return of(
      await KeyDocument(
        account: account,
        at: at.wall,
        device: unsigned.id,
        keys: [
          ReceivingKey(key: made.receiving, number: 1, suites: const [1]),
        ],
        sequence: 1,
      ).sign(made.identity),
    );
  }
}

class _Ask implements LinkAsk {
  _Ask(
    this._joining, {
    required this._account,
    required this._approval,
    required this._code,
    required this._offer,
    required this._list,
    required this._began,
    required this.name,
    required this.onPhone,
    required this.erasesOther,
    required this.chosen,
  });

  final Joining _joining;
  final String _account, _approval, _code;
  final Signed _offer;

  /// The list the PC's signed offer names.
  final Hash _list;

  /// The approval's time counts from when the code was read.
  final Moment _began;

  @override
  final String name;

  @override
  final bool onPhone;
  @override
  final bool erasesOther;
  @override
  final bool chosen;

  Future<void>? _connecting;

  /// Completes once the person turned back.
  final _left = Completer<void>();

  /// Makes this phone's keys anew, gives the PC its offer and waits for
  /// the entry that adds it, which the list is checked for before any of
  /// it is kept. It runs once.
  @override
  Future<void> connect() => _connecting ??= _connect();

  /// Ends the approval. A [connect] under way fails at its next step and
  /// takes the keys it made with it.
  @override
  Future<void> cancel() async {
    if (!_left.isCompleted) _left.complete();
    if (_connecting == null) await _end();
  }

  Future<void> _connect() async {
    NewKeys? made;
    try {
      // Another person may have signed in since the code was read.
      if ((await _asked(_joining.relay.state))?.account != _account) {
        throw const JoinRefused('account');
      }
      // Too late to be allowed: what is here is not deleted for it.
      await _inTime();
      made = await _joining._anew(_account, _list);
      final device = await _joining._device(_account, made, _began);
      await _inTime();
      final answer = await AsNew(
        account: _account,
        device: device,
        identity: made.identity,
      ).scan(_code, _began).offer(_offer, await _joining.now());
      await _give('new-offer', {'document': answer.own.json});
      await _give('proof', {'value': answer.proof.text});
      await _wait(answer.sponsor);
    } on Object {
      try {
        if (made != null) await _joining._discard(_account, made);
      } on Exception catch (error) {
        debugPrint('keys not destroyed: ${error.runtimeType}');
      } finally {
        await _end();
      }
      rethrow;
    }
  }

  Future<void> _end() async {
    try {
      await _joining.relay.endApproval(_approval);
    } on Exception catch (error) {
      debugPrint('approval not ended: ${error.runtimeType}');
    }
  }

  void _stillWanted() {
    if (_left.isCompleted) throw const JoinRefused('cancelled');
  }

  Future<Duration> _passed() async =>
      (await _joining.now()).running - _began.running;

  Future<void> _inTime() async {
    final passed = await _passed();
    _stillWanted();
    if (passed >= approvalLasts) throw const JoinRefused('ended');
  }

  /// Waits, or less where the person turns back meanwhile.
  Future<void> _pause(Duration length) async {
    final over = Completer<void>();
    final timer = _joining.timer(length, over.complete);
    await Future.any([over.future, _left.future]);
    timer.cancel();
  }

  static Duration _longer(Duration pause) =>
      pause * 2 < longestPause ? pause * 2 : longestPause;

  /// Asks again, for as long as the approval lasts, where the answer is an
  /// error that passes.
  Future<T> _asked<T>(Future<T> Function() ask) async {
    var pause = _joining.pause;
    while (true) {
      await _inTime();
      try {
        return await ask();
      } on Exception catch (error) {
        if (!relayMayPass(error)) rethrow;
        debugPrint('not answered: ${error.runtimeType}');
      }
      await _pause(pause);
      pause = _longer(pause);
    }
  }

  /// The same bytes given again are taken as given once.
  Future<void> _give(String part, Map<String, Object?> value) =>
      _asked(() => _joining.relay.give(_approval, part, value));

  /// Gives up only after an answer that came once the time was over, so a
  /// phone that slept or lost its connection does not destroy the keys of
  /// an approval that added it.
  Future<void> _wait(Sponsor sponsor) async {
    var pause = _joining.pause;
    while (true) {
      _stillWanted();
      final late = await _passed() >= approvalLasts + joinGrace;
      try {
        if (await _kept(sponsor)) return;
        final open = await _joining.relay.approval();
        if (open == null || open['approval'] != _approval) {
          // The PC may have ended it once it had added the phone.
          if (await _kept(sponsor)) return;
          throw const JoinRefused('ended');
        }
        if (late) throw const JoinRefused('ended');
        pause = _joining.pause;
        await _pause(pause);
      } on Exception catch (error) {
        if (!relayMayPass(error)) rethrow;
        debugPrint('not answered: ${error.runtimeType}');
        await _pause(pause);
        pause = _longer(pause);
      }
    }
  }

  /// Keeps the list once it adds this phone by the rules and by the PC
  /// that took part, in one turn, so that a sign-out meanwhile comes
  /// after it.
  Future<bool> _kept(Sponsor sponsor) => inListTurn(() async {
    final state = await _joining.relay.state();
    if (state?.listId != sponsor.list.id ||
        state!.sequence <= sponsor.list.sequence) {
      return false;
    }
    final list = DeviceList.read(
      _account,
      await _joining.relay.entries(sponsor.list.id, after: 0),
    );
    if (list.device(sponsor.own.id) == null) return false;
    list.joined(sponsor);
    // The list is kept only beside the keys it names.
    final held = await _joining.keys.identity(_account);
    if (!listEquals(held, sponsor.own.identityKey)) {
      throw const JoinRefused('ended');
    }
    _stillWanted();
    await _joining.store.write((
      account: _account,
      own: sponsor.own.id,
      entries: list.entries,
      forked: false,
    ));
    return true;
  });
}
