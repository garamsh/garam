import 'dart:typed_data';

import 'codec.dart';
import 'document.dart';
import 'envelope.dart';
import 'keys.dart';
import 'refusal.dart';
import 'space.dart';

/// The buttons of a send that a viewer has.
enum SendButton {
  allowOnce('allow_once'),
  rejectOnce('reject_once');

  const SendButton(this.text);

  final String text;
}

/// A message that a bot wants to send, as the host gave it to be shown. The
/// screen draws it from here alone and [approval] is of the same, so what
/// is signed is what was shown.
final class SendRequest {
  /// Reads the `send.value` that [taken] was opened as.
  factory SendRequest.of(Taken taken) {
    final Taken(:head, :word) = taken;
    final data = word.data;
    if (word.name != 'send.value' || data == null) throw Refusal.word;
    final buttons = data['buttons']! as List<Object?>;
    return SendRequest._(
      head: head,
      card: data['card']! as String,
      digest: data['digest']! as String,
      value: Hash.read(data['value']),
      recipient: data['recipient']! as String,
      recipientSpace: Space.of(data['recipientSpace']),
      text: data['text']! as String,
      facts: List.unmodifiable([
        for (final fact in (data['facts'] as List<Object?>? ?? []).cast<Json>())
          (
            name: fact['name']! as String,
            value: fact['value']! as String,
            of: fact['of'] as String?,
          ),
      ]),
      buttons: Set.unmodifiable(
        SendButton.values.where((button) => buttons.contains(button.text)),
      ),
    );
  }

  SendRequest._({
    required this._head,
    required this.card,
    required this.digest,
    required this._value,
    required this.recipient,
    required this.recipientSpace,
    required this.text,
    required this.facts,
    required this.buttons,
  });

  final Head _head;

  /// The host's value for this card and this device, which is taken once.
  final Hash _value;

  final String card, digest, recipient, text;

  /// The host's value as a word has it, to tell one from the next.
  String get valueText => _value.text;
  final Space recipientSpace;

  /// What else there is to know. `of` is the button that a fact is of, null
  /// for one of the whole.
  final List<({String name, String value, String? of})> facts;
  final Set<SendButton> buttons;

  /// The approval of [button], which has to be one of [buttons].
  SendApproval approval(SendButton button) {
    if (!buttons.contains(button)) throw Refusal.approval;
    return SendApproval._(this, button);
  }
}

/// What a person approves with their approval key: that the message of a
/// [SendRequest] is sent, or is not. The host makes the same from its own
/// rows and checks the signature against that.
final class SendApproval {
  SendApproval._(this.request, this.button);

  final SendRequest request;
  final SendButton button;

  Uint8List get document => sendDocument(
    account: request._head.account,
    button: button,
    card: request.card,
    device: request._head.to,
    digest: request.digest,
    host: request._head.from,
    value: request._value,
  );

  /// The members `value` and `approval` of the `send.answer` to it.
  Future<({Hash value, Uint8List signature})> sign(SigningKey key) async => (
    value: request._value,
    signature: await signatureOf(key, Purpose.send.input([document])),
  );
}

/// The document that a send approval signs. An app makes none but by a
/// [SendRequest].
Uint8List sendDocument({
  required String account,
  required SendButton button,
  required String card,
  required Hash device,
  required String digest,
  required Hash host,
  required Hash value,
}) => encode({
  'account': account,
  'button': button.text,
  'card': card,
  'device': device.text,
  'digest': digest,
  'host': host.text,
  'v': version,
  'value': value.text,
});
