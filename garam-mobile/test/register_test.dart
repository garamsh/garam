import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/code_screen.dart';
import 'package:garam_mobile/auth/form_page.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/auth/tick_row.dart';
import 'package:garam_mobile/design/back_arrow.dart';

import '../demo/fake_session.dart';
import 'pumped_app.dart';

void main() {
  Future<void> press(WidgetTester tester, Finder found) async {
    await tester.ensureVisible(found);
    await tester.tap(found);
    // A busy button moves for ever, so the screens are not waited to rest.
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
  }

  Future<void> openRegister(WidgetTester tester, FakeSession session) async {
    usePhone(tester);
    await pumpApp(tester, session: session);
    await press(tester, find.text('계정 만들기'));
  }

  Future<void> type(WidgetTester tester, List<String> values) async {
    for (final (at, value) in values.indexed) {
      await tester.enterText(find.byType(TextField).at(at), value);
    }
    await tester.pump();
  }

  Future<void> tickBoth(WidgetTester tester) async {
    for (var at = 0; at < 2; at++) {
      final box = find.byType(TickRow).at(at);
      await tester.ensureVisible(box);
      // The row's start, clear of the link in its words.
      await tester.tapAt(tester.getTopLeft(box) + const Offset(10, 10));
      await tester.pump();
    }
  }

  Future<void> create(WidgetTester tester) =>
      press(tester, find.widgetWithText(InkWell, '계정 만들기').last);

  testWidgets('no account is made without both boxes', (tester) async {
    final session = FakeSession(signedIn: false);
    await openRegister(tester, session);
    await type(tester, ['sam', 'a password long enough']);

    await create(tester);

    expect(session.asked, isEmpty);
    expect(find.text('이용약관에 동의해야 계정을 만들 수 있습니다.'), findsOneWidget);

    await tickBoth(tester);
    await create(tester);

    expect(session.asked.single, contains('register sam'));
  });

  testWidgets('a short password is refused before garam is asked', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false);
    await openRegister(tester, session);
    await type(tester, ['sam', 'short']);
    await tickBoth(tester);

    await create(tester);

    expect(session.asked, isEmpty);
    expect(find.text('비밀번호는 15자 이상이어야 합니다.'), findsOneWidget);
  });

  testWidgets('an address with an account asks before its password changes', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.accountExists;
    await openRegister(tester, session);
    await type(tester, ['sam@example.com', 'a password long enough', 'Sam']);
    await tickBoth(tester);
    await create(tester);

    await tester.enterText(find.byType(TextField), '1234 5678');
    await press(tester, find.text('확인'));

    expect(session.asked.last, contains('use code 12345678 naming'));
    expect(find.text('이미 계정이 있습니다'), findsOneWidget);
    session.codeRefusal = null;
    await press(tester, find.text('비밀번호 바꾸고 로그인'));

    expect(session.asked.last, contains('use code 12345678 replacing'));
    expect(session.signedIn, isTrue);
  });

  testWidgets('a password that may have changed leads to signing in', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.accountExists;
    await openRegister(tester, session);
    await type(tester, ['sam@example.com', 'a password long enough', 'Sam']);
    await tickBoth(tester);
    await create(tester);
    await tester.enterText(find.byType(TextField), '12345678');
    await press(tester, find.text('확인'));
    session.codeRefusal = SignInRefusal.passwordUnsure;
    await press(tester, find.text('비밀번호 바꾸고 로그인'));
    expect(find.textContaining('바뀌었을 수 있습니다'), findsOneWidget);

    await press(tester, find.text('로그인으로 돌아가기'));

    expect(find.text('이미 계정이 있습니다'), findsNothing);
    expect(find.byType(FormPage), findsNothing);
  });

  Future<FakeSession> elsewhere(
    WidgetTester tester,
    Set<SignInWith> accounts,
  ) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.elsewhere
      ..accounts = accounts;
    await openRegister(tester, session);
    await type(tester, ['sam@example.com', 'a password long enough', 'Sam']);
    await tickBoth(tester);
    await create(tester);
    await tester.enterText(find.byType(TextField), '12345678');
    await press(tester, find.text('확인'));
    return session;
  }

  testWidgets('an address of a Google account offers it, or another', (
    tester,
  ) async {
    final session = await elsewhere(tester, {SignInWith.google});

    expect(
      find.text('Google로 만든 계정입니다. 로그인한 뒤 비밀번호를 추가할 수 있습니다.'),
      findsOneWidget,
    );
    expect(find.text('Google 계정으로 로그인'), findsOneWidget);
    // No password of anybody's is offered to be changed.
    expect(find.text('비밀번호 바꾸고 로그인'), findsNothing);

    await press(tester, find.text('새 계정 만들기'));

    expect(session.asked.last, contains('naming separately'));
    expect(session.signedIn, isTrue);
  });

  testWidgets('an Apple account is named where Apple has no button', (
    tester,
  ) async {
    await elsewhere(tester, {SignInWith.apple});

    expect(find.textContaining('iPhone이나 웹에서'), findsOneWidget);
    expect(find.text('Google 계정으로 로그인'), findsNothing);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('no way out is open while a password is being changed', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true)
      ..codeRefusal = SignInRefusal.accountExists;
    await openRegister(tester, session);
    await type(tester, ['sam@example.com', 'a password long enough', 'Sam']);
    await tickBoth(tester);
    await create(tester);
    await tester.enterText(find.byType(TextField), '12345678');
    await press(tester, find.text('확인'));
    session.held = Completer<void>();
    await press(tester, find.text('비밀번호 바꾸고 로그인'));

    await press(tester, find.text('취소'));
    await press(tester, find.byType(BackArrow));
    await tester.binding.handlePopRoute();
    await tester.pump(const Duration(seconds: 1));

    expect(find.byType(CodeScreen), findsOneWidget);
    session.held!.complete();
  });

  testWidgets('another address is not offered while the code is used', (
    tester,
  ) async {
    final session = FakeSession(signedIn: false, email: true);
    await openRegister(tester, session);
    await type(tester, ['sam@example.com', 'a password long enough', 'Sam']);
    await tickBoth(tester);
    await create(tester);
    await tester.enterText(find.byType(TextField), '12345678');
    session.held = Completer<void>();
    await press(tester, find.text('확인'));

    await press(tester, find.text('다른 이메일 쓰기'));

    expect(find.byType(CodeScreen), findsOneWidget);
    session.held!.complete();
  });

  testWidgets('what is being sent cannot be changed', (tester) async {
    final session = FakeSession(signedIn: false, email: true)
      ..held = Completer<void>();
    await openRegister(tester, session);
    await type(tester, ['sam@example.com', 'a password long enough', 'Sam']);
    await tickBoth(tester);
    await create(tester);

    await type(tester, ['eve@example.com', 'another password entirely', 'E']);
    await tickBoth(tester);

    for (final field in tester.widgetList<TextField>(find.byType(TextField))) {
      expect(field.controller!.text, isNot(anyOf('E', 'eve@example.com')));
    }
    for (final row in tester.widgetList<TickRow>(find.byType(TickRow))) {
      expect(row.checked, isTrue);
    }

    // What fills a field by itself does not ask whether it may.
    for (final field in tester.widgetList<TextField>(find.byType(TextField))) {
      field.controller!.text = 'filled in while waiting';
    }

    session.held!.complete();
    session.held = null;
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    await tester.enterText(find.byType(TextField), '12345678');
    await press(tester, find.text('확인'));

    expect(session.used, 'a password long enough');
  });

  testWidgets('one box alone sends no age with a provider', (tester) async {
    final session = FakeSession(signedIn: false);
    await openRegister(tester, session);
    final box = find.byType(TickRow).first;
    await tester.ensureVisible(box);
    await tester.tapAt(tester.getTopLeft(box) + const Offset(10, 10));
    await tester.pump();

    await press(tester, find.text('Google 계정으로 계속하기'));

    expect(session.aged, isFalse);
  });
}
