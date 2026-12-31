import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/sign_ins/sessions_port.dart';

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
    await pumpApp(tester, session: session, now: () => DateTime(2026, 12, 28));
    await press(tester, find.byTooltip('설정'));
    await press(tester, find.text('로그인한 기기'));
  }

  Future<void> signOut(WidgetTester tester, String name) async {
    await press(tester, find.bySemanticsLabel('$name 로그아웃'));
    await press(tester, find.text('로그아웃').last);
  }

  testWidgets('this phone is first, with no button of its own', (tester) async {
    await open(tester, FakeSession());

    expect(find.text('이 휴대폰'), findsOneWidget);
    expect(find.text('안드로이드 앱'), findsOneWidget);
    // One button for each of the other four.
    expect(find.text('로그아웃'), findsNWidgets(4));
    expect(find.text('브라우저'), findsOneWidget);
  });

  testWidgets('each says when it was used', (tester) async {
    await open(tester, FakeSession());

    expect(find.text('오늘 사용'), findsOneWidget);
    expect(find.text('어제 사용'), findsOneWidget);
    expect(find.text('12월 26일 사용'), findsOneWidget);
    expect(find.text('12월 3일 로그인'), findsOneWidget);
  });

  testWidgets('a device is signed out once the person says so', (tester) async {
    final session = FakeSession();
    await open(tester, session);

    await press(tester, find.bySemanticsLabel('맥 앱 로그아웃'));
    await press(tester, find.text('취소'));
    expect(find.text('맥 앱'), findsOneWidget);

    await signOut(tester, '맥 앱');

    expect(find.text('맥 앱'), findsNothing);
    expect(find.text('맥 앱에서 로그아웃했습니다.'), findsOneWidget);
    expect(session.devicesSignedIn.map((it) => it.id), isNot(contains('mac')));
  });

  testWidgets('a device not signed out stays, and says so', (tester) async {
    await open(tester, FakeSession()..devicesKept = {'mac'});

    await signOut(tester, '맥 앱');

    expect(find.text('맥 앱'), findsOneWidget);
    expect(find.text('로그아웃하지 못했습니다. 다시 시도해 주세요.'), findsOneWidget);
  });

  testWidgets('all the others go, past one that stays', (tester) async {
    final session = FakeSession()..devicesKept = {'linux'};
    await open(tester, session);

    await press(tester, find.text('다른 기기 모두 로그아웃'));
    await press(tester, find.text('로그아웃').last);

    expect(session.devicesSignedIn.map((it) => it.id), ['here', 'linux']);
    expect(find.text('리눅스 앱'), findsOneWidget);
    expect(find.text('로그아웃하지 못했습니다. 다시 시도해 주세요.'), findsOneWidget);
  });

  testWidgets('with no other device there is no list of them', (tester) async {
    final session = FakeSession()
      ..devicesSignedIn = [
        SignedInDevice(id: 'here', createdAt: DateTime(2026), current: true),
      ];
    await open(tester, session);

    expect(find.text('이 휴대폰'), findsOneWidget);
    expect(find.text('다른 기기'), findsNothing);
    expect(find.text('다른 기기 모두 로그아웃'), findsNothing);
  });

  testWidgets('devices not read are asked for again', (tester) async {
    final session = FakeSession()..devicesUnread = true;
    await open(tester, session);

    expect(find.text('이 휴대폰'), findsNothing);
    session.devicesUnread = false;
    await press(tester, find.text('다시 시도'));

    expect(find.text('이 휴대폰'), findsOneWidget);
  });
}
