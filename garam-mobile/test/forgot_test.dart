import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/form_input.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/auth/tick_row.dart';

import '../demo/fake_session.dart';
import 'pumped_app.dart';

void main() {
  Future<void> press(WidgetTester tester, Finder found) async {
    await tester.ensureVisible(found);
    await tester.tap(found);
    // A busy button moves for ever, so the screens are not waited to
    // rest.
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
  }

  Future<void> openPassword(WidgetTester tester, FakeSession session) async {
    usePhone(tester);
    await pumpApp(tester, session: session);
    await press(tester, find.text('비밀번호로 로그인'));
  }

  /// To the screen that takes the code, typed with a new password.
  Future<void> reset(WidgetTester tester, FakeSession session) async {
    await openPassword(tester, session);
    await press(tester, find.text('비밀번호를 잊었나요?'));
    await tester.enterText(find.byType(TextField), 'sam@example.com');
    await press(tester, find.text('코드 보내기'));
    await tester.enterText(find.byType(TextField).at(0), '1234 5678');
    await tester.enterText(
      find.byType(TextField).at(1),
      'a password long enough',
    );
  }

  testWidgets('no way to reset where garam mails no code', (tester) async {
    await openPassword(tester, FakeSession(signedIn: false));

    expect(find.text('비밀번호를 잊었나요?'), findsNothing);
  });

  testWidgets('a code and a new password sign in', (tester) async {
    final session = FakeSession(signedIn: false, email: true);
    await reset(tester, session);

    await press(tester, find.text('비밀번호 바꾸고 로그인'));

    expect(session.asked.last, contains('use code 12345678 replacing'));
    expect(session.used, 'a password long enough');
  });

  testWidgets('a short password is refused before the code is spent', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true);
    await reset(tester, session);
    await tester.enterText(find.byType(TextField).at(1), 'short');

    await press(tester, find.text('비밀번호 바꾸고 로그인'));

    expect(session.asked.single, contains('mail a code'));
    expect(find.text('비밀번호는 15자 이상이어야 합니다.'), findsOneWidget);
  });

  testWidgets('an address with no account makes one, with both boxes', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.accountAbsent;
    await reset(tester, session);
    await press(tester, find.text('비밀번호 바꾸고 로그인'));
    await tester.enterText(find.byType(TextField).at(2), 'Sam');

    await press(tester, find.text('계정 만들기'));
    expect(session.asked, hasLength(2));

    for (var at = 0; at < 2; at++) {
      final box = find.byType(TickRow).at(at);
      await tester.ensureVisible(box);
      // The row's start, clear of the link in its words.
      await tester.tapAt(tester.getTopLeft(box) + const Offset(10, 10));
      await tester.pump();
    }
    await press(tester, find.text('계정 만들기'));

    expect(session.asked.last, contains('use code 12345678 naming'));
  });

  testWidgets('an account made with Google is sent to Google', (tester) async {
    final session =
        FakeSession(signedIn: false, email: true, ways: {SignInWith.google})
          ..codeRefusal = SignInRefusal.elsewhere
          ..accounts = {SignInWith.google};
    await reset(tester, session);

    await press(tester, find.text('비밀번호 바꾸고 로그인'));

    expect(find.text('이미 계정이 있습니다'), findsOneWidget);
    expect(find.textContaining('Google로 만든 계정입니다'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('a wrong code is said at its field', (tester) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.codeRejected;
    await reset(tester, session);

    await press(tester, find.text('비밀번호 바꾸고 로그인'));

    expect(
      find.descendant(
        of: find.byType(FormInput).first,
        matching: find.textContaining('코드가 맞지 않'),
      ),
      findsOneWidget,
    );
    expect(find.byType(TextField), findsNWidgets(2));
  });
}
