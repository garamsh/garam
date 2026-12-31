/// The devices of the owner's account, and allowing a new one from this
/// phone (specs/remote-devices §6.3).
library;

import 'package:flutter/widgets.dart';

enum DeviceKind { phone, computer, browser }

class Device {
  const Device({
    required this.id,
    required this.name,
    required this.kind,
    this.isThis = false,
    this.hostsBots = false,
    this.connected = false,
    this.linkedAt,
    this.awaiting = const [],
  });

  final String id;
  final String name;
  final DeviceKind kind;

  /// This phone, which is not taken away from here.
  final bool isThis;

  /// The PC the owner's bots are on.
  final bool hostsBots;
  final bool connected;
  final DateTime? linkedAt;

  /// Set once the device is taken away, to the names of the PCs that have
  /// not yet said they know. The device leaves the list once they have.
  final List<String> awaiting;
}

/// Where the list that is shown stands against garam's.
enum ListState {
  latest,

  /// garam was not reached or goes on by what the phone did not take.
  behind,

  /// The two have parted, and nothing is added or taken away.
  forked,

  /// garam's list is another. This phone alone is shown.
  other,
}

typedef Devices = ({List<Device> devices, ListState state});

/// A change was given to garam and whether the list has it is not read yet.
class ResultUnknown implements Exception {
  ResultUnknown(this.check);

  /// Reads again: whether the list has the change. It throws this again
  /// where that still cannot be read.
  final Future<bool> Function() check;

  @override
  String toString() => 'ResultUnknown';
}

abstract interface class DevicesPort {
  /// The account's devices, as they change.
  Stream<Devices> watch();

  /// Takes the device [id] away from the account. It throws
  /// [ResultUnknown] where whether it did cannot be read.
  Future<void> remove(String id);

  /// Begins to allow a new device of [kind]: an [AddShow] for a phone,
  /// which scans this one's code, and an [AddScan] for the others, which
  /// show their own. A device of another kind is refused.
  Future<AddStart> add(DeviceKind kind);

  /// Begins to allow a browser by two numbers, for one whose code cannot
  /// be scanned. It throws [NumbersBlocked] after too many wrong ones.
  Future<AddNumbers> addByNumbers();
}

/// The approval could not be finished within the time it lasts.
class AddTimedOut implements Exception {
  @override
  String toString() => 'AddTimedOut';
}

/// garam no longer has the approval open: the new device ended it, or
/// another of the account's devices did.
class AddEnded implements Exception {
  const AddEnded();

  @override
  String toString() => 'AddEnded';
}

/// The number typed is not the one the new device shows. The approval is
/// over.
class WrongNumber implements Exception {
  @override
  String toString() => 'WrongNumber';
}

/// Too many wrong numbers were typed, and none is taken for an hour.
class NumbersBlocked implements Exception {
  @override
  String toString() => 'NumbersBlocked';
}

/// An approval this phone began.
sealed class AddStart {
  /// Ends the approval where nothing was allowed.
  Future<void> cancel();
}

/// An approval in which the new phone scans the code this one shows.
abstract interface class AddShow implements AddStart {
  /// The text of the code. Its secret never goes to garam.
  String get code;

  /// How long the approval still lasts.
  Future<Duration> left();

  /// What the new phone asks, once it has scanned. It throws
  /// [AddTimedOut] where the time is over first.
  Future<AddAsk> scanned();
}

/// An approval in which this phone scans the new device's code.
abstract interface class AddScan implements AddStart {
  /// The camera's view. It hands [onCode] the text of the first code of a
  /// new device that it reads, and asks for the camera itself.
  Widget scanner(ValueChanged<String> onCode);

  /// What the new device behind [code] asks. It fails where the code is none
  /// of this approval or the time is over.
  Future<AddAsk> read(String code);
}

/// An approval in which the person types the number a browser shows, and
/// then writes on the browser the one this phone answers.
abstract interface class AddNumbers implements AddStart {
  /// How long the approval still lasts.
  Future<Duration> left();

  /// Looks whether it still goes on. It throws [AddEnded] or
  /// [AddTimedOut] where it does not, and what the browser's half failed
  /// with where it did.
  Future<void> check();

  /// Takes the number the person typed. It answers the number to write on
  /// the browser and what the browser asks, and throws [WrongNumber] or
  /// [NumbersBlocked] where the number is not right.
  Future<({String number, AddAsk ask})> type(String number);
}

/// A new device that this phone may allow.
abstract interface class AddAsk {
  DeviceKind get kind;
  String get name;

  /// Whether the owner's bots run on it.
  bool get hostsBots;

  /// Whether it reads the chats with the bots of the owner's other PCs.
  bool get seesChats;

  /// Looks whether it may still be allowed. It throws [AddEnded] or
  /// [AddTimedOut] where it no longer may.
  Future<void> check();

  /// Signs the approval, which asks for the person first. It answers
  /// false where the person turned back from that, fails where the
  /// approval did not get through and throws [ResultUnknown] where whether
  /// it did cannot be read.
  Future<bool> allow();
}
