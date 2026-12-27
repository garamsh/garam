import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/device_lock.dart';
import 'package:shared_preferences_platform_interface/in_memory_shared_preferences_async.dart';
import 'package:shared_preferences_platform_interface/shared_preferences_async_platform_interface.dart';

void main() {
  test('the app lock is on from the first start', () async {
    SharedPreferencesAsyncPlatform.instance =
        InMemorySharedPreferencesAsync.empty();
    expect(await DeviceLock().isOn(), isTrue);

    await DeviceLock().setOn(false);
    expect(await DeviceLock().isOn(), isFalse);
  });

  test('Android backs up nothing of the app', () {
    // A backup would carry a lock turned off to another phone.
    final manifest = File('android/app/src/main/AndroidManifest.xml');
    expect(
      manifest.readAsStringSync(),
      contains('android:allowBackup="false"'),
    );
  });
}
