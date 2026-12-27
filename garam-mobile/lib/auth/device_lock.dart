import 'package:local_auth/local_auth.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'lock_port.dart';

/// The app lock over the phone's own screen lock.
class DeviceLock implements LockPort {
  final _auth = LocalAuthentication();
  final _preferences = SharedPreferencesAsync();

  static const _key = 'app_lock';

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
  Future<bool> isOn() async => await _preferences.getBool(_key) ?? true;

  @override
  Future<void> setOn(bool on) => _preferences.setBool(_key, on);
}
