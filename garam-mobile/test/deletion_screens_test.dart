import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/deletion/closing_screen.dart';
import 'package:garam_mobile/deletion/delete_confirm_screen.dart';
import 'package:garam_mobile/deletion/delete_login_screen.dart';
import 'package:garam_mobile/deletion/delete_org_screen.dart';
import 'package:garam_mobile/deletion/deletion_port.dart';
import 'package:garam_mobile/deletion/unread_screen.dart';
import 'package:garam_mobile/design/back_arrow.dart';
import 'package:garam_mobile/design/wide_button.dart';
import 'package:garam_mobile/home/home_screen.dart';
import 'package:garam_mobile/settings/settings_screen.dart';

import '../demo/fake_host.dart';
import '../demo/fake_session.dart';
import 'pumped_app.dart';

const _offered = AccountDeletion(nickname: '샘', offered: true, connections: 2);

AccountDeletion _closing({
  DateTime? due,
  List<OwnedOrganization> handOver = const [],
}) => AccountDeletion(
  nickname: '샘',
  offered: true,
  dueAt: due ?? demoNow.add(const Duration(days: 7)),
  handOver: handOver,
);

Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 4; i++) {
    await tester.pump(const Duration(milliseconds: 300));
  }
}

Future<void> _press(WidgetTester tester, String words) async {
  await tester.tap(find.text(words).last);
  await _settle(tester);
}

Future<void> _settings(WidgetTester tester, FakeSession session) async {
  usePhone(tester);
  await pumpApp(tester, session: session);
  await tester.tap(find.byTooltip('설정'));
  await _settle(tester);
}

/// Settings, the sign-in again and its password, up to what follows.
Future<void> _signInAgain(WidgetTester tester, FakeSession session) async {
  await _settings(tester, session);
  await _press(tester, '계정 삭제');
  expect(find.byType(DeleteLoginScreen), findsOneWidget);
  await _press(tester, '비밀번호로 로그인');
  await tester.enterText(find.byType(TextField).first, 'sam');
  await tester.enterText(find.byType(TextField).last, 'a password');
  // Nothing is made from here.
  expect(find.text('계정 만들기'), findsNothing);
  await _press(tester, '로그인');
}

