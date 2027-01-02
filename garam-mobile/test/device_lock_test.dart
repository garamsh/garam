import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/device_lock.dart';
import 'package:shared_preferences_platform_interface/in_memory_shared_preferences_async.dart';
import 'package:shared_preferences_platform_interface/shared_preferences_async_platform_interface.dart';

/// What Android was told of its list of recent apps.
List<bool> _pictured() {
  final told = <bool>[];
  TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
      .setMockMethodCallHandler(DeviceLock.recents, (MethodCall call) async {
        told.add(call.arguments as bool);
        return null;
      });
  return told;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('the app lock is off until turned on', () async {
    _pictured();
    SharedPreferencesAsyncPlatform.instance =
        InMemorySharedPreferencesAsync.empty();
    expect(await DeviceLock().isOn(), isFalse);

    await DeviceLock().setOn(true);
    expect(await DeviceLock().isOn(), isTrue);
  });

  test('Android pictures the app only with the lock off', () async {
    SharedPreferencesAsyncPlatform.instance =
        InMemorySharedPreferencesAsync.empty();
    final told = _pictured();

    await DeviceLock().isOn();
    await DeviceLock().setOn(true);

    expect(told, [true, false]);
  });

  test('Android pictures no concealed screen', () async {
    SharedPreferencesAsyncPlatform.instance =
        InMemorySharedPreferencesAsync.empty();
    final told = _pictured();
    final lock = DeviceLock();
    await lock.setOn(false);

    await lock.conceal(true);
    await lock.isOn();
    await lock.conceal(false);

    expect(told, [true, false, false, true]);
  });

  test('the keys ask for the person whatever the app lock is', () {
    // Sending, allowing a device and removing one are signed by these
    // keys, and the system asks at each use. Neither file reads the
    // app lock's setting.
    final ios = File('ios/Runner/PhoneKeys.swift').readAsStringSync();
    final android = File(
      'android/app/src/main/kotlin/sh/garam/mobile/PhoneKeys.kt',
    ).readAsStringSync();
    expect(ios, contains('[.privateKeyUsage, .userPresence]'));
    expect(android, contains('setUserAuthenticationRequired(true)'));
    for (final source in [ios, android]) {
      expect(source, isNot(contains('app_lock')));
    }
  });

  test('Android moves nothing of the app to another phone', () {
    final rules = File('android/app/src/main/res/xml/data_extraction_rules.xml')
        .readAsStringSync();
    final manifest = File('android/app/src/main/AndroidManifest.xml');
    expect(manifest.readAsStringSync(), contains('@xml/data_extraction_rules'));
    for (final way in ['cloud-backup', 'device-transfer']) {
      expect(rules, contains('<$way>'));
      final taken = rules.split('<$way>').last.split('</$way>').first;
      for (final domain in ['root', 'file', 'sharedpref', 'database']) {
        expect(taken, contains('<exclude domain="$domain" path="."/>'));
      }
    }
  });

  test('Android backs up nothing of the app', () {
    // A backup would carry the lock's setting to another phone.
    final manifest = File('android/app/src/main/AndroidManifest.xml');
    expect(
      manifest.readAsStringSync(),
      contains('android:allowBackup="false"'),
    );
  });
}
