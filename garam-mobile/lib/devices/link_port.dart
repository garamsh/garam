/// Linking this phone by the code that a PC or phone of the owner's shows
/// (specs/remote-devices §6.3).
library;

import 'package:flutter/widgets.dart';
import 'package:garam_remote/garam_remote.dart' show Device;

abstract interface class LinkPort {
  /// The camera's view. It hands [onCode] the text of each QR code it
  /// reads, and asks for the camera itself.
  Widget scanner(ValueChanged<String> onCode);

  /// What the PC behind [code] asks. It fails where the code is none of
  /// garam's, is another account's or has run out. Where [chosen] is
  /// the PC the person picked by name and the list gives its keys, a
  /// code of another throws [NotTheChosenPc] and ends that approval.
  Future<LinkAsk> read(String code, {MyPc? chosen});

  /// The account's PCs, or null where this phone asks none of them: it
  /// is in the list already, or garam takes no requests. It throws
  /// [RemoteOff] as [startAsk] does.
  Future<List<MyPc>?> pcs();

  /// Asks [pc] to show its code (ADR-0514), and answers what it did.
  Future<AskAnswer> ask(MyPc pc);

  /// Where this phone and the account stand, before a new list. It throws
  /// [RemoteOff] where garam offers the account no use of a PC.
  Future<StartAsk> startAsk();

  /// Begins a new list with this phone as its only device, in the place
  /// of the account's list, which was [list] as the person was asked.
  /// Until garam has it, nothing this phone has is replaced. It throws
  /// [SignInTooOld] where the person has to sign in again first,
  /// [ListUnknown], [ListMoved] and [ListNotMade].
  Future<void> startAnew(String? list);

  /// Finds out what became of a new list that garam was not heard to
  /// take, and gives it the same one again. It begins no other. It
  /// completes where the list is this phone's, and throws as [startAnew]
  /// does, [ListMoved] where the account's list is no longer [list].
  Future<void> checkAnew(String? list);

  /// Drops a new list that garam was not heard to take, where garam
  /// still has the list it was to replace.
  Future<void> giveUp();
}

/// One of the account's PCs, as garam and the list it hands out name
/// it. None of it is taken on garam's word for a chat or a key: it is
/// shown, and asked to show its code.
class MyPc {
  const MyPc({
    required this.name,
    required this.on,
    this.device,
    this.session,
    this.listed,
    this.outside = false,
  });

  final String name;

  /// Whether garam says its app is running.
  final bool on;

  /// Its ID in the account's list, null where it is in none.
  final String? device;

  /// The session to ask, for one that is in no list.
  final String? session;

  /// What the list says it is, which its code has to match.
  final Device? listed;

  /// Whether the account has a list that this PC is not in, so that it
  /// answers no request.
  final bool outside;
}

/// What came of asking a PC.
enum AskAnswer {
  /// Its window is open with the code.
  opened,

  /// Its screen is locked.
  locked,

  /// It takes no request now.
  refused,

  /// It is off, or its app is not running.
  off,

  /// It was asked five times this hour.
  limit,
}

/// The code is not the one of the PC that was chosen.
class NotTheChosenPc implements Exception {
  @override
  String toString() => 'NotTheChosenPc';
}

typedef StartAsk = ({
  /// Whether the account has a list, so that one more sign-in is taken.
  bool hasList,

  /// Whether another account's connection is left on this phone.
  bool erasesOther,

  /// Whether this phone is in the account's list already.
  bool listed,

  /// Whether a new list was begun and garam was not heard to take it.
  bool unknown,

  /// Names the account's list as it is, null where it has none.
  String? list,

  /// Whether this phone is listed and the system gave up its approval
  /// key, so that it signs nothing.
  bool lostApproval,

  /// Whether the list that was to be replaced is still the account's, so
  /// that the new one may be given up.
  bool mayGiveUp,
});

/// garam offers this account no use of a PC from elsewhere.
class RemoteOff implements Exception {
  @override
  String toString() => 'RemoteOff';
}

/// The new list was not made, and none is being begun any more.
class ListNotMade implements Exception {
  @override
  String toString() => 'ListNotMade';
}

/// garam was not heard to take the new list, nor to refuse it.
class ListUnknown implements Exception {
  @override
  String toString() => 'ListUnknown';
}

/// Another device began a new list meanwhile.
class ListMoved implements Exception {
  @override
  String toString() => 'ListMoved';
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

  /// Whether the device is the PC the person chose by name, so that it
  /// is not asked which one it is again.
  bool get chosen;

  /// Whether connecting deletes another account's connection that is left
  /// on this phone.
  bool get erasesOther;

  /// Completes once the PC has allowed it too, and fails where it did
  /// not.
  Future<void> connect();

  /// The person turned back. Nothing is changed by it once connected.
  Future<void> cancel();
}
