import 'package:shared_preferences/shared_preferences.dart';

/// The changes of the ways whose notice was closed on this phone, by
/// their identifiers, the oldest first.
class ClosedChanges {
  const ClosedChanges();

  static const _key = 'closedSignInChanges';

  Future<List<String>> read() async =>
      await SharedPreferencesAsync().getStringList(_key) ?? const [];

  Future<void> write(List<String> ids) =>
      SharedPreferencesAsync().setStringList(_key, ids);
}
