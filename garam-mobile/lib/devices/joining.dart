/// Joining this phone to the owner's list by the code a listed PC shows
/// (specs/remote-devices §6.3), as the new device.
library;

import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:garam_remote/garam_remote.dart';

import 'kept_list.dart';
import 'link_port.dart';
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
  Future<void> destroy(String account);
}

/// The code cannot be taken: it has run out, garam has no approval open
/// for it or this phone is in a list already.
class JoinRefused implements Exception {
  const JoinRefused(this.why);

  final String why;

  @override
  String toString() => 'JoinRefused($why)';
}

class Joining {
  Joining({
    required this.relay,
    required this.store,
    required this.keys,
    required this.name,
    required this.now,
    this.pause = const Duration(seconds: 1),
  });

  final Relay relay;
  final ListStore store;
  final JoiningKeys keys;

  /// What the owner's other devices call this phone.
  final String name;

  /// The device's clocks, read anew at each step.
  final Future<Moment> Function() now;

  /// Between two looks at whether the PC has allowed the phone.
  final Duration pause;

  /// The joins begun. Only the latest one's keys are this phone's.
  var _begun = 0;

  /// Checks what the PC behind [code] offers. Nothing is given to garam
  /// before the person has said to connect. A phone in a list joins no
  /// other, unless the account has begun that other one anew
  /// (specs/remote-devices §5.8).
  Future<LinkAsk> read(String code) => inListTurn(() async {
    final state = await relay.state();
    if (state == null) throw const JoinRefused('off');
    final account = state.account;
    // The new keys take the place of the ones a kept list knows.
    if (await store.read() case final kept?
        when kept.account != account ||
            DeviceList.read(account, kept.entries).id == state.listId) {
      throw const JoinRefused('listed');
    }
    final turn = ++_begun;
    final made = await keys.make(account);
    try {
      final began = await now();
      final device = await _device(account, made, began);
      final step = AsNew(
        account: account,
        device: device,
        identity: made.identity,
      ).scan(code, began);
      if (await relay.approval() case {
        'approval': final String approval,
        'listedOffer': final Object shown,
      }) {
        final answer = await step.offer(Signed.of(shown), await now());
        return _Ask(this, account, turn, approval, began.running, answer);
      }
      throw const JoinRefused('no approval');
    } on Object {
      await keys.destroy(account);
      rethrow;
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
    this._joining,
    this._account,
    this._turn,
    this._approval,
    this._began,
    this._answer,
  );

  final Joining _joining;
  final String _account, _approval;
  final int _turn;
  final Duration _began;
  final ({Signed own, Hash proof, Sponsor sponsor}) _answer;

  @override
  String get pcName => _answer.sponsor.device.name;

  /// Gives the PC this phone's offer and waits for the entry that adds
  /// it, which the list is checked for before any of it is kept.
  @override
  Future<void> connect() async {
    try {
      await _joining.relay.give(_approval, 'new-offer', {
        'document': _answer.own.json,
      });
      await _joining.relay.give(_approval, 'proof', {
        'value': _answer.proof.text,
      });
      await _wait();
    } on Object {
      if (_turn == _joining._begun) await _joining.keys.destroy(_account);
      try {
        await _joining.relay.endApproval(_approval);
      } on Exception catch (error) {
        debugPrint('approval not ended: ${error.runtimeType}');
      }
      rethrow;
    }
  }

  Future<void> _wait() async {
    while (true) {
      final now = await _joining.now();
      var over = now.running - _began >= approvalLasts;
      try {
        if (await _kept()) return;
        if (await _joining.relay.approval() == null) {
          // The PC may have ended it once it had added the phone.
          if (await _kept()) return;
          over = true;
        }
      } on IOException catch (error) {
        // A connection that drops for a moment ends nothing.
        debugPrint('not asked: ${error.runtimeType}');
      } on TimeoutException catch (error) {
        debugPrint('not asked: ${error.runtimeType}');
      }
      if (over) throw const JoinRefused('ended');
      await Future<void>.delayed(_joining.pause);
    }
  }

  /// Keeps the list once it adds this phone by the rules and by the PC
  /// that took part, in one turn, so that a sign-out meanwhile comes
  /// after it.
  Future<bool> _kept() => inListTurn(() async {
    final sponsor = _answer.sponsor;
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
    // A later join has made other keys than the ones that were added.
    if (_turn != _joining._begun) throw const JoinRefused('ended');
    await _joining.store.write((
      account: _account,
      own: sponsor.own.id,
      entries: list.entries,
      leavings: const [],
      forked: false,
    ));
    return true;
  });
}
