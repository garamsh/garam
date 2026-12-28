/// Approving a send (specs/remote-devices §10.6): asking a PC for the
/// whole of a message, and answering it with a signature of the approval
/// key. Nothing is held for later, and nothing is kept on the phone.
library;

import 'dart:async';
import 'dart:typed_data';

import 'package:garam_remote/garam_remote.dart' as remote;
import 'package:garam_remote/garam_remote.dart'
    show Hash, Json, RandomId, SigningKey, Word;

import '../../devices/phone_keys.dart';
import '../host_port.dart';

/// How long a PC is waited for when asked for the whole of a message.
const _opened = Duration(seconds: 10);

/// How long it is waited for once it was given an answer: longer than the
/// 30 seconds it may take to send.
const _sent = Duration(seconds: 45);

/// The reasons by which a PC says that an answer did nothing.
const _nothingWent = {
  'answer_on_host',
  'approval',
  'changed',
  'clock',
  'limit',
  'released',
  'too_late',
  'unknown',
  'unknown_word',
  'value',
  'web_off',
  'word',
};

class Sends {
  Sends({required this.say, required this.approvalKey});

  final Future<RandomId> Function(Hash host, String name, Json data) say;

  /// The approval key, whose every signature asks for the person and says
  /// who is sent to.
  final Future<SigningKey> Function(String recipient, SendButton button)
  approvalKey;

  /// What waits for a PC's answer, by the ID of the word that asked.
  final _waiting = <String, ({Hash host, Completer<Object> answer})>{};

  /// The answers that came before the ID of what asked was known.
  final _early = <String, (Hash, Object)>{};
  var _saying = 0;

  /// What was last shown of each card, beside what it was read from, so
  /// that what is signed is what was shown.
  final _shown = <String, (SendValue, remote.SendRequest)>{};

  /// Takes a `send.value`, a `send.result` or a `refused` that [from]
  /// gave in answer to the word [answers].
  void heard(Hash from, RandomId answers, Object reply) {
    final waiting = _waiting[answers.text];
    if (waiting == null) {
      if (_saying > 0) _early[answers.text] = (from, reply);
    } else if (waiting.host == from && !waiting.answer.isCompleted) {
      waiting.answer.complete(reply);
    }
  }

  /// Asks the PC [host] for the whole of what its card [card] would send.
  /// The app holds the card by [held].
  Future<SendValue> open(
    Hash host,
    String card, {
    required String held,
    required Space Function(remote.Space space) space,
  }) async {
    final reply = await _ask(host, 'send.open', {'card': card}, _opened);
    if (reply is! remote.SendRequest) throw _refusal(reply);
    if (reply.card != card) throw const HostRefusal(Refusal.unavailable);
    final value = SendValue(
      cardId: held,
      digest: reply.digest,
      value: reply.valueText,
      recipient: reply.recipient,
      recipientSpace: space(reply.recipientSpace),
      text: reply.text,
      facts: [
        for (final fact in reply.facts)
          Fact(fact.name, fact.value, of: fact.of),
      ],
      buttons: [
        for (final button in reply.buttons)
          switch (button) {
            remote.SendButton.allowOnce => SendButton.allowOnce,
            remote.SendButton.rejectOnce => SendButton.rejectOnce,
          },
      ],
    );
    _shown[held] = (value, reply);
    return value;
  }

  /// Signs [button] of what [value] showed and gives it to the PC [host].
  /// It answers the card as it then stands, or null where the person
  /// turned back from the key's prompt, after which [value] still serves.
  /// Nothing is given where [stands] no longer holds once it is signed.
  Future<Json?> answer(
    Hash host,
    SendValue value,
    SendButton button, {
    required bool Function() stands,
  }) async {
    bool current() => identical(_shown[value.cardId]?.$1, value);
    final shown = _shown[value.cardId];
    if (shown == null || !current() || !value.buttons.contains(button)) {
      throw const HostRefusal(Refusal.unavailable);
    }
    final request = shown.$2;
    final approval = request.approval(switch (button) {
      SendButton.allowOnce => remote.SendButton.allowOnce,
      SendButton.rejectOnce => remote.SendButton.rejectOnce,
    });
    final ({Hash value, Uint8List signature}) signed;
    try {
      signed = await approval.sign(await approvalKey(value.recipient, button));
    } on KeyRefused catch (refused) {
      if (refused.why == KeyRefusal.cancelled) return null;
      rethrow;
    }
    // Forgotten or read anew while the person was asked.
    if (!current() || !stands()) {
      throw const HostRefusal(Refusal.unavailable);
    }
    // The PC takes a value once, whatever comes of it.
    _shown.remove(value.cardId);
    final Object reply;
    try {
      reply = await _ask(host, 'send.answer', {
        'card': request.card,
        'digest': request.digest,
        'button': approval.button.text,
        'value': signed.value.text,
        'approval': {'signature': remote.toBase64(signed.signature)},
      }, _sent);
    } on Object {
      // What was given may have reached the PC.
      throw const HostRefusal(Refusal.unknown);
    }
    if (reply case Word(name: 'send.result', :final data?)) {
      return data['entry']! as Json;
    }
    if (reply case Word(name: 'refused', data: {'reason': final String reason})
        when _nothingWent.contains(reason)) {
      throw _refusal(reply);
    }
    throw const HostRefusal(Refusal.unknown);
  }

  /// Drops what was shown, and fails what waits, of the PCs that [gone]
  /// names.
  void drop(bool Function(Hash host) gone) {
    _shown.removeWhere((held, _) {
      final cut = held.indexOf('/');
      return gone(Hash.read(held.substring(0, cut)));
    });
    for (final waiting in _waiting.values) {
      if (gone(waiting.host) && !waiting.answer.isCompleted) {
        waiting.answer.completeError(const HostRefusal(Refusal.unavailable));
      }
    }
  }

  Future<Object> _ask(
    Hash host,
    String name,
    Json data,
    Duration within,
  ) async {
    final RandomId id;
    _saying++;
    final (Hash, Object)? early;
    try {
      id = await say(host, name, data);
    } on Object {
      if (--_saying == 0) _early.clear();
      rethrow;
    }
    early = _early.remove(id.text);
    if (--_saying == 0) _early.clear();
    if (early case (final from, final reply) when from == host) return reply;
    final answer = Completer<Object>();
    _waiting[id.text] = (host: host, answer: answer);
    try {
      return await answer.future.timeout(
        within,
        onTimeout: () => throw const HostRefusal(Refusal.unavailable),
      );
    } finally {
      _waiting.remove(id.text);
    }
  }

  static HostRefusal _refusal(Object reply) => HostRefusal(switch (reply) {
    Word(name: 'refused', data: {'reason': 'answer_on_host'}) =>
      Refusal.answerOnHost,
    _ => Refusal.unavailable,
  });
}
