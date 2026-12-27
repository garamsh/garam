import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/host/host_port.dart';

import '../demo/fake_host.dart';

/// Sizes the test screen as a phone, in logical pixels.
void usePhone(
  WidgetTester tester, {
  Size size = const Size(390, 844),
  double textScale = 1,
}) {
  tester.view.devicePixelRatio = 2;
  tester.view.physicalSize = size * 2;
  tester.platformDispatcher.textScaleFactorTestValue = textScale;
  addTearDown(tester.view.reset);
  addTearDown(tester.platformDispatcher.clearAllTestValues);
}

/// The app on [host]. The working ring turns without end, so callers
/// pump a fixed time rather than settle.
Future<void> pumpApp(
  WidgetTester tester, {
  HostPort host = const FakeHost(),
  AppTab startTab = AppTab.home,
  Locale locale = const Locale('ko'),
}) async {
  await tester.pumpWidget(
    GaramApp(
      host: host,
      startTab: startTab,
      locale: locale,
      now: () => demoNow,
    ),
  );
  await tester.pump(const Duration(milliseconds: 300));
}
