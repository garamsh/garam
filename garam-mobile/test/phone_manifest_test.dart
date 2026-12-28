import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// What the two phones' own files are told, which no test on a computer
/// runs.
void main() {
  String read(String path) => File(path).readAsStringSync();

  test('no link opens a screen, on either phone', () {
    expect(
      read('android/app/src/main/AndroidManifest.xml'),
      matches(
        r'android:name="flutter_deeplinking_enabled"\s+'
        'android:value="false"',
      ),
    );
    expect(
      read('ios/Runner/Info.plist'),
      matches(r'<key>FlutterDeepLinkingEnabled</key>\s*<false/>'),
    );
  });

  test("a push's own words are drawn by nobody", () {
    final push = read('android/app/src/remote/kotlin/sh/garam/mobile/Push.kt');
    expect(push, contains('override fun handleIntent(intent: Intent)'));
    expect(push, contains('startsWith("gcm.n.")'));
    expect(push, contains('startsWith("gcm.notification.")'));
    expect(
      read('android/app/src/remote/AndroidManifest.xml'),
      contains(
        'android:name="firebase_messaging_notification_delegation_enabled" '
        'android:value="false"',
      ),
    );
  });

  test('Apple is told that no document of the encryption is owed', () {
    expect(
      read('ios/Runner/Info.plist'),
      matches(r'<key>ITSAppUsesNonExemptEncryption</key>\s*<false/>'),
    );
  });
}
