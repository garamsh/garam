import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cowork/draft_store.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/lock_port.dart';
import 'package:garam_mobile/cowork/cowork_port.dart';
import 'package:garam_mobile/sign_ins/ways_port.dart';
import 'package:garam_mobile/design/theme.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/l10n/app_localizations.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';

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
  HostPort? host,
  LockPort? lock,
  WaysPort? session,
  DateTime Function()? now,
  AppTab startTab = AppTab.home,
  Locale locale = const Locale('ko'),
  CoworkPort? cowork,
  DraftStore? drafts,
}) async {
  await tester.pumpWidget(
    GaramApp(
      host: host ?? FakeHost(),
      lock: lock ?? FakeLock(on: false),
      session: session ?? FakeSession(),
      startTab: startTab,
      cowork: cowork ?? FakeCowork(),
      drafts: drafts,
      locale: locale,
      now: now ?? () => demoNow,
    ),
  );
  await tester.pump(const Duration(milliseconds: 300));
}

/// The app on [host] with the clock [now].
Widget appOnHost(HostPort host, {required DateTime Function() now}) => GaramApp(
  host: host,
  cowork: FakeCowork(),
  lock: FakeLock(on: false),
  session: FakeSession(),
  startTab: AppTab.home,
  locale: const Locale('ko'),
  now: now,
);

/// One screen alone, dressed as the app dresses it.
Widget appOn(Widget screen) => MaterialApp(
  theme: garamTheme(Brightness.light),
  locale: const Locale('ko'),
  localizationsDelegates: Words.localizationsDelegates,
  supportedLocales: Words.supportedLocales,
  home: screen,
);