void main() {
  testWidgets('the row stands where the deployment takes a request', (
    tester,
  ) async {
    await _settings(tester, FakeSession(account: _offered));

    expect(find.text('계정 삭제'), findsOneWidget);
  });

  testWidgets('and not where it takes none', (tester) async {
    await _settings(tester, FakeSession());

    expect(find.byType(SettingsScreen), findsOneWidget);
    expect(find.text('계정 삭제'), findsNothing);
  });

  testWidgets('a read that failed keeps the row', (tester) async {
    final session = FakeSession()..unread = DeletionRefusal.unreachable;

    await _settings(tester, session);

    expect(find.text('계정 삭제'), findsOneWidget);
  });

  testWidgets('deleting asks to sign in, then once more, then leaves', (
    tester,
  ) async {
    final session = FakeSession(account: _offered)..member = true;

    await _signInAgain(tester, session);

    expect(find.byType(DeleteConfirmScreen), findsOneWidget);
    expect(find.text('계정: 샘'), findsOneWidget);
    expect(find.text('연결한 서비스 2개의 연결이 지금 끊깁니다.'), findsOneWidget);
    expect(find.textContaining('나만 보던 문서'), findsOneWidget);
    expect(find.textContaining('Apple 계정'), findsNothing);
    await _press(tester, '계정 삭제');

    expect(session.asked.last, contains('ask for deletion'));
    expect(session.signedIn, isFalse);
    expect(find.byType(DeleteConfirmScreen), findsNothing);
  });

  testWidgets('each line is said only where it is so', (tester) async {
    final session = FakeSession(
      account: const AccountDeletion(
        nickname: '샘',
        offered: true,
        appleByHand: true,
      ),
    );

    await _signInAgain(tester, session);

    expect(find.textContaining('Apple 계정'), findsOneWidget);
    expect(find.textContaining('연결한 서비스'), findsNothing);
    expect(find.textContaining('나만 보던 문서'), findsNothing);
  });

  for (final why in [DeletionRefusal.unanswered, DeletionRefusal.signInAgain]) {
    testWidgets('${why.name} leads to signing in, not to an error', (
      tester,
    ) async {
      final session = FakeSession(account: _offered)
        ..deletionRefusal = DeletionRefused(why);
      await _signInAgain(tester, session);

      await _press(tester, '계정 삭제');

      expect(find.byType(DeleteLoginScreen), findsOneWidget);
      expect(find.textContaining('연결할 수 없습니다'), findsNothing);
      final lost = why == DeletionRefusal.unanswered;
      expect(
        find.text('삭제 요청이 들어갔는지 확인하지 못했습니다. 다시 로그인하면 알 수 있습니다.'),
        lost ? findsOneWidget : findsNothing,
      );
      expect(
        find.textContaining('한 번 더 묻습니다'),
        lost ? findsNothing : findsOneWidget,
      );
      expect(session.signedIn, isTrue);
    });
  }

  testWidgets('a sole owner is shown what to deal with first', (tester) async {
    final session = FakeSession(
      account: const AccountDeletion(
        nickname: '샘',
        offered: true,
        handOver: [(slug: 'miru', name: '미루 스튜디오')],
      ),
    );

    await _signInAgain(tester, session);

    expect(find.byType(DeleteOrgScreen), findsOneWidget);
    expect(find.text('계정 삭제'), findsOneWidget);
    await _press(tester, '소유권 넘기기');
    await _press(tester, '삭제');
    expect(session.asked, contains(contains('open miru members')));
    expect(session.asked.last, contains('open miru settings'));
  });

  testWidgets('an account being deleted shows that and nothing else', (
    tester,
  ) async {
    usePhone(tester);
    final session = FakeSession(account: _closing());

    await pumpApp(tester, session: session);
    await _settle(tester);

    expect(find.byType(ClosingScreen), findsOneWidget);
    expect(find.byType(HomeScreen), findsNothing);
    expect(find.textContaining('일에 삭제됩니다.'), findsOneWidget);
    await _press(tester, '계정 유지');
    expect(find.byType(HomeScreen), findsOneWidget);
  });

  testWidgets('a deletion held up names what holds it', (tester) async {
    usePhone(tester);
    final session = FakeSession(
      account: _closing(
        due: demoNow.subtract(const Duration(days: 1)),
        handOver: const [(slug: 'miru', name: '미루 스튜디오')],
      ),
    );

    await pumpApp(tester, session: session);
    await _settle(tester);

    expect(find.text('이 조직 때문에 아직 삭제되지 않았습니다:'), findsOneWidget);
    expect(find.text('미루 스튜디오'), findsOneWidget);
  });

  testWidgets('once erasing has begun there is only signing out', (
    tester,
  ) async {
    usePhone(tester);
    final session = FakeSession(account: _closing())
      ..deletionRefusal = const DeletionRefused(DeletionRefusal.erasing);
    await pumpApp(tester, session: session);
    await _settle(tester);

    await _press(tester, '계정 유지');

    expect(find.text('이 계정은 삭제되고 있습니다.'), findsOneWidget);
    expect(find.text('계정 유지'), findsNothing);
    await _press(tester, '로그아웃');
    expect(session.signedIn, isFalse);
  });

  testWidgets('a sign-in to such an account lands on it, not on home', (
    tester,
  ) async {
    usePhone(tester);
    final session = FakeSession(
      signedIn: false,
      account: _closing(),
      ways: const <SignInWith>{SignInWith.google},
    );
    await pumpApp(tester, session: session);
    await _settle(tester);

    await _press(tester, 'Google 계정으로 로그인');

    expect(find.byType(ClosingScreen), findsOneWidget);
    expect(find.byType(HomeScreen), findsNothing);
  });

  testWidgets('home is not drawn before such a sign-in is read', (
    tester,
  ) async {
    usePhone(tester);
    final read = Completer<void>();
    final session = FakeSession(signedIn: false, account: _closing())
      ..held = read;
    await pumpApp(tester, session: session);
    await _settle(tester);

    await _press(tester, 'Google 계정으로 로그인');

    expect(find.byType(HomeScreen), findsNothing);
    read.complete();
    await _settle(tester);
    expect(find.byType(ClosingScreen), findsOneWidget);
  });

  testWidgets(
    'while the request is out there is no leaving, and no second one',
    (tester) async {
      final session = FakeSession(account: _offered);
      await _signInAgain(tester, session);
      final answer = Completer<void>();
      session.held = answer;

      // Twice before the button is drawn busy.
      await tester.tap(find.text('계정 삭제').last);
      await tester.tap(find.text('계정 삭제').last);
      await _settle(tester);
      await _press(tester, '취소');
      expect(
        tester.widget<WideButton>(find.widgetWithText(WideButton, '취소')).busy,
        isTrue,
      );
      await tester.tap(find.byType(BackArrow));
      await tester.binding.handlePopRoute();
      await _settle(tester);

      expect(find.byType(DeleteConfirmScreen), findsOneWidget);
      expect(
        session.asked.where((each) => each.contains('ask for deletion')),
        hasLength(1),
      );
      answer.complete();
      await _settle(tester);
      expect(session.signedIn, isFalse);
    },
  );

  testWidgets('the first screen says a request went unanswered', (
    tester,
  ) async {
    usePhone(tester);
    final session = FakeSession(signedIn: false)..deletionUnsure = true;

    await pumpApp(tester, session: session);
    await _settle(tester);

    expect(
      find.text('삭제 요청이 들어갔는지 확인하지 못했습니다. 다시 로그인하면 알 수 있습니다.'),
      findsOneWidget,
    );
  });

  testWidgets('a sign-in that could not be read opens nothing until it is', (
    tester,
  ) async {
    usePhone(tester);
    final session = FakeSession(
      signedIn: false,
      account: _closing(),
      ways: const <SignInWith>{SignInWith.google},
    )..unread = DeletionRefusal.unreachable;
    await pumpApp(tester, session: session);
    await _settle(tester);

    await _press(tester, 'Google 계정으로 로그인');

    expect(find.byType(UnreadScreen), findsOneWidget);
    expect(find.byType(HomeScreen), findsNothing);
    await _press(tester, '다시 시도');
    expect(find.byType(UnreadScreen), findsOneWidget);
    session.unread = null;
    await _press(tester, '다시 시도');
    expect(find.byType(ClosingScreen), findsOneWidget);
  });

  testWidgets('keeping the account opens nothing until it is read', (
    tester,
  ) async {
    usePhone(tester);
    final session = FakeSession(account: _closing());
    await pumpApp(tester, session: session);
    await _settle(tester);
    session.unread = DeletionRefusal.unavailable;

    await _press(tester, '계정 유지');

    expect(find.text('지금은 계정을 확인할 수 없습니다.'), findsOneWidget);
    expect(find.byType(HomeScreen), findsNothing);
    session.unread = null;
    await _press(tester, '다시 시도');
    expect(find.byType(HomeScreen), findsOneWidget);
  });

  testWidgets('a server that takes no read says not now', (tester) async {
    final session = FakeSession(account: _offered);
    await _settings(tester, session);
    session.unread = DeletionRefusal.off;
    await _press(tester, '계정 삭제');
    await _press(tester, '비밀번호로 로그인');
    await tester.enterText(find.byType(TextField).first, 'sam');
    await tester.enterText(find.byType(TextField).last, 'a password');
    await _press(tester, '로그인');

    expect(find.text('지금은 계정을 삭제할 수 없습니다.'), findsOneWidget);
    expect(find.textContaining('연결할 수 없습니다'), findsNothing);
  });
}
