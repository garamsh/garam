import 'dart:ui';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/apple_button.dart';
import 'package:garam_mobile/auth/session_port.dart';

import '../demo/fake_session.dart';
import 'pumped_app.dart';

void main() {
  Future<void> open(WidgetTester tester, FakeSession session) async {
    usePhone(tester);
    await pumpApp(tester, session: session);
  }

  Future<void> press(WidgetTester tester, Finder finder) async {
    await tester.tap(finder);
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
  }

  const google = 'Google 계정으로 로그인';

  testWidgets('a way garam has off has no button', (tester) async {
    await open(tester, FakeSession(signedIn: false, ways: {}));

    expect(find.text(google), findsNothing);
    expect(find.byType(AppleButton), findsNothing);
    expect(find.text('비밀번호로 로그인'), findsOneWidget);
  });

  testWidgets("Apple's button is the system's own", (tester) async {
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform_views,
      (_) async => null,
    );
    await open(
      tester,
      FakeSession(signedIn: false, ways: {...SignInWith.values}),
    );

    expect(find.byType(AppleButton), findsOneWidget);
    expect(find.text(google), findsOneWidget);
  }, variant: TargetPlatformVariant.only(TargetPlatform.iOS));

  testWidgets('garam not reached is said, and tried again', (tester) async {
    final session = FakeSession(signedIn: false, unreached: true);
    await open(tester, session);
    expect(find.text('비밀번호로 로그인'), findsNothing);

    session.unreached = false;
    await press(tester, find.text('다시 시도'));

    expect(find.text(google), findsOneWidget);
  });

  testWidgets('a sign-in that did not finish is said', (tester) async {
    await open(
      tester,
      FakeSession(signedIn: false, refusal: SignInRefusal.expired),
    );

    await press(tester, find.text(google));

    expect(find.text('로그인이 끝나지 않았습니다. 다시 시도하거나 다른 방법을 쓰세요.'), findsOneWidget);
  });

  testWidgets('no account is made before the age is confirmed', (tester) async {
    final session = FakeSession(signedIn: false, unmade: '샘');
    await open(tester, session);
    await press(tester, find.text(google));
    expect(find.text('계정: 샘'), findsOneWidget);

    await press(tester, find.text('계정 만들기').last);

    expect(find.text('만 14세 이상인지 확인해야 계정을 만들 수 있습니다.'), findsOneWidget);
    expect(session.asked, hasLength(1));

    await press(tester, find.text('만 14세 이상입니다'));
    await press(tester, find.text('계정 만들기').last);

    expect(session.asked.last, contains('create account'));
    expect(find.text('홈'), findsWidgets);
  });

  testWidgets('leaving the app drops the sign-in', (tester) async {
    await open(tester, FakeSession(signedIn: false, unmade: '샘'));
    await press(tester, find.text(google));

    for (final state in [
      AppLifecycleState.inactive,
      AppLifecycleState.hidden,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(state);
    }
    for (final state in [
      AppLifecycleState.inactive,
      AppLifecycleState.resumed,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(state);
    }
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));

    expect(find.text('만 14세 이상입니다'), findsNothing);
    expect(find.text(google), findsOneWidget);
  });

  testWidgets('reading the terms is not leaving the app', (tester) async {
    await open(tester, FakeSession(signedIn: false, unmade: '샘'));
    await press(tester, find.text(google));
    await tester.tapOnText(find.textRange.ofSubstring('이용약관'));

    for (final state in [
      AppLifecycleState.inactive,
      AppLifecycleState.hidden,
      AppLifecycleState.inactive,
      AppLifecycleState.resumed,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(state);
    }
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));

    expect(find.text('만 14세 이상입니다'), findsOneWidget);
  });
}
