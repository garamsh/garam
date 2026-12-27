/// The devices of the owner's account, and allowing a new PC from this
/// phone (specs/remote-devices §6.3).
library;

import 'package:flutter/widgets.dart';

enum DeviceKind { phone, computer }

class Device {
  const Device({
    required this.id,
    required this.name,
    required this.kind,
    this.isThis = false,
    this.hostsBots = false,
    this.connected = false,
    this.linkedAt,
    this.unconfirmedBy,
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

  /// Set once the device is taken away, to the name of the PC that has
  /// not yet said it knows. The device leaves the list once it has.
  final String? unconfirmedBy;
}

abstract interface class DevicesPort {
  /// The account's devices, as they change.
  Stream<List<Device>> watch();

  /// Takes the device [id] away from the account.
  Future<void> remove(String id);

  /// The camera's view. It hands [onCode] the text of each QR code it
  /// reads, and asks for the camera itself.
  Widget scanner(ValueChanged<String> onCode);

  /// What the new PC behind [code] asks. It fails where the code is none
  /// of garam's, is another account's or has run out.
  Future<AddAsk> read(String code);
}

/// A new PC that this phone may allow.
abstract interface class AddAsk {
  String get pcName;

  /// Signs the approval, which asks for the person first. It answers
  /// false where the person turned back from that, and fails where the
  /// approval did not get through.
  Future<bool> allow();
}
