import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/design/icons.dart';
import 'package:garam_mobile/notices/notices_port.dart';
import 'package:garam_mobile/notices/notify_ask_screen.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_notices.dart';
import '../demo/fake_session.dart';
import 'pumped_app.dart';

Future<void> open(WidgetTester tester, FakeNotices notices) async {
  usePhone(tester);
  await tester.pumpWidget(
    GaramApp(
      cowork: FakeCowork(),
      host: FakeHost(),
      lock: FakeLock(on: true),
      session: FakeSession(),
      notices: notices,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  await _settle(tester);
}

/// The working ring turns without end, so nothing settles.
Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 4; i++) {
    await tester.pump(const Duration(milliseconds: 300));
  }
}

Future<void> openSettings(WidgetTester tester) async {
  await tester.tap(
    find.byWidgetPredicate((w) => w is Line && w.icon == LineIcon.settings),
  );
  await _settle(tester);
}

Future<void> back(WidgetTester tester) async {
  await tester.binding.handlePopRoute();
  await _settle(tester);
}

void main() {
  for (final (words, answer) in [('받기', 'on'), ('받지 않기', 'off')]) {
    testWidgets('the ask is answered by $words', (tester) async {
      final notices = FakeNotices(due: true);
      await open(tester, notices);
      expect(find.text('알림을 받을까요?'), findsOneWidget);
      expect(notices.did, isEmpty);
      await tester.tap(find.text(words));
      await _settle(tester);
      expect(notices.did, [answer]);
      expect(find.byType(NotifyAskScreen), findsNothing);
    });
  }

  testWidgets('left unanswered, it waits for the next run', (tester) async {
    final notices = FakeNotices(due: true);
    await open(tester, notices);
    await back(tester);
    notices.change();
    await _settle(tester);
    expect(find.byType(NotifyAskScreen), findsNothing);
    expect(notices.did, isEmpty);
  });

  testWidgets('a system with a prompt of its own asks by it', (tester) async {
    final notices = FakeNotices(due: true, prompts: true);
    await open(tester, notices);
    expect(notices.did, ['on']);
    expect(find.byType(NotifyAskScreen), findsNothing);
  });

  testWidgets('nothing is asked over another screen', (tester) async {
    final notices = FakeNotices();
    await open(tester, notices);
    await openSettings(tester);
    notices.change(due: true);
    await _settle(tester);
    expect(find.byType(NotifyAskScreen), findsNothing);
    await back(tester);
    expect(find.byType(NotifyAskScreen), findsOneWidget);
  });

  testWidgets('the settings are read again on coming back', (tester) async {
    final notices = FakeNotices();
    await open(tester, notices);
    for (final state in const [
      AppLifecycleState.inactive,
      AppLifecycleState.hidden,
      AppLifecycleState.paused,
      AppLifecycleState.hidden,
      AppLifecycleState.inactive,
      AppLifecycleState.resumed,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(state);
    }
    expect(notices.did, ['refresh']);
  });

  testWidgets('the settings turn them and follow them', (tester) async {
    final notices = FakeNotices();
    await open(tester, notices);
    await openSettings(tester);
    expect(find.text('알림과 보안'), findsOneWidget);
    await tester.tap(find.text('알림'));
    await _settle(tester);
    await tester.tap(find.text('알림'));
    expect(notices.did, ['on', 'off']);

    notices.change(state: Notices.blocked);
    await _settle(tester);
    expect(find.text('휴대폰 설정에서 꺼져 있습니다'), findsOneWidget);
    await tester.tap(find.text('설정 열기'));
    expect(notices.did.last, 'settings');
  });

  testWidgets('with none to send, the settings have no row', (tester) async {
    await open(tester, FakeNotices(state: null));
    await openSettings(tester);
    expect(find.text('보안'), findsOneWidget);
    expect(find.text('알림'), findsNothing);
  });
}
