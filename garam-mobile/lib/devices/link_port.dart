/// Linking this phone to the owner's PC by the code the PC shows
/// (specs/remote-devices §6.3).
library;

import 'package:flutter/widgets.dart';

abstract interface class LinkPort {
  /// The camera's view. It hands [onCode] the text of each QR code it
  /// reads, and asks for the camera itself.
  Widget scanner(ValueChanged<String> onCode);

  /// What the PC behind [code] asks. It fails where the code is none of
  /// garam's, is another account's or has run out.
  Future<LinkAsk> read(String code);
}

/// A PC that this phone may be linked to.
abstract interface class LinkAsk {
  String get pcName;

  /// Whether connecting deletes another account's connection that is left
  /// on this phone.
  bool get erasesOther;

  /// Completes once the PC has allowed it too, and fails where it did
  /// not.
  Future<void> connect();

  /// The person turned back. Nothing is changed by it once connected.
  Future<void> cancel();
}
