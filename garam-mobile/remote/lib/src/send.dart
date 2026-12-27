import 'dart:typed_data';

import 'codec.dart';
import 'document.dart';
import 'keys.dart';

/// What a person approves with their approval key: that a message a bot
/// wrote is sent, or is not. The host makes the same from its own rows and
/// checks the signature against that.
final class SendApproval {
  SendApproval({
    required this.account,
    required this.allows,
    required this.card,
    required this.device,
    required this.digest,
    required this.host,
    required this.value,
  });

  final String account;
  final bool allows;
  final String card, digest;

  /// The device that approves, and the host it approves at.
  final Hash device, host;

  /// The host's value for this card and this device, which is taken once.
  final Hash value;

  String get button => allows ? 'allow_once' : 'reject_once';

  Uint8List get document => encode({
    'account': account,
    'button': button,
    'card': card,
    'device': device.text,
    'digest': digest,
    'host': host.text,
    'v': version,
    'value': value.text,
  });

  /// The signature that `send.answer` carries.
  Future<Uint8List> sign(SigningKey approval) =>
      signatureOf(approval, Purpose.send.input([document]));
}
