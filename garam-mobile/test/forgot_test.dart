import 'dart:async';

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

  const submit = '비밀번호 바꾸고 로그인';

  Future<void> tick(WidgetTester tester, int at) async {
    final box = find.byType(TickRow).at(at);
    await tester.ensureVisible(box);
    // The row's start, clear of the link in its words.
    await tester.tapAt(tester.getTopLeft(box) + const Offset(10, 10));
    await tester.pump();
  }

  /// To the screen of an address with no account.
  Future<FakeSession> absent(WidgetTester tester) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.accountAbsent;
    await reset(tester, session);
    await press(tester, find.text(submit));
    return session;
  }

  for (final only in [0, 1]) {
    testWidgets('box $only alone makes no account', (tester) async {
      final session = await absent(tester);
      await tester.enterText(find.byType(TextField).at(2), 'Sam');
      await tick(tester, only);

      await press(tester, find.text('계정 만들기'));

      expect(session.asked, hasLength(2));
    });
  }

  for (final name in ['  ', 'a' * 101]) {
    testWidgets('a name of ${name.length} is refused', (tester) async {
      final session = await absent(tester);
      await tester.enterText(find.byType(TextField).at(2), name);
      await tick(tester, 0);
      await tick(tester, 1);

      await press(tester, find.text('계정 만들기'));

      expect(session.asked, hasLength(2));
    });
  }

  for (final (field, typed) in [(1, 'a' * 129), (0, '1234567')]) {
    testWidgets('field $field unfit spends no code', (tester) async {
      final session = FakeSession(signedIn: false, email: true);
      await reset(tester, session);
      await tester.enterText(find.byType(TextField).at(field), typed);

      await press(tester, find.text(submit));

      expect(session.asked, hasLength(1));
    });
  }

  testWidgets('what is no address is mailed nothing', (tester) async {
    final session = FakeSession(signedIn: false, email: true);
    await openPassword(tester, session);
    await press(tester, find.text('비밀번호를 잊었나요?'));
    await tester.enterText(find.byType(TextField), 'sam');

    await press(tester, find.text('코드 보내기'));

    expect(session.asked, isEmpty);
    expect(find.textContaining('name@example.com'), findsOneWidget);
  });

  testWidgets('a code that cannot be mailed says why', (tester) async {
    final session = FakeSession(signedIn: false, email: true)
      ..refusal = SignInRefusal.mailOff;
    await openPassword(tester, session);
    await press(tester, find.text('비밀번호를 잊었나요?'));
    await tester.enterText(find.byType(TextField), 'sam@example.com');

    await press(tester, find.text('코드 보내기'));

    expect(find.text('메일을 보낼 수 없는 서버입니다.'), findsOneWidget);
  });

  testWidgets('sending again replaces the code, or says why not', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true);
    await reset(tester, session);
    session.refusal = SignInRefusal.tooMany;
    await press(tester, find.text('다시 보내기'));
    expect(find.textContaining('잠시 뒤'), findsOneWidget);

    session.refusal = null;
    await press(tester, find.text('다시 보내기'));
    await tester.enterText(find.byType(TextField).at(0), '87654321');
    await press(tester, find.text(submit));

    expect(session.spent, session.mailed);
    expect(session.mailed, 2);
  });

  testWidgets('a request out can be neither left nor typed over', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true);
    await reset(tester, session);
    session.held = Completer<void>();
    await press(tester, find.text(submit));

    await tester.binding.handlePopRoute();
    await tester.pump(const Duration(seconds: 1));

    expect(find.byType(TextField), findsNWidgets(2));
    for (final field in tester.widgetList<TextField>(find.byType(TextField))) {
      expect(field.readOnly, isTrue);
    }
    session.held!.complete();
  });

  testWidgets('an account made since is reset after all', (tester) async {
    final session = await absent(tester);
    session.codeRefusal = SignInRefusal.accountExists;
    await tester.enterText(find.byType(TextField).at(2), 'Sam');
    await tick(tester, 0);
    await tick(tester, 1);

    await press(tester, find.text('계정 만들기'));

    expect(find.byType(TextField), findsNWidgets(2));
    expect(find.text(submit), findsOneWidget);
  });

  testWidgets('a password that may have changed points to signing in', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.passwordUnsure;
    await reset(tester, session);
    await press(tester, find.text(submit));
    expect(find.textContaining('바뀌었을 수 있습니다'), findsOneWidget);

    await press(tester, find.text('로그인으로 돌아가기'));

    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('a reset says other devices are signed out', (tester) async {
    await reset(tester, FakeSession(signedIn: false, email: true));

    expect(find.text('다른 기기는 모두 로그아웃됩니다.'), findsOneWidget);
  });

  testWidgets('accounts of no kind known here are told of', (tester) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.elsewhere;
    await reset(tester, session);

    await press(tester, find.text(submit));

    expect(find.byType(TextField), findsNWidgets(2));
    expect(find.textContaining('이미'), findsOneWidget);
  });

  testWidgets('a Google account with no button is still named Google', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true, ways: {})
      ..codeRefusal = SignInRefusal.elsewhere
      ..accounts = {SignInWith.google};
    await reset(tester, session);

    await press(tester, find.text(submit));

    expect(find.textContaining('Google로 만든 계정입니다'), findsOneWidget);
    expect(find.textContaining('Apple'), findsNothing);
  });

  testWidgets('going to a provider empties the password', (tester) async {
    final session =
        FakeSession(signedIn: false, email: true, ways: {SignInWith.google})
          ..codeRefusal = SignInRefusal.elsewhere
          ..accounts = {SignInWith.google};
    await reset(tester, session);
    final typed = tester
        .widget<TextField>(find.byType(TextField).at(1))
        .controller!;
    await press(tester, find.text(submit));
    session.refusal = SignInRefusal.expired;

    await press(tester, find.text('Google 계정으로 로그인'));

    expect(typed.text, isEmpty);
  });

  testWidgets('the address goes with the new password to be kept', (
    tester,
  ) async {
    await reset(tester, FakeSession(signedIn: false, email: true));
    await tester.tap(find.byType(TextField).at(1));
    await tester.pump();

    final client = tester.testTextInput.log.lastWhere(
      (call) => call.method == 'TextInput.setClient',
    );
    final fields = ((client.arguments as List)[1] as Map)['fields'] as List;
    expect(
      fields.map(
        (field) => (
          (field as Map)['autofill']['hints'].toString(),
          field['autofill']['editingValue']['text'],
        ),
      ),
      contains(('[username, email]', 'sam@example.com')),
    );
  });
}
