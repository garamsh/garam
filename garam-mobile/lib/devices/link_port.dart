/// Linking this phone by the code that a PC or phone of the owner's shows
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

  /// Begins a new list with this phone as its only device, in the place
  /// of the account's list. It throws [SignInTooOld] where the person has
  /// to sign in again first.
  Future<void> startAnew();
}

/// Only a sign-in of the last minutes replaces a list.
class SignInTooOld implements Exception {
  @override
  String toString() => 'SignInTooOld';
}

/// A device that this phone may be linked to.
abstract interface class LinkAsk {
  /// What the device that showed the code is called.
  String get name;

  /// Whether that device is a phone, and no PC.
  bool get onPhone;

  /// Whether connecting deletes another account's connection that is left
  /// on this phone.
  bool get erasesOther;

  /// Completes once the PC has allowed it too, and fails where it did
  /// not.
  Future<void> connect();

  /// The person turned back. Nothing is changed by it once connected.
  Future<void> cancel();
}
