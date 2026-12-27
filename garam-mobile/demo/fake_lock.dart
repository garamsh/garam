import 'package:flutter/foundation.dart';
import 'package:garam_mobile/auth/lock_port.dart';

import 'fake_host.dart';

/// A phone's screen lock made up: it answers what it was told to.
class FakeLock with ChangeNotifier implements LockPort {
  FakeLock({this.on = true, this.screenLock = true, this.passes = true});

  bool on;
  bool screenLock;

  /// Whether the person gives what is asked.
  bool passes;

  /// What was asked, so a test reads it; each says [demoMarker].
  final asked = <String>[];

  bool concealed = false;

  @override
  Future<void> conceal(bool value) async => concealed = value;

  @override
  Future<bool> hasScreenLock() async => screenLock;

  @override
  Future<bool> unlock(String reason) async {
    asked.add('$demoMarker unlock $reason');
    return passes;
  }

  @override
  Future<bool> isOn() async => on;

  @override
  Future<void> setOn(bool value) async {
    on = value;
    notifyListeners();
  }
}
