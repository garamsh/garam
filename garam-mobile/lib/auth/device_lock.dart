import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:local_auth/local_auth.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'lock_port.dart';

/// The app lock over the phone's own screen lock.
class DeviceLock with ChangeNotifier implements LockPort {
  final _auth = LocalAuthentication();
  final _preferences = SharedPreferencesAsync();

  static const _key = 'app_lock';

  /// MainActivity answers it, on Android alone.
  static const recents = MethodChannel('sh.garam.mobile/recents');

  @override
  Future<bool> hasScreenLock() => _auth.isDeviceSupported();

  @override
  Future<bool> unlock(String reason) async {
    try {
      return await _auth.authenticate(
        localizedReason: reason,
        persistAcrossBackgrounding: true,
      );
    } on LocalAuthException {
      // Cancelled, locked out after failures, or nothing to ask with.
      return false;
    }
  }

  @override
  Future<bool> isOn() async {
    final on = await _preferences.getBool(_key) ?? true;
    await _picture(!on);
    return on;
  }

  @override
  Future<void> setOn(bool on) async {
    await _preferences.setBool(_key, on);
    await _picture(!on);
    notifyListeners();
  }

  /// Whether Android may keep a picture of the app for its list of recent
  /// apps.
  Future<void> _picture(bool allowed) async {
    if (defaultTargetPlatform != TargetPlatform.android) return;
    await recents.invokeMethod<void>('pictured', allowed);
  }
}
