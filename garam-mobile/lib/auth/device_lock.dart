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

  var _on = true;
  var _concealed = false;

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
    _on = await _preferences.getBool(_key) ?? false;
    await _picture();
    return _on;
  }

  @override
  Future<void> setOn(bool on) async {
    await _preferences.setBool(_key, on);
    _on = on;
    await _picture();
    notifyListeners();
  }

  @override
  Future<void> conceal(bool concealed) {
    _concealed = concealed;
    return _picture();
  }

  /// Whether Android may keep a picture of the app for its list of recent
  /// apps.
  Future<void> _picture() async {
    if (defaultTargetPlatform != TargetPlatform.android) return;
    await recents.invokeMethod<void>('pictured', !_on && !_concealed);
  }
}
