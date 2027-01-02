import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/auth/wordmark.dart';

import '../demo/fake_session.dart';
import 'pumped_app.dart';

void main() {
  Future<void> openPassword(WidgetTester tester, FakeSession session) async {
    usePhone(tester);
    await pumpApp(tester, session: session);
    await tester.tap(find.text('비밀번호로 로그인'));
    await tester.pumpAndSettle();
  }

  Future<void> send(WidgetTester tester, String password) async {
    await tester.enterText(find.byType(TextField).first, ' sam ');
    await tester.enterText(find.byType(TextField).last, password);
    await tester.tap(find.text('로그인'));
    // The screen it was typed on slides away.
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
  }

  testWidgets('who is not signed in sees no screen of the app', (tester) async {
    usePhone(tester);
    await pumpApp(tester, session: FakeSession(signedIn: false));

    expect(find.text('비밀번호로 로그인'), findsOneWidget);
    expect(find.text('홈'), findsNothing);
  });

  testWidgets('the first screen has the wordmark and no bot', (tester) async {
    for (final scale in [1.0, 3.2]) {
      usePhone(tester, size: const Size(320, 568), textScale: scale);
      await pumpApp(tester, session: FakeSession(signedIn: false));

      expect(find.byType(Wordmark), findsOneWidget);
      // Google's mark is the one picture.
      expect(find.byType(Image), findsOneWidget);
      expect(tester.takeException(), isNull);
      // The test's phone is Android's.
      for (final words in ['계정 만들기', '개인정보', '약관']) {
        final pressed = find.ancestor(
          of: find.text(words),
          matching: find.byType(InkWell),
        );
        expect(
          tester.getSize(pressed.first).height,
          greaterThanOrEqualTo(48),
          reason: words,
        );
      }
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('signing in shows the app, signing out leaves it', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false);
    await openPassword(tester, session);

    await send(tester, 'a long password');

    expect(session.asked.single, contains('sign in sam'));
    expect(find.text('홈'), findsWidgets);
    expect(find.text('garam에 로그인'), findsNothing);
    await session.signOut();
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.text('홈'), findsNothing);
  });

  testWidgets('the app is off the screen as soon as sign-out is pressed', (
    tester,
  ) async {
    final session = _Leaving();
    await pumpApp(tester, session: session);
    expect(find.text('홈'), findsWidgets);

    session.press();
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.text('홈'), findsNothing);
  });

  testWidgets('a refusal is said and the password is not kept', (tester) async {
    final session = FakeSession(signedIn: false, refusal: SignInRefusal.wrong);
    await openPassword(tester, session);

    await send(tester, 'a long password');

    expect(find.text('이메일이나 비밀번호가 맞지 않습니다.'), findsOneWidget);
    final password = tester.widget<TextField>(find.byType(TextField).last);
    expect(password.controller!.text, isEmpty);
    expect(password.obscureText, isTrue);
    expect(password.enableIMEPersonalizedLearning, isFalse);
  });

  testWidgets('a password shown is hidden once the app is not in front', (
    tester,
  ) async {
    await openPassword(tester, FakeSession(signedIn: false));
    await tester.tap(find.bySemanticsLabel('비밀번호 보기'));
    await tester.pump();
    TextField field() => tester.widget<TextField>(find.byType(TextField).last);
    expect(field().obscureText, isFalse);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();

    expect(field().obscureText, isTrue);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
  });
}

/// A session whose sign-out has not ended yet.
class _Leaving extends FakeSession {
  var _pressed = false;

  @override
  bool get leaving => _pressed;

  void press() {
    _pressed = true;
    notifyListeners();
  }
}
