import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart' show CircularProgressIndicator;
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/design/icons.dart';
import 'package:garam_mobile/devices/remote_build.dart';
import 'package:garam_mobile/settings/licences.dart';
import 'package:package_info_plus/package_info_plus.dart';

import '../demo/fake_session.dart';
import 'pumped_app.dart';

Future<Map<String, String>> _registered(WidgetTester tester) async {
  final named = <String, String>{};
  await tester.runAsync(() async {
    await for (final entry in LicenseRegistry.licenses) {
      final text = entry.paragraphs.map((p) => p.text).join('\n');
      for (final name in entry.packages) {
        named[name] = '${named[name] ?? ''}$text';
      }
    }
  });
  return named;
}

void main() {
  setUp(() {
    PackageInfo.setMockInitialValues(
      appName: 'garam',
      packageName: 'sh.garam.mobile',
      version: '0.1.6',
      buildNumber: '7',
      buildSignature: '',
    );
    addTearDown(LicenseRegistry.reset);
  });

  test('every Swift package the iPhone app links has its licence', () {
    final resolved = File(
      'ios/Runner.xcworkspace/xcshareddata/swiftpm/Package.resolved',
    ).readAsStringSync();
    final pins = (jsonDecode(resolved) as Map)['pins'] as List;

    expect(pins, isNotEmpty);
    expect(
      iosLibraries.keys,
      containsAll([for (final pin in pins) (pin as Map)['identity']]),
    );
  });

  testWidgets('a font and the phone’s libraries are among them', (
    tester,
  ) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    registerLicences();
    registerRemoteLicences();
    debugDefaultTargetPlatformOverride = null;

    final named = await _registered(tester);
    expect(named['Pretendard'], contains('SIL OPEN FONT LICENSE'));
    expect(named['Lucide'], contains('ISC License'));
    expect(named['Lucide'], contains('Cole Bemis'));
    expect(named['Tink'], contains('TERMS AND CONDITIONS FOR USE'));
    expect(named['ZXing core'], contains('Apache License'));
    expect(named['BoringSSL'], isNotEmpty);
    expect(named, contains('Google Play services'));
  });

  testWidgets('BoringSSL’s text is the one of the version built', (
    tester,
  ) async {
    final config = jsonDecode(
      File('../.dart_tool/package_config.json').existsSync()
          ? File('../.dart_tool/package_config.json').readAsStringSync()
          : File('.dart_tool/package_config.json').readAsStringSync(),
    ) as Map<String, dynamic>;
    final boring = (config['packages'] as List)
        .cast<Map<String, dynamic>>()
        .singleWhere((package) => package['name'] == 'boring');
    expect(
      File('assets/licenses/boringssl.txt').readAsStringSync(),
      File.fromUri(
        Uri.parse('${boring['rootUri']}/third_party/boringssl/LICENSE'),
      ).readAsStringSync(),
    );
  });

  testWidgets('the settings end with the pages, the licences and the version', (
    tester,
  ) async {
    // Without the build's own list, which is read in an isolate no test
    // clock reaches.
    LicenseRegistry.reset();
    rootBundle.clear();
    registerLicences();
    final session = FakeSession();
    await pumpApp(tester, session: session, startTab: AppTab.home);
    await tester.tap(
      find.byWidgetPredicate((w) => w is Line && w.icon == LineIcon.settings),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(find.text('버전'), 200);
    await tester.pumpAndSettle();

    expect(find.text('0.1.6'), findsOneWidget);
    await tester.tap(find.text('이용약관'));
    await tester.tap(find.text('개인정보 처리방침'));
    expect(session.asked.join(' '), contains('read ${LegalPage.terms.name}'));
    expect(session.asked.join(' '), contains('read ${LegalPage.privacy.name}'));

    await tester.tap(find.text('오픈소스 라이선스'));
    // The build's own licences are read outside the test's clock, and a
    // ring turns until they are in.
    for (var i = 0; i < 100; i++) {
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 20)),
      );
      await tester.pump(const Duration(milliseconds: 100));
      if (find.byType(CircularProgressIndicator).evaluate().isEmpty) break;
    }
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(find.text('Pretendard'), 300);
    await tester.tap(find.text('Pretendard'));
    await tester.pumpAndSettle();

    expect(find.textContaining('Reserved Font Name'), findsOneWidget);
  });
}
