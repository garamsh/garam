import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/sign_ins/ways_port.dart';

import '../demo/fake_session.dart';
import 'pumped_app.dart';

void main() {
  Future<void> press(WidgetTester tester, Finder found) async {
    await tester.ensureVisible(found);
    await tester.tap(found);
    await tester.pumpAndSettle();
  }

  Future<void> open(WidgetTester tester, FakeSession session) async {
    usePhone(tester);
    await pumpApp(tester, session: session);
    await press(tester, find.byTooltip('설정'));
    await press(tester, find.text('로그인 방법'));
  }

  /// Presses the row's button and then the sheet's.
  Future<void> disconnect(WidgetTester tester, String way) async {
    await press(tester, find.bySemanticsLabel('$way 연결 해제'));
    await press(tester, find.text('연결 해제').last);
  }

  testWidgets('the settings name the ways', (tester) async {
    usePhone(tester);
    await pumpApp(tester, session: FakeSession());
    await press(tester, find.byTooltip('설정'));

    expect(find.text('Google, 이메일'), findsOneWidget);
  });

  testWidgets('a way goes once the person says so', (tester) async {
    final session = FakeSession();
    await open(tester, session);

    await press(tester, find.bySemanticsLabel('이메일 연결 해제'));
    expect(find.text('이메일로 로그인한 기기는 로그아웃됩니다.'), findsOneWidget);
    await press(tester, find.text('취소'));
    expect(session.asked, isEmpty);

    await disconnect(tester, '이메일');

    expect(session.asked.single, contains('take off email'));
    expect(find.text('이메일'), findsNothing);
  });

  testWidgets('the only way has no button, and says why', (tester) async {
    final session = FakeSession()
      ..methods = const [SignInMethod('google', current: true)];
    await open(tester, session);

    expect(find.text('연결 해제'), findsNothing);
    expect(find.text('하나뿐인 방법은 연결 해제할 수 없습니다.'), findsOneWidget);
  });

  testWidgets('the way signed in by asks for another one', (tester) async {
    final session = FakeSession()..removalRefusals.add(MethodRefusal.otherWay);
    await open(tester, session);

    await disconnect(tester, 'Google');
    await press(tester, find.text('다시 로그인'));

    // The way that is to go is not one to sign in by.
    expect(find.text('Google 계정으로 로그인'), findsNothing);
    expect(find.text('비밀번호로 로그인'), findsOneWidget);
  });

  testWidgets('an old sign-in signs in again and then takes it off', (
    tester,
  ) async {
    final session = FakeSession()
      ..removalRefusals.add(MethodRefusal.signInAgain);
    await open(tester, session);

    await disconnect(tester, '이메일');
    await press(tester, find.text('Google 계정으로 로그인'));

    expect(session.asked, hasLength(3));
    expect(session.asked[1], contains('sign in again with google'));
    expect(session.asked[2], contains('take off email'));
    expect(find.text('이메일'), findsNothing);
  });

  testWidgets('a way added lately takes none off', (tester) async {
    final session = FakeSession()
      ..removalRefusals.add(MethodRefusal.addedRecently);
    await open(tester, session);

    await disconnect(tester, '이메일');

    expect(find.textContaining('7일이 지나야'), findsOneWidget);
    await press(tester, find.text('확인'));
    expect(find.text('이메일'), findsOneWidget);
  });

  testWidgets('ways that cannot be read are read again', (tester) async {
    final session = FakeSession()..methodsUnread = true;
    await open(tester, session);
    session.methodsUnread = false;

    await press(tester, find.text('다시 시도'));

    expect(find.byType(Image), findsOneWidget);
    expect(find.text('계정: 샘'), findsOneWidget);
  });
}
